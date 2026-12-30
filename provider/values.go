package provider

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	errNoBoard    = errors.New("the provider has no connection to a board. One of its arguments is not known yet")
	sha256Pattern = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
)

// text keeps the configured spelling while the board has the same. The board
// may add a slash to a URL or remove the last newline of a PEM. Empty is null.
func text(mine types.String, have *string) types.String {
	if have == nil || *have == "" {
		if mine.ValueString() == "" && !mine.IsUnknown() {
			return mine
		}
		return types.StringNull()
	}
	if sameText(mine.ValueString(), *have) {
		return mine
	}
	return types.StringValue(*have)
}

func sameText(a, b string) bool {
	clean := func(s string) string { return strings.TrimSuffix(strings.TrimSpace(s), "/") }
	return clean(a) == clean(b)
}

// list keeps null apart from an empty list, which the board does not.
func list(mine, have []string) []string {
	if slices.Equal(mine, have) {
		return mine
	}
	return have
}

// certificates returns the fingerprints of a PEM bundle, as bmcd writes them.
func certificates(bundle string) []string {
	var out []string
	rest := []byte(bundle)
	for {
		var block *pem.Block
		if block, rest = pem.Decode(rest); block == nil {
			return out
		}
		if block.Type == "CERTIFICATE" {
			out = append(out, strings.ReplaceAll(fmt.Sprintf("% X", sha256.Sum256(block.Bytes)), " ", ":"))
		}
	}
}

// strict decodes JSON and refuses fields that T does not have.
func strict[T any](raw string) (*T, error) {
	var out T
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&out); err != nil {
		return nil, err
	}
	if decoder.More() {
		return nil, errors.New("there is something after the JSON object")
	}
	return &out, nil
}

// jsonOf validates that a string is a JSON object that fits T.
type jsonOf[T any] struct{}

func (jsonOf[T]) Description(context.Context) string               { return "must be a JSON object" }
func (v jsonOf[T]) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (jsonOf[T]) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if _, err := strict[T](req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Not the expected JSON", err.Error())
	}
}

// sameJSON plans no change when only the formatting differs.
type sameJSON struct{}

func (sameJSON) Description(context.Context) string               { return "Formatting is not a change." }
func (m sameJSON) MarkdownDescription(ctx context.Context) string { return m.Description(ctx) }

func (sameJSON) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.StateValue.IsNull() || req.PlanValue.IsUnknown() {
		return
	}
	if before, after := compact(req.StateValue.ValueString()), compact(req.PlanValue.ValueString()); before != nil && bytes.Equal(before, after) {
		resp.PlanValue = req.StateValue
	}
}

// compact also sorts the fields.
func compact(raw string) []byte {
	var value any
	if json.Unmarshal([]byte(raw), &value) != nil {
		return nil
	}
	out, _ := json.Marshal(value)
	return out
}

func object(raw string) values {
	var out values
	if json.Unmarshal([]byte(raw), &out) != nil {
		return nil
	}
	return out
}

func encode(value any) types.String {
	raw, _ := json.Marshal(value) // only for what came from JSON
	return types.StringValue(string(raw))
}

// covers reports whether have holds everything want asks for. null, "", [] and
// {} are the same as absent. List items with an id are matched by it, and a
// list of numbers is a set. With exact, have may not hold anything more either.
func covers(want, have any, exact bool) bool {
	if empty(want) {
		return !exact || empty(have)
	}
	switch want := want.(type) {
	case values:
		have, is := have.(values)
		if !is {
			return false
		}
		for name, value := range want {
			if !covers(value, have[name], exact) {
				return false
			}
		}
		for name, value := range have {
			if _, asked := want[name]; exact && !asked && !empty(value) {
				return false
			}
		}
		return true
	case []any:
		have, is := have.([]any)
		if !is {
			return false
		}
		if idOf(want[0]) != nil {
			return coversByID(want, have, exact)
		}
		return slices.EqualFunc(sorted(want), sorted(have), func(a, b any) bool { return covers(a, b, exact) })
	default:
		return want == have
	}
}

func coversByID(want, have []any, exact bool) bool {
	if exact && len(want) != len(have) {
		return false
	}
	for _, item := range want {
		at := slices.IndexFunc(have, func(other any) bool { return idOf(other) == idOf(item) })
		if at < 0 || !covers(item, have[at], exact) {
			return false
		}
	}
	return true
}

func empty(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	case values:
		return len(v) == 0
	}
	return false
}

func idOf(v any) any {
	item, _ := v.(values)
	switch id := item["id"].(type) {
	case string, float64:
		return id
	}
	return nil
}

func sorted(items []any) []any {
	out := slices.Clone(items)
	for _, item := range items {
		if _, is := item.(float64); !is {
			return out
		}
	}
	slices.SortFunc(out, func(a, b any) int { return int(a.(float64) - b.(float64)) })
	return out
}
