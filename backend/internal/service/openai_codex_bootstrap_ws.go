package service

import (
	"errors"
	"strings"

	coderws "github.com/coder/websocket"
	"github.com/tidwall/gjson"
)

const FunctionCallOutputMissingCallIDMessage = "function_call_output requires call_id: supply the original non-empty string ID of its matching tool call, plus that call's context or an authorized previous_response_id supported by the selected route"

// NormalizeOpenAIWSBootstrapContext runs before history recovery or outbound
// sanitizers for every response.create. It changes only verified synthetic
// context; a genuine output missing its original identity remains a rejection.
// A valid call ID alone does not authorize recovery: ownership, session/window,
// route support and submission-state checks still run on their existing paths.
func NormalizeOpenAIWSBootstrapContext(body []byte) ([]byte, *OpenAIWSClientCloseError) {
	if !gjson.ValidBytes(body) {
		return body, nil // existing frame parsing owns malformed JSON errors
	}
	kind := strings.TrimSpace(gjson.GetBytes(body, "type").String())
	if kind != "" && kind != "response.create" {
		return body, nil
	}
	body, _ = inspectToolEcho(body, true)
	normalized, _ := NormalizeCodexBootstrapContext(body)
	if ValidateFunctionCallOutputContextBytes(normalized).HasFunctionCallOutputMissingCallID {
		return normalized, NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation,
			"tool output requires original non-empty call_id and matching history",
			errors.New(FunctionCallOutputMissingCallIDMessage))
	}
	return normalized, nil
}
