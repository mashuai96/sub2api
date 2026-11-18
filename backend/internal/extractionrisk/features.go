package extractionrisk

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"unicode"

	"github.com/tidwall/gjson"
)

const maxSamples = 1000
const maxTaskBytes = 16384

type Features struct {
	Exact       string `json:"exact"`
	Template    string `json:"template"`
	Dataset     bool   `json:"dataset"`
	Eligible    bool   `json:"eligible"`
	Opaque      bool   `json:"opaque"`
	Model       string `json:"model"`
	MaxOutput   int64  `json:"max_output"`
	Output      int    `json:"output"`
	OutputKnown bool   `json:"output_known"`
}

var variablePart = regexp.MustCompile(`(?i)(https?://[^\s]+|\b[0-9a-f]{8}-[0-9a-f-]{20,}\b|\b\d+(?:[.,]\d+)*\b)`)

func fingerprint(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

// Inspect only the newest user task, never system prompts, tool output or replayed
// history. Large/ambiguous requests still count against quotas but not similarity.
func Extract(body []byte) Features {
	f := Features{}
	if !gjson.ValidBytes(body) {
		return f
	}
	view := gjson.ParseBytes(body)
	if r := view.Get("response"); r.IsObject() && view.Get("type").String() == "response.create" {
		view = r
	}
	// GJSON substrings can retain the whole request while a stream is active.
	f.Model = strings.Clone(strings.TrimSpace(view.Get("model").String()))
	for _, k := range []string{"max_output_tokens", "max_completion_tokens", "max_tokens"} {
		if n := view.Get(k).Int(); n > 0 {
			f.MaxOutput = n
			break
		}
	}
	for _, k := range []string{"previous_response_id", "conversation", "conversation_id", "thread_id"} {
		v := view.Get(k)
		if v.Exists() && v.Type != gjson.Null && v.String() != "" {
			f.Opaque = true
		}
	}
	var task string
	input := view.Get("input")
	if input.Type == gjson.String {
		task = input.String()
	} else {
		if !input.IsArray() {
			input = view.Get("messages")
		}
		if input.IsArray() {
			// Only bounded inspection; reasoning ciphertext and tool-only turns
			// cannot be silently migrated or presented as independent tasks.
			count := 0
			input.ForEach(func(_, item gjson.Result) bool {
				count++
				if count > 512 {
					task = ""
					f.Opaque = true
					return false
				}
				if item.Get("encrypted_content").Exists() || item.Get("type").String() == "item_reference" {
					f.Opaque = true
				}
				if item.Get("type").String() == "function_call_output" {
					f.Opaque = true
				}
				role := item.Get("role").String()
				if role == "tool" {
					f.Opaque = true
				}
				if role != "user" {
					return true
				}
				content := item.Get("content")
				if content.Type == gjson.String {
					task = content.String()
					return true
				}
				var b strings.Builder
				if content.IsArray() {
					content.ForEach(func(_, part gjson.Result) bool {
						t := part.Get("type").String()
						if t != "text" && t != "input_text" {
							return true
						}
						text := part.Get("text").String()
						if b.Len()+len(text) > maxTaskBytes {
							b.Reset()
							return false
						}
						b.WriteString(text)
						b.WriteByte('\n')
						return true
					})
				}
				task = b.String()
				return true
			})
		}
	}
	task = strings.TrimSpace(task)
	if f.Opaque || len(task) < 40 || len(task) > maxTaskBytes {
		return f
	}
	normalized := strings.ToLower(strings.Join(strings.FieldsFunc(task, unicode.IsSpace), " "))
	f.Exact = fingerprint(normalized)
	// Preserve words: a common system prefix or a short generic instruction
	// cannot turn arbitrary conversations into one matching template.
	template := variablePart.ReplaceAllString(normalized, "#")
	f.Template = fingerprint(template)
	datasetTerms := []string{"training dataset", "training pair", "training examples", "instruction-output pairs", "instruction response pairs", "训练数据集", "训练样本", "问答对数据集", "生成训练对"}
	for _, term := range datasetTerms {
		if strings.Contains(normalized, term) {
			f.Dataset = true
			break
		}
	}
	f.Eligible = true
	return f
}

func Evaluate(p Policy, requests5m, requests15m int, samples []Features) Evidence {
	e := Evidence{Requests5m: requests5m, Requests15m: requests15m, SampleLimit: maxSamples}
	distinct := map[string]bool{}
	templates := map[string]int{}
	datasets, band := 0, 0
	for _, f := range samples {
		if !f.Eligible || f.Exact == "" || distinct[f.Exact] {
			continue
		}
		distinct[f.Exact] = true
		templates[f.Template]++
		e.LargestTemplate = max(e.LargestTemplate, templates[f.Template])
		if f.Dataset {
			datasets++
		}
		if f.OutputKnown {
			e.OutputSamples++
			if f.Output >= p.OutputBandMin && f.Output <= p.OutputBandMax {
				band++
			}
		}
	}
	e.Distinct = len(distinct)
	if e.Distinct > 0 {
		e.TemplateRatio = float64(e.LargestTemplate) / float64(e.Distinct)
		e.DatasetRatio = float64(datasets) / float64(e.Distinct)
	}
	if e.OutputSamples > 0 {
		e.OutputBandRatio = float64(band) / float64(e.OutputSamples)
	}
	corroborated := e.DatasetRatio >= p.CorroborationRatio || (e.OutputSamples >= p.MinDistinct && e.OutputBandRatio >= p.CorroborationRatio)
	e.Matched = (e.Requests5m >= p.Volume5m || e.Requests15m >= p.Volume15m) && e.Distinct >= p.MinDistinct && e.TemplateRatio >= p.TemplateRatio && corroborated
	return e
}
