// Command generate writes the shapes of bmcd's answers. It reads the API
// description with the overlay applied.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/answers"
	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmctest"
)

type object = map[string]any

func main() {
	spec, err := bmctest.GetSpecJSON()
	if err != nil {
		log.Fatal(err)
	}
	var doc object
	if err := json.Unmarshal(spec, &doc); err != nil {
		log.Fatal(err)
	}
	r := reader{at(doc, "components", "schemas")}
	out := map[string]*answers.Shape{}
	for _, path := range at(doc, "paths") {
		get := at(path, "get")
		// The generated spec spells getAbout as GetAbout.
		if name, is := strings.CutPrefix(fmt.Sprint(get["operationId"]), "Get"); is {
			out["get"+name] = r.shape(at(get, "responses", "200", "content", "application/json", "schema"))
		}
	}
	text, err := json.MarshalIndent(out, "", " ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(os.Args[1], append(text, '\n'), 0o600); err != nil { // #nosec G703 -- the name is in the go:generate line
		log.Fatal(err)
	}
}

func at(value any, path ...string) object {
	current, _ := value.(object)
	for _, name := range path {
		current, _ = current[name].(object)
	}
	return current
}

type reader struct{ schemas object }

func (r reader) shape(schema object) *answers.Shape {
	about := describe(schema)
	for {
		var next object
		if ref, is := schema["$ref"].(string); is {
			next = at(r.schemas, strings.TrimPrefix(ref, "#/components/schemas/"))
		} else if choice, is := schema["anyOf"].([]any); is { // a type or null
			next = at(choice[0])
		} else {
			break
		}
		schema = next
		if about == "" {
			about = describe(schema)
		}
	}
	out := &answers.Shape{Kind: kind(schema), About: about}
	switch out.Kind {
	case answers.Object:
		out.Fields = map[string]*answers.Shape{}
		for name, field := range at(schema, "properties") {
			out.Fields[name] = r.shape(at(field))
		}
	case answers.List:
		out.Item = r.shape(at(schema, "items"))
	case answers.Map:
		item := at(schema, "additionalProperties")
		for _, pattern := range slices.Sorted(maps.Keys(at(schema, "patternProperties"))) {
			item = at(schema, "patternProperties", pattern)
		}
		out.Item = r.shape(item)
	}
	return out
}

func kind(schema object) string {
	if one, is := schema["oneOf"].([]any); is && at(one[0])["type"] == "string" { // an enum with a text per value
		return answers.String
	}
	types := []any{schema["type"]}
	if list, is := schema["type"].([]any); is {
		types = list
	}
	switch types[0] {
	case "string", "integer", "number", "boolean":
		return types[0].(string)
	case "array":
		return answers.List
	case "object":
		if len(at(schema, "properties")) > 0 {
			return answers.Object
		}
		if schema["additionalProperties"] != nil || schema["patternProperties"] != nil {
			return answers.Map
		}
	}
	return answers.JSON
}

var paragraph = regexp.MustCompile(`\n\s*\n`)

// describe keeps the first paragraph; the rest explains bmcd to its developers.
func describe(schema object) string {
	text, _ := schema["description"].(string)
	return strings.Join(strings.Fields(paragraph.Split(text, 2)[0]), " ")
}
