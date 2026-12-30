package provider

import (
	"crypto/sha256"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// covers reports whether have holds everything want asks for. null, "", [] and
// {} are the same as absent. List items with an id are matched by it, and a
// list of numbers is a set. With exact, have may not hold anything more either.
func covers(want, have interface{}, exact bool) bool {
	if isEmpty(want) {
		return !exact || isEmpty(have)
	}
	switch want := want.(type) {
	case map[string]interface{}:
		have, ok := have.(map[string]interface{})
		if !ok {
			return false
		}
		for name, value := range want {
			if !covers(value, have[name], exact) {
				return false
			}
		}
		for name, value := range have {
			if _, asked := want[name]; exact && !asked && !isEmpty(value) {
				return false
			}
		}
		return true
	case []interface{}:
		have, ok := have.([]interface{})
		if !ok {
			return false
		}
		if id(want[0]) != nil {
			return coversByID(want, have, exact)
		}
		if len(want) != len(have) {
			return false
		}
		want, have = sortedNumbers(want), sortedNumbers(have)
		for i := range want {
			if !covers(want[i], have[i], exact) {
				return false
			}
		}
		return true
	default:
		return want == have
	}
}

func coversByID(want, have []interface{}, exact bool) bool {
	if exact && len(want) != len(have) {
		return false
	}
	for _, item := range want {
		at := slices.IndexFunc(have, func(other interface{}) bool { return id(other) == id(item) })
		if at < 0 || !covers(item, have[at], exact) {
			return false
		}
	}
	return true
}

func isEmpty(v interface{}) bool {
	switch v := v.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []interface{}:
		return len(v) == 0
	case map[string]interface{}:
		return len(v) == 0
	}
	return false
}

func id(v interface{}) interface{} {
	object, _ := v.(map[string]interface{})
	switch value := object["id"].(type) {
	case string, float64:
		return value
	}
	return nil
}

func sortedNumbers(list []interface{}) []interface{} {
	numbers := make([]float64, len(list))
	for i, item := range list {
		n, ok := item.(float64)
		if !ok {
			return list
		}
		numbers[i] = n
	}
	slices.Sort(numbers)
	out := make([]interface{}, len(numbers))
	for i, n := range numbers {
		out[i] = n
	}
	return out
}

func parseObject(raw string) map[string]interface{} {
	var object map[string]interface{}
	if json.Unmarshal([]byte(raw), &object) != nil {
		return nil
	}
	return object
}

// refreshObject keeps the configured JSON while same says the board agrees with
// it, and otherwise replaces it with what the board has, so the plan shows it.
func refreshObject(d *schema.ResourceData, name string, have map[string]interface{}, same func(want map[string]interface{}) bool) error {
	if want := parseObject(d.Get(name).(string)); want != nil && same(want) {
		return nil
	}
	encoded, err := marshalDocument(have)
	if err != nil {
		return err
	}
	return d.Set(name, encoded)
}

// refreshString does the same for text the board may store with a slash added
// (a URL) or a last newline removed (a PEM).
func refreshString(d *schema.ResourceData, name string, have interface{}) error {
	value, _ := have.(string)
	if sameText(d.Get(name).(string), value) {
		return nil
	}
	return d.Set(name, value)
}

func sameText(a, b string) bool {
	clean := func(s string) string { return strings.TrimSuffix(strings.TrimSpace(s), "/") }
	return clean(a) == clean(b)
}

// certificates returns the fingerprints of a PEM bundle, spelled as bmcd does.
func certificates(bundle string) []string {
	var out []string
	rest := []byte(bundle)
	for {
		var block *pem.Block
		if block, rest = pem.Decode(rest); block == nil {
			return out
		}
		if block.Type != "CERTIFICATE" {
			continue
		}
		sum := sha256.Sum256(block.Bytes)
		parts := make([]string, len(sum))
		for i, b := range sum {
			parts[i] = fmt.Sprintf("%02X", b)
		}
		out = append(out, strings.Join(parts, ":"))
	}
}
