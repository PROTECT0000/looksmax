// Package deps pins module dependencies that Wave 1 packages will import, so parallel work never edits go.mod.
// Remove this file once every dependency is imported by real code.
package deps

import (
	_ "github.com/anthropics/anthropic-sdk-go/v2"
	_ "github.com/anthropics/anthropic-sdk-go/v2/option"
	_ "github.com/disintegration/imaging"
	_ "github.com/go-chi/httprate"
	_ "github.com/openai/openai-go/v4"
	_ "github.com/openai/openai-go/v4/option"
	_ "github.com/pgvector/pgvector-go"
	_ "github.com/santhosh-tekuri/jsonschema/v6"
	_ "golang.org/x/sync/errgroup"
	_ "gopkg.in/yaml.v3"
)
