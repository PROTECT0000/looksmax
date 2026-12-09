// Package prompts loads versioned English prompt templates embedded in the binary.
//
// Layout: <name>/v<N>.tmpl (one directory per prompt; the highest N is the live version)
// and partials/*.tmpl containing {{define "..."}} blocks shared by every prompt (e.g. "safety").
// Every rendered prompt reports its version ("<name>@v<N>") so outputs can be traced to the prompt that made them.
package prompts

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"text/template"
)

//go:embed */*.tmpl
var files embed.FS

type entry struct {
	version int
	tmpl    *template.Template
}

var (
	once    sync.Once
	loadErr error
	latest  map[string]entry
)

func load() {
	latest = map[string]entry{}
	partials, err := fs.Glob(files, "partials/*.tmpl")
	if err != nil {
		loadErr = err
		return
	}
	all, err := fs.Glob(files, "*/*.tmpl")
	if err != nil {
		loadErr = err
		return
	}
	sort.Strings(all)
	for _, p := range all {
		dir, file := path.Split(p)
		name := strings.TrimSuffix(dir, "/")
		if name == "partials" {
			continue
		}
		v, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(file, "v"), ".tmpl"))
		if err != nil {
			loadErr = fmt.Errorf("prompts: bad file name %s (want v<N>.tmpl)", p)
			return
		}
		if cur, ok := latest[name]; ok && cur.version >= v {
			continue
		}
		t := template.New(file).Option("missingkey=error").Funcs(funcs)
		if len(partials) > 0 {
			if t, err = t.ParseFS(files, partials...); err != nil {
				loadErr = fmt.Errorf("prompts: partials: %w", err)
				return
			}
		}
		if t, err = t.ParseFS(files, p); err != nil {
			loadErr = fmt.Errorf("prompts: %s: %w", p, err)
			return
		}
		latest[name] = entry{version: v, tmpl: t.Lookup(file)}
	}
}

var funcs = template.FuncMap{
	"join": strings.Join,
	"language": func(locale string) string {
		if locale == "id" {
			return "Indonesian (Bahasa Indonesia, casual but respectful)"
		}
		return "English"
	},
}

// Render executes the latest version of the named prompt and returns the text and its version label.
func Render(name string, data any) (text string, version string, err error) {
	once.Do(load)
	if loadErr != nil {
		return "", "", loadErr
	}
	e, ok := latest[name]
	if !ok {
		return "", "", fmt.Errorf("prompts: unknown prompt %q", name)
	}
	var buf bytes.Buffer
	if err := e.tmpl.Execute(&buf, data); err != nil {
		return "", "", fmt.Errorf("prompts: render %s: %w", name, err)
	}
	return strings.TrimSpace(buf.String()), fmt.Sprintf("%s@v%d", name, e.version), nil
}

// MustRender panics on error; for use in tests only.
func MustRender(name string, data any) string {
	s, _, err := Render(name, data)
	if err != nil {
		panic(err)
	}
	return s
}
