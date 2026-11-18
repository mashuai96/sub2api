package admin

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVideoGroupRequestsRejectMissingAndNullRulePrice(t *testing.T) {
	for _, payload := range []string{
		`{"video_price_rules":[{"mode":"per_second"}]}`,
		`{"video_price_rules":[{"mode":"per_second","unit_price":null}]}`,
	} {
		var create CreateGroupRequest
		require.Error(t, json.Unmarshal([]byte(payload), &create))
		var update UpdateGroupRequest
		require.Error(t, json.Unmarshal([]byte(payload), &update))
	}
	for _, payload := range []string{
		`{"video_price_rules":[{"mode":"per_second","unit_price":0}]}`,
		`{"video_price_rules":[]}`,
		`{}`,
	} {
		var create CreateGroupRequest
		require.NoError(t, json.Unmarshal([]byte(payload), &create))
		var update UpdateGroupRequest
		require.NoError(t, json.Unmarshal([]byte(payload), &update))
	}
}
