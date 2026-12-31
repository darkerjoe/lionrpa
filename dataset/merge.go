// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: dataset/merge
// +----------------------------------------------------------------------
package dataset

import (
	"strconv"
	"strings"
)

// MergeItem overlays non-null observation fields on a canonical item.
// Missing/null fields never erase existing values; nested objects merge
// recursively; arrays and scalars replace the previous value.
func MergeItem(current, incoming map[string]any) map[string]any {
	if current == nil {
		current = map[string]any{}
	}
	for key, value := range incoming {
		if value == nil {
			continue
		}
		child, childOK := value.(map[string]any)
		existing, existingOK := current[key].(map[string]any)
		if childOK {
			if !existingOK {
				existing = map[string]any{}
			}
			current[key] = MergeItem(existing, child)
			continue
		}
		current[key] = cloneValue(value)
	}
	return current
}

func cloneValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		cloned := make(map[string]any, len(typed))
		for key, child := range typed {
			cloned[key] = cloneValue(child)
		}
		return cloned
	case []any:
		cloned := make([]any, len(typed))
		for i, child := range typed {
			cloned[i] = cloneValue(child)
		}
		return cloned
	case []string:
		return append([]string(nil), typed...)
	case []map[string]any:
		cloned := make([]map[string]any, len(typed))
		for i, child := range typed {
			cloned[i] = cloneValue(child).(map[string]any)
		}
		return cloned
	default:
		return value
	}
}

// MetricMap converts platform count text into the contract metric object.
// Empty text is an unobserved metric and maps to nil rather than a fabricated
// zero. Non-empty non-numeric text such as "赞" is preserved with a nil value.
func MetricMap(raw string) any {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	metric := ParseCount(raw)
	var value any
	if metric.Value != nil {
		value = *metric.Value
	}
	return map[string]any{
		"value": value,
		"raw":   metric.Raw,
		"unit":  metric.Unit,
	}
}

// ParseCount converts platform count text to a canonical Metric. It preserves
// the original text and leaves Value nil when the platform did not provide a
// numeric count (for example "赞" or an empty string).
func ParseCount(raw string) Metric {
	trimmed := strings.TrimSpace(raw)
	metric := Metric{Raw: trimmed, Unit: "count"}
	if trimmed == "" || trimmed == "赞" {
		return metric
	}
	text := strings.ReplaceAll(trimmed, ",", "")
	text = strings.TrimSuffix(text, "+")
	multiplier := float64(1)
	switch {
	case strings.HasSuffix(text, "万"):
		multiplier = 10000
		text = strings.TrimSuffix(text, "万")
	case strings.HasSuffix(text, "亿"):
		multiplier = 100000000
		text = strings.TrimSuffix(text, "亿")
	case strings.HasSuffix(strings.ToLower(text), "w"):
		multiplier = 10000
		text = text[:len(text)-1]
	case strings.HasSuffix(strings.ToLower(text), "k"):
		multiplier = 1000
		text = text[:len(text)-1]
	}
	for _, r := range text {
		if (r < '0' || r > '9') && r != '.' {
			return metric
		}
	}
	numeric, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return metric
	}
	value := int64(numeric * multiplier)
	metric.Value = &value
	return metric
}
