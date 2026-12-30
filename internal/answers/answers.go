// Package answers knows the shape of what bmcd answers to each GET, from its
// own API description. The data sources take their attributes, types and
// descriptions from here. bmctest generates answers.gen.json, after the
// description it is made from.
package answers

import (
	_ "embed"
	"encoding/json"
)

// Kinds of a Shape.
const (
	Object  = "object"
	List    = "list"
	Map     = "map"
	String  = "string"
	Integer = "integer"
	Number  = "number"
	Boolean = "boolean"
	JSON    = "json" // not described by bmcd
)

// Shape is a JSON schema, reduced to what a Terraform attribute can say.
type Shape struct {
	Kind   string            `json:"kind"`
	About  string            `json:"about,omitempty"`
	Fields map[string]*Shape `json:"fields,omitempty"` // of an object
	Item   *Shape            `json:"item,omitempty"`   // of a list or map
}

//go:embed answers.gen.json
var raw []byte

var shapes = func() map[string]*Shape {
	var out map[string]*Shape
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err) // the file is generated, and the tests read it
	}
	return out
}()

// Of returns the shape of an operation's answer, nil for an unknown one.
func Of(operation string) *Shape { return shapes[operation] }
