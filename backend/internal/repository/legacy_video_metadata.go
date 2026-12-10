package repository

import (
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func encodeVideoPriceRules(rules []service.VideoPriceRule) []map[string]any {
	data, _ := json.Marshal(rules)
	var out []map[string]any
	_ = json.Unmarshal(data, &out)
	if out == nil {
		return []map[string]any{}
	}
	return out
}

func decodeVideoPriceRules(rules []map[string]any) []service.VideoPriceRule {
	data, _ := json.Marshal(rules)
	var out []service.VideoPriceRule
	_ = json.Unmarshal(data, &out)
	return out
}
