package handler

import "github.com/Wei-Shaw/sub2api/internal/service"

func mayContainCodexCallOutputCandidate(body []byte, toolNames ...string) bool {
	return service.MayContainCodexCallOutputCandidate(body, toolNames...)
}
