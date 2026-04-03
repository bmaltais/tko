package rules

import (
	"encoding/json"
	"fmt"
	"strings"
)

// JSONKeysOnly detects JSON output and replaces it with a flat key listing.
// Depth controls how many nesting levels to show keys for.
type JSONKeysOnly struct {
	Depth int
}

func (r *JSONKeysOnly) Apply(lines []string, _ int) []string {
	raw := strings.Join(lines, "\n")
	var obj interface{}
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		// Not valid JSON — pass through unchanged.
		return lines
	}
	var keys []string
	collectKeys(obj, "", r.Depth, &keys)
	return keys
}

func collectKeys(v interface{}, prefix string, depth int, out *[]string) {
	if depth <= 0 {
		return
	}
	switch val := v.(type) {
	case map[string]interface{}:
		for k, child := range val {
			full := k
			if prefix != "" {
				full = prefix + "." + k
			}
			switch child.(type) {
			case map[string]interface{}, []interface{}:
				*out = append(*out, fmt.Sprintf("%s: {...}", full))
				collectKeys(child, full, depth-1, out)
			default:
				*out = append(*out, fmt.Sprintf("%s: %v", full, child))
			}
		}
	case []interface{}:
		*out = append(*out, fmt.Sprintf("%s[%d items]", prefix, len(val)))
	}
}
