package service

import (
	"context"
	"net/http"
)

func ms49BenchContext(ctx context.Context) (context.Context, func()) {
	return WithOpenAIRequestAnalysis(ctx)
}

func ms49BenchMetadata(s *OpenAIGatewayService, ctx context.Context, body []byte) ([]byte, error) {
	return s.PrepareOpenAIAgentReplayBodyContext(ctx, body)
}

func ms49BenchBind(req *http.Request, body []byte) { bindOpenAIReplayBody(req, body) }
