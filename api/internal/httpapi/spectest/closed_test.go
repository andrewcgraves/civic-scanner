package spectest

import (
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

const closingSpec = `
openapi: 3.0.3
info: {title: t, version: "1"}
paths:
  /things:
    post:
      requestBody:
        content:
          application/json:
            schema: {$ref: "#/components/schemas/Thing"}
      responses:
        "200":
          description: d
          content:
            application/json:
              schema: {$ref: "#/components/schemas/ThingWithSecret"}
        "201":
          description: d
          content:
            application/json:
              schema: {$ref: "#/components/schemas/Holder"}
components:
  schemas:
    Thing:
      type: object
      required: [name]
      properties:
        name: {type: string}
        tags:
          type: array
          items:
            type: object
            properties:
              label: {type: string}
        labels:
          type: object
          additionalProperties: {type: string}
        raw:
          type: object
          additionalProperties: true
          properties:
            id: {type: string}
    ThingWithSecret:
      allOf:
        - $ref: "#/components/schemas/Thing"
        - type: object
          required: [secret]
          properties:
            secret: {type: string}
    Holder:
      type: object
      properties:
        thing:
          type: object
          nullable: true
          allOf:
            - $ref: "#/components/schemas/Thing"
`

func TestClosedResponsesRejectOnlyUndeclaredProperties(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromData([]byte(closingSpec))
	if err != nil {
		t.Fatal(err)
	}
	closeResponses(doc)
	op := doc.Paths.Value("/things").Post
	schema := func(status string) *openapi3.Schema {
		return op.Responses.Value(status).Value.Content.Get("application/json").Schema.Value
	}
	for _, tt := range []struct {
		name   string
		schema *openapi3.Schema
		value  map[string]any
		ok     bool
	}{
		{"declared members of both halves of an allOf", schema("200"), map[string]any{"name": "n", "secret": "s"}, true},
		{"undeclared top-level member", schema("200"), map[string]any{"name": "n", "secret": "s", "extra": 1}, false},
		{"undeclared member of an array item", schema("200"), map[string]any{"name": "n", "secret": "s", "tags": []any{map[string]any{"label": "l", "extra": 1}}}, false},
		{"any key of a map", schema("200"), map[string]any{"name": "n", "secret": "s", "labels": map[string]any{"anything": "x"}}, true},
		{"a schema that allows more", schema("200"), map[string]any{"name": "n", "secret": "s", "raw": map[string]any{"id": "i", "more": 1}}, true},
		{"undeclared member behind a nullable allOf", schema("201"), map[string]any{"thing": map[string]any{"name": "n", "extra": 1}}, false},
		{"null behind a nullable allOf", schema("201"), map[string]any{"thing": nil}, true},
		{"the request body stays open", op.RequestBody.Value.Content.Get("application/json").Schema.Value, map[string]any{"name": "n", "extra": 1}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.schema.VisitJSON(tt.value); (err == nil) != tt.ok {
				t.Errorf("VisitJSON(%v) = %v, want ok %v", tt.value, err, tt.ok)
			}
		})
	}
}
