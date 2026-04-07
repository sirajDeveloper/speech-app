package textextract

import (
	"encoding/json"
	"strings"
)

func FromSaluteRecognitionJSON(b []byte) string {
	s := strings.TrimSpace(string(b))
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") {
		var root map[string]any
		if err := json.Unmarshal(b, &root); err == nil {
			if t := longestText(root); t != "" {
				return t
			}
		}
	}
	return s
}

func longestText(v any) string {
	var best string
	switch x := v.(type) {
	case map[string]any:
		for _, key := range []string{"text", "normalizedText", "transcript", "utterance"} {
			if raw, ok := x[key]; ok {
				if s := longestText(raw); len(s) > len(best) {
					best = s
				}
			}
		}
		for _, val := range x {
			if s := longestText(val); len(s) > len(best) {
				best = s
			}
		}
	case []any:
		for _, el := range x {
			if s := longestText(el); len(s) > len(best) {
				best = s
			}
		}
	case string:
		if len(x) > len(best) && len(x) > 8 {
			best = x
		}
	}
	return best
}
