// Copyright IT Tick 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

// Operation is one route of the API, named by its tool (the OpenAPI operationId).
type Operation struct {
	Method string
	Path   string
	// Params are the path parameters, like domain or task_id.
	Params []string
	// Types are the JSON types of the inputs (path, query and body), by name.
	Types map[string]string
}

var (
	opsMu    sync.Mutex
	opsCache = map[string]map[string]Operation{}
)

// Operations reads the routes from the API's public openapi.json (once per base URL).
func (c *Client) Operations(ctx context.Context) (map[string]Operation, error) {
	opsMu.Lock()
	defer opsMu.Unlock()
	if ops, ok := opsCache[c.BaseURL]; ok {
		return ops, nil
	}
	var doc struct {
		Paths map[string]map[string]struct {
			OperationID string `json:"operationId"`
			Parameters  []struct {
				Name   string `json:"name"`
				In     string `json:"in"`
				Schema struct {
					Type any `json:"type"`
				} `json:"schema"`
			} `json:"parameters"`
			RequestBody struct {
				Content map[string]struct {
					Schema struct {
						Properties map[string]struct {
							Type any `json:"type"`
						} `json:"properties"`
					} `json:"schema"`
				} `json:"content"`
			} `json:"requestBody"`
		} `json:"paths"`
	}
	if err := c.Do(ctx, http.MethodGet, "/openapi.json", nil, nil, &doc); err != nil {
		return nil, err
	}
	ops := map[string]Operation{}
	for p, methods := range doc.Paths {
		for method, o := range methods {
			if o.OperationID == "" {
				continue
			}
			op := Operation{Method: strings.ToUpper(method), Path: p, Types: map[string]string{}}
			for _, param := range o.Parameters {
				op.Types[param.Name] = typeName(param.Schema.Type)
				if param.In == "path" {
					op.Params = append(op.Params, param.Name)
				}
			}
			for _, content := range o.RequestBody.Content {
				for name, prop := range content.Schema.Properties {
					op.Types[name] = typeName(prop.Type)
				}
			}
			ops[o.OperationID] = op
		}
	}
	opsCache[c.BaseURL] = ops
	return ops, nil
}

func typeName(t any) string {
	switch v := t.(type) {
	case string:
		return v
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok && s != "null" {
				return s
			}
		}
	}
	return "string"
}

// Typed turns the string value of input name into its JSON type for op.
func (op Operation) Typed(name, value string) (any, error) {
	switch op.Types[name] {
	case "integer", "number", "boolean", "array", "object":
		var v any
		if err := json.Unmarshal([]byte(value), &v); err != nil {
			return nil, fmt.Errorf("input %s must be a %s in JSON form, got %q", name, op.Types[name], value)
		}
		return v, nil
	}
	return value, nil
}
