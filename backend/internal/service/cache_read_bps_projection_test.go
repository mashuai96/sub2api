package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCacheReadBillingBPSOriginalProjection(t *testing.T) {
	a := excelAccount()
	a.Extra["openai_excel_bps_cache_creation_as_input"] = true
	r := &OpenAIForwardResult{UpstreamEndpoint: "/basispoints/api/responses"}
	raw := OpenAIUsage{InputTokens: 1000, OutputTokens: 50, CacheReadInputTokens: 100,
		CacheCreationInputTokens: 200, CacheCreation5mTokens: 150, CacheCreation1hTokens: 50}
	projected := openAIBillingUsage(a, r, raw).billingUsageTokens()
	require.Equal(t, 900, projected.InputTokens)
	require.Zero(t, projected.CacheCreationTokens)
	require.Equal(t, 100, projected.CacheReadTokens)
	require.Equal(t, 200, raw.CacheCreationInputTokens, "evidence retains original upstream measurements")
	r.UpstreamEndpoint = "/v1/responses"
	ordinary := openAIBillingUsage(a, r, raw).billingUsageTokens()
	require.Equal(t, 700, ordinary.InputTokens)
	require.Equal(t, 200, ordinary.CacheCreationTokens)
}
