package llm

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

var schemaCache sync.Map // sha256(schema) -> *jsonschema.Schema

// CompileSchema compiles (and caches) a JSON Schema document.
func CompileSchema(raw json.RawMessage) (*jsonschema.Schema, error) {
	sum := sha256.Sum256(raw)
	key := hex.EncodeToString(sum[:])
	if s, ok := schemaCache.Load(key); ok {
		return s.(*jsonschema.Schema), nil
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("parse schema: %w", err)
	}
	c := jsonschema.NewCompiler()
	url := "mem://schema/" + key + ".json"
	if err := c.AddResource(url, doc); err != nil {
		return nil, fmt.Errorf("add schema: %w", err)
	}
	s, err := c.Compile(url)
	if err != nil {
		return nil, fmt.Errorf("compile schema: %w", err)
	}
	schemaCache.Store(key, s)
	return s, nil
}

// ValidateJSON validates a JSON document against a JSON Schema and returns a compact, model-readable error.
func ValidateJSON(schema json.RawMessage, doc []byte) error {
	s, err := CompileSchema(schema)
	if err != nil {
		return err
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(doc))
	if err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	if err := s.Validate(inst); err != nil {
		return fmt.Errorf("%s", compactSchemaError(err))
	}
	return nil
}

// compactSchemaError turns the library's multi-line message into one line without internal URLs.
func compactSchemaError(err error) string {
	lines := strings.Split(err.Error(), "\n")
	var parts []string
	for i, l := range lines {
		l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "- "))
		if l == "" || (i == 0 && strings.HasPrefix(l, "jsonschema validation failed")) {
			continue
		}
		parts = append(parts, l)
	}
	if len(parts) == 0 {
		return "does not match the schema"
	}
	if len(parts) > 8 {
		parts = append(parts[:8], fmt.Sprintf("and %d more", len(parts)-8))
	}
	return "schema validation failed: " + strings.Join(parts, "; ")
}
