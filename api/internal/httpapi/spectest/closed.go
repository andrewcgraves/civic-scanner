package spectest

import (
	"maps"

	"github.com/getkin/kin-openapi/openapi3"
)

func closeResponses(doc *openapi3.T) {
	done := map[*openapi3.Schema]*openapi3.Schema{}
	closeAll := func(responses map[string]*openapi3.ResponseRef) {
		for _, response := range responses {
			for _, media := range response.Value.Content {
				media.Schema = closed(media.Schema, done)
			}
		}
	}
	closeAll(doc.Components.Responses)
	for _, item := range doc.Paths.Map() {
		for _, op := range item.Operations() {
			closeAll(op.Responses.Map())
		}
	}
}

func closed(ref *openapi3.SchemaRef, done map[*openapi3.Schema]*openapi3.Schema) *openapi3.SchemaRef {
	if ref == nil || ref.Value == nil {
		return ref
	}
	if c, ok := done[ref.Value]; ok {
		return &openapi3.SchemaRef{Ref: ref.Ref, Value: c}
	}
	c := *ref.Value
	done[ref.Value], done[&c] = &c, &c
	c.Items = closed(c.Items, done)
	c.AdditionalProperties.Schema = closed(c.AdditionalProperties.Schema, done)
	c.Properties = closedProperties(c.Properties, done)
	if len(c.AllOf) == 1 {
		c.AllOf = openapi3.SchemaRefs{closed(c.AllOf[0], done)}
	} else {
		for _, member := range c.AllOf {
			c.Properties = merged(c.Properties, closedProperties(member.Value.Properties, done))
		}
	}
	if len(c.Properties) > 0 && c.AdditionalProperties.Has == nil && c.AdditionalProperties.Schema == nil {
		c.AdditionalProperties.Has = new(bool)
	}
	return &openapi3.SchemaRef{Ref: ref.Ref, Value: &c}
}

func closedProperties(properties openapi3.Schemas, done map[*openapi3.Schema]*openapi3.Schema) openapi3.Schemas {
	if properties == nil {
		return nil
	}
	out := make(openapi3.Schemas, len(properties))
	for name, property := range properties {
		out[name] = closed(property, done)
	}
	return out
}

func merged(a, b openapi3.Schemas) openapi3.Schemas {
	out := make(openapi3.Schemas, len(a)+len(b))
	maps.Copy(out, a)
	maps.Copy(out, b)
	return out
}
