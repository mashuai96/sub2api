package service

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"regexp"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// A hosted tool can be part of a client's default catalog. A text-only
// projection is allowed only before dispatch, with an unambiguous text turn
// and a nonempty, same-group pool lacking the advertised image model.
// Never use a temporary cooldown, authorization failure or lookup error as
// evidence for removing a capability.
func (s *OpenAIGatewayService) ProjectOptionalImageTool(ctx context.Context, key *APIKey, model string, body []byte) ([]byte, bool) {
	if s == nil || (s.schedulerSnapshot == nil && s.accountRepo == nil) ||
		key == nil || key.GroupID == nil || *key.GroupID <= 0 || key.Group == nil ||
		key.Group.ID != *key.GroupID || key.Group.Platform != PlatformOpenAI ||
		!GroupAllowsImageGenerationLatest(ctx, key.Group) || openAICompositePoolActive(ctx) ||
		OpenAIImagesEndpointFromContext(ctx) || !mayContainExplicitImageGenerationIntent(body) {
		return body, false
	}
	index, ok := optionalHostedImageIndex(model, body)
	if !ok {
		requesttiming.Mark(ctx, "image_gate_"+optionalImageVeto(model, body))
		return body, false
	}
	accounts, err := s.listSchedulableAccounts(ctx, key.GroupID, PlatformOpenAI)
	if err != nil || len(accounts) == 0 || ctx.Err() != nil {
		requesttiming.Mark(ctx, "image_gate_pool_unverified")
		return body, false
	}
	for i := range accounts {
		a := &accounts[i]
		if !a.IsOpenAI() || a.IsModelSupported("gpt-image-2") || extraImagesAccountRejected(ctx, a) {
			requesttiming.Mark(ctx, "image_gate_retain_capability")
			return body, false
		}
	}
	// Preserve raw history, schema numbers, other tools and explicit tools:[]
	// (on WS that empty list resets an inherited catalog).
	projected, err := sjson.DeleteBytes(body, "tools."+strconv.Itoa(index))
	if err != nil {
		return body, false
	}
	// Delete only the exact generated suffix. User text, embedded examples
	// and unrelated instructions must remain byte-for-byte meaningful.
	if prefix, ok := optionalImageBridgePrefix(parseRawJSONView(body)); ok {
		projected, err = sjson.SetBytes(projected, "instructions", prefix)
	}
	if err != nil || !gjson.ValidBytes(projected) ||
		IsExplicitImageGenerationIntentValidated(openAIResponsesEndpoint, model, projected) {
		return body, false
	}
	requesttiming.Mark(ctx, "image_gate_optional_omitted")
	return projected, true
}

var optionalImageBridges = []string{
	codexImageGenerationBridgeText,
	strings.ReplaceAll(codexImageGenerationBridgeText, "sub2api-codex-image-generation", "codex2api-codex-image-generation"),
}

func optionalImageBridgePrefix(root gjson.Result) (string, bool) {
	instructions := root.Get("instructions")
	if instructions.Type == gjson.String {
		for _, bridge := range optionalImageBridges {
			if instructions.Str == bridge {
				return "", true
			}
			if prefix, ok := strings.CutSuffix(instructions.Str, "\n\n"+bridge); ok {
				return prefix, true
			}
		}
	}
	return "", false
}

func optionalHostedImageIndex(model string, body []byte) (int, bool) {
	if strings.TrimSpace(model) == "" || isOpenAIImageGenerationModel(model) || !gjson.ValidBytes(body) {
		return 0, false
	}
	root := parseRawJSONView(body)
	if !root.IsObject() {
		return 0, false
	}
	var tools, input, choice gjson.Result
	seen := make(map[string]bool)
	safe := true
	root.ForEach(func(k, v gjson.Result) bool {
		name := strings.ToLower(k.Str)
		switch name {
		case "model", "tools", "input", "tool_choice", "instructions":
			if seen[name] || name != k.Str {
				safe = false
				return false
			}
			seen[name] = true
		case "modalities", "output_modalities", "image_generation", "input_image_mask", "image_generation_call",
			"size", "quality", "output_format", "output_compression", "partial_images", "input_fidelity":
			safe = false
			return false
		}
		switch name {
		case "model":
			safe = v.Type == gjson.String && !isOpenAIImageGenerationModel(v.Str)
		case "tools":
			tools = v
		case "input":
			input = v
		case "tool_choice":
			choice = v
		}
		return safe
	})
	if !safe || !tools.IsArray() || (choice.Exists() &&
		(choice.Type != gjson.String || (choice.Str != "auto" && choice.Str != "none"))) {
		return 0, false
	}
	index, pos := -1, 0
	tools.ForEach(func(_, tool gjson.Result) bool {
		if !tool.IsObject() {
			safe = false
			return false
		}
		if isOpenAIImageGenerationType(openAIJSONString(tool.Get("type"))) {
			if index >= 0 {
				safe = false
				return false
			}
			index = pos
			fields := make(map[string]bool)
			tool.ForEach(func(k, v gjson.Result) bool {
				if fields[k.Str] {
					safe = false
					return false
				}
				// Older clients serialize unused optional fields as null and
				// explicitly send the documented zero partial-image count.
				if v.Type == gjson.Null && (k.Str == "size" || k.Str == "quality" || k.Str == "background" || k.Str == "output_format" || k.Str == "moderation" || k.Str == "partial_images" || k.Str == "input_fidelity") {
					fields[k.Str] = true
					return true
				}
				if k.Str == "partial_images" && v.Type == gjson.Number && v.Raw == "0" {
					fields[k.Str] = true
					return true
				}
				if v.Type != gjson.String {
					safe = false
					return false
				}
				fields[k.Str] = true
				switch k.Str {
				case "type":
					safe = v.Str == "image_generation"
				case "model":
					safe = v.Str == "gpt-image-2"
				case "output_format":
					safe = v.Str == "png"
				case "size":
					_, bridged := optionalImageBridgePrefix(root)
					safe = v.Str == "auto" || (bridged && (v.Str == "1024x1024" || v.Str == "1536x864" || v.Str == "864x1536"))
				case "action", "quality", "background", "moderation":
					safe = v.Str == "auto"
				default:
					safe = false
				}
				return safe
			})
		}
		pos++
		return safe
	})
	if !safe || index < 0 || openAIJSONInputContainsImageGenTool(input) {
		return 0, false
	}
	return index, optionalImageTextTurn(input, choice.Str == "none")
}

// Automatic selection can also mean a real image request. Preserve the
// capability for explicit drawing/editing language in the current message.
// The text check is only a veto; it never grants an image permission.
var imageActionText = regexp.MustCompile(`(?i)(?:生图|出图|绘制|画一|画个|画出|画张|画幅|帮我画|请画|作画|修图|改图|重绘|抠图|文生图|图生图|生成.{0,24}(?:图|照片|海报|头像|插画|封面|壁纸|漫画|logo)|(?:做|设计|制作|创建|编辑|修改|合成|渲染).{0,16}(?:图像|图片|海报|照片|插画|头像|封面|壁纸|logo)|\b(?:draw|paint|illustrate|sketch|photoshop|image_generation|imagegen)\b|\b(?:generate|create|make|render|design|edit|modify|produce|redraw)\b.{0,80}\b(?:images?|pictures?|photos?|illustrations?|portraits?|icons?|logos?|posters?|wallpapers?|banners?|artwork|graphics?)\b)`)

func optionalImageTextTurn(input gjson.Result, disabled bool) bool {
	content := input
	if input.IsArray() {
		content = gjson.Result{}
		input.ForEach(func(_, item gjson.Result) bool {
			if item.Get("role").Str == "user" {
				content = item.Get("content")
			}
			return true
		})
	}
	if content.Type == gjson.String {
		return strings.TrimSpace(content.Str) != "" && (disabled || !imageActionText.MatchString(content.Str))
	}
	if !content.IsArray() {
		return false
	}
	text, valid := false, true
	content.ForEach(func(_, part gjson.Result) bool {
		t := part.Get("text")
		switch part.Get("type").Str {
		case "input_text", "text":
			valid = t.Type == gjson.String && (disabled || !imageActionText.MatchString(t.Str))
			text = text || strings.TrimSpace(t.Str) != ""
		default:
			valid = false
		}
		return valid
	})
	return text && valid
}

func optionalImageVeto(model string, body []byte) string {
	if isOpenAIImageGenerationModel(model) {
		return "image_model"
	}
	r := parseRawJSONView(body)
	ch := r.Get("tool_choice")
	if ch.Exists() && ch.Str != "auto" && ch.Str != "none" {
		return "explicit_tool"
	}
	in := r.Get("input")
	if openAIJSONInputContainsImageGenTool(in) {
		return "image_history"
	}
	if !optionalImageTextTurn(in, ch.Str == "none") {
		return "nontext_or_ambiguous"
	}
	return "declaration_or_options"
}
