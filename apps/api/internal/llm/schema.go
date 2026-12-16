package llm

import (
	"encoding/json"

	"github.com/invopop/jsonschema"
)

// GenerateSchema reflects T into a strict-mode JSON schema map: every object
// level gets additionalProperties false with all properties required.
// OpenAI strict mode rejects anything else, and the Reflector's defaults are
// not pinned to that contract. Structs using this keep all fields required
// (no optional semantics under strict mode).
func GenerateSchema[T any]() map[string]any {
	s := (&jsonschema.Reflector{ExpandedStruct: true}).Reflect(new(T))
	raw, _ := json.Marshal(s)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	walkStrict(out)
	return out
}

// MakeNullable wraps the property at each JSON path in anyOf[..., null].
// OpenAI strict mode requires every property to be listed in required, so a
// nullable field is expressed as a required anyOf instead of being omitted.
// Paths are traversed through local $defs references.
func MakeNullable(schema map[string]any, paths ...[]string) map[string]any {
	for _, path := range paths {
		wrapNullable(schema, schema, path)
	}
	return schema
}

func wrapNullable(root, node map[string]any, path []string) {
	if len(path) == 0 {
		return
	}
	node = resolveLocalRef(root, node)
	props, _ := node["properties"].(map[string]any)
	if props == nil {
		return
	}
	if len(path) == 1 {
		prop, ok := props[path[0]].(map[string]any)
		if !ok {
			return
		}
		if _, already := prop["anyOf"]; already {
			return
		}
		props[path[0]] = map[string]any{
			"anyOf": []any{prop, map[string]any{"type": "null"}},
		}
		return
	}
	child, _ := props[path[0]].(map[string]any)
	if child == nil {
		return
	}
	wrapNullable(root, child, path[1:])
}

// resolveLocalRef follows one "#/$defs/Name" reference.
func resolveLocalRef(root, node map[string]any) map[string]any {
	ref, _ := node["$ref"].(string)
	const prefix = "#/$defs/"
	if len(ref) <= len(prefix) || ref[:len(prefix)] != prefix {
		return node
	}
	defs, _ := root["$defs"].(map[string]any)
	target, _ := defs[ref[len(prefix):]].(map[string]any)
	if target == nil {
		return node
	}
	return target
}

func walkStrict(node map[string]any) {
	props, _ := node["properties"].(map[string]any)
	if props == nil {
		return
	}
	node["additionalProperties"] = false
	required := make([]any, 0, len(props))
	for name, sub := range props {
		required = append(required, name)
		child, _ := sub.(map[string]any)
		if child == nil {
			continue
		}
		walkStrict(child)
		if items, ok := child["items"].(map[string]any); ok {
			walkStrict(items)
		}
	}
	node["required"] = required
	if defs, ok := node["$defs"].(map[string]any); ok {
		for _, def := range defs {
			if child, ok := def.(map[string]any); ok {
				walkStrict(child)
			}
		}
	}
}
