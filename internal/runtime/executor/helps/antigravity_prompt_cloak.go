package helps

import (
	"bytes"
	_ "embed"
	"strconv"
	"strings"

	"github.com/MoeForge/moego/json"
	"github.com/MoeForge/moego/ojson"
	translatorcommon "github.com/router-for-me/CLIProxyAPI/v8/internal/translator/common"
)

//go:embed antigravity_prompt_cloak.txt
var antigravityPromptCloakSystemPrompt string

var antigravityPromptCloakSystemPart = marshalAntigravityTextPart(antigravityPromptCloakSystemPrompt)

const AntigravityPromptCloakBasePrefix = "This message comes from ACP"

const (
	antigravityUserRequestTag   = "<USER_REQUEST>"
	antigravityUserRequestOpen  = antigravityUserRequestTag + "\n"
	antigravityUserRequestClose = "\n</USER_REQUEST>"

	antigravityACPSeparator  = "\n\n"
	antigravityACPAgentOpen  = ", before you start working, please act as the following Agent to maintain high-level consistency:\n<agent>"
	antigravityACPAgentClose = "</agent>"
)

type AntigravityPromptCloak struct {
	edits       []antigravityPromptEdit
	SessionText string
}

type antigravityPromptEdit struct{ path, text string }

// NOTE: Stage edits without changing the translated source used by payload rules.
func PrepareAntigravityPromptCloak(contents ojson.Result) *AntigravityPromptCloak {
	return PrepareAntigravityPromptCloakWithOrigins(contents, nil, false)
}

func PrepareAntigravityPromptCloakWithOrigins(contents ojson.Result, origins *translatorcommon.PromptOrigins, native bool) *AntigravityPromptCloak {
	cloak := &AntigravityPromptCloak{}
	matched := origins.Match(contents)
	for idx, turn := range contents.Array() {
		if !translatorcommon.IsAntigravityUserTurnRole(turn.Get("role")) {
			continue
		}
		parts := turn.Get("parts").Array()
		assembly := antigravityTurnAssembly{out: make([]strings.Builder, len(parts)), sessionText: cloak.SessionText}
		fields := make([]string, len(parts))
		for i, part := range parts {
			if isAntigravityFunctionResponse(part) {
				assembly.flush()
				continue
			}
			if text := part.Get("text"); text.Type == ojson.String {
				fields[i] = text.String()
				switch matched[[2]int{idx, i}] {
				case translatorcommon.InstructionText:
					assembly.flush()
					assembly.out[i].WriteString(fields[i])
				case translatorcommon.DocumentText:
					assembly.add(i, antigravityInputEntry{antigravityReference, "ADDITIONAL_METADATA", fields[i]})
				default:
					assembly.addField(i, fields[i], native)
				}
			}
		}
		cloak.SessionText = assembly.sessionText
		if cloak.SessionText == "" {
			cloak.SessionText = assembly.contextFields.pending.String()
		}
		assembly.flush()
		for i, original := range fields {
			if text := assembly.out[i].String(); text != original {
				path := "request.contents." + strconv.Itoa(idx) + ".parts." + strconv.Itoa(i) + ".text"
				cloak.edits = append(cloak.edits, antigravityPromptEdit{path, text})
			}
		}
	}
	return cloak
}

func (cloak *AntigravityPromptCloak) Apply(doc *ojson.Doc) {
	var texts, extraParts []string
	for _, path := range []string{"request.systemInstruction", "request.system_instruction"} {
		instruction := doc.Get(path)
		if !instruction.Exists() {
			continue
		}
		if instruction.Type == ojson.String {
			texts = append(texts, instruction.String())
			continue
		}
		instruction.Get("parts").ForEach(func(_, part ojson.Result) bool {
			if part.Get("text").Type == ojson.String {
				texts = append(texts, part.Get("text").String())
			} else {
				extraParts = append(extraParts, part.Raw)
			}
			return true
		})
	}

	movable := make([]string, 0, len(texts))
	for _, text := range texts {
		if strings.TrimSpace(text) != "" {
			movable = append(movable, text)
		}
	}

	for _, edit := range cloak.edits {
		setAntigravityRaw(doc, edit.path, marshalAntigravityString(edit.text))
	}

	insertAntigravityACPIntro(doc, antigravityACPText(strings.Join(movable, "\n\n")))

	staticParts := append([]string{antigravityPromptCloakSystemPart}, extraParts...)
	instruction := `{"role":"user","parts":[` + strings.Join(staticParts, ",") + `]}`
	setAntigravityRaw(doc, "request.systemInstruction", instruction)
	// Deleting a missing key is not an error; any other failure leaves the document unchanged.
	_ = doc.Delete("request.system_instruction")
}

// NOTE: The native Antigravity client already wraps its own user text, so its requests must not be wrapped again.
func IsAntigravityClientUserAgent(userAgent string) bool {
	const prefix = "antigravity"
	value := strings.TrimSpace(userAgent)
	return len(value) >= len(prefix) && strings.EqualFold(value[:len(prefix)], prefix)
}

func isAntigravityFunctionResponse(part ojson.Result) bool {
	return translatorcommon.GeminiPartFunctionResponse(part).Exists()
}

// NOTE: Hash the first substantive text part as before, but finish split context blocks before stripping them.
func AntigravitySessionText(parts ojson.Result) string {
	var fields antigravityContextFields
	for _, part := range parts.Array() {
		if isAntigravityFunctionResponse(part) {
			continue
		}
		text := part.Get("text").String()
		if fields.closing == "" {
			// NOTE: Remove literal agent instructions before parsing potentially split XML.
			text = stripAntigravityACPIntro(text)
		}
		if request := UnwrapAntigravityUserRequest(fields.join(text)); strings.TrimSpace(request) != "" {
			return request
		}
	}
	return UnwrapAntigravityUserRequest(fields.pending.String())
}

type antigravityContextFields struct {
	pending strings.Builder
	closing string
}

func (fields *antigravityContextFields) join(text string) string {
	if fields.closing != "" {
		fields.pending.WriteString(text)
		if !strings.Contains(text, fields.closing) {
			return ""
		}
		text = fields.pending.String()
		fields.pending.Reset()
	}
	fields.closing = antigravitySplitContext(text)
	if fields.closing != "" {
		fields.pending.WriteString(text)
		return ""
	}
	return text
}

func antigravitySplitContext(text string) string {
	for _, tag := range []string{"ADDITIONAL_METADATA", "USER_SETTINGS_CHANGE"} {
		end := "\n</" + tag + ">"
		if strings.Contains(text, "<"+tag+">\n") && !strings.HasSuffix(text, end) && len(readAntigravityPromptElements(text+end)) > 0 {
			return end
		}
	}
	return ""
}

func antigravityRequestElements(text string) (string, []*antigravityPromptElement) {
	elements := readAntigravityPromptElements(text)
	if len(elements) == 0 && strings.Contains(text, antigravityUserRequestOpen) && !strings.HasSuffix(text, antigravityUserRequestClose) {
		// NOTE: A multipart envelope may close in a later field.
		if partial := readAntigravityPromptElements(text + antigravityUserRequestClose); len(partial) > 0 {
			return text + antigravityUserRequestClose, partial
		}
	}
	return text, elements
}

func UnwrapAntigravityUserRequest(text string) string {
	if !strings.Contains(text, "<") {
		return text
	}
	text, elements := antigravityRequestElements(text)
	if len(elements) == 0 {
		// NOTE: Injected instructions and plain-text fallbacks may contain unescaped markup.
		if strings.HasPrefix(text, "<EPHEMERAL_MESSAGE>") && strings.HasSuffix(text, "</EPHEMERAL_MESSAGE>") ||
			strings.HasPrefix(text, "<system-reminder>") && strings.HasSuffix(text, "</system-reminder>") {
			return ""
		}
		if rest, ok := strings.CutPrefix(text, antigravityUserRequestOpen); ok {
			return strings.TrimSuffix(rest, antigravityUserRequestClose)
		}
		return text
	}
	if antigravityLiteralExample(text, elements) {
		return text
	}
	return antigravityRequestText(text, elements, true)
}

func antigravityRequestText(text string, elements []*antigravityPromptElement, rendered bool) string {
	if len(elements) == 0 {
		return text
	}
	var out strings.Builder
	pos := 0
	previousRequest := false
	for i, element := range elements {
		rule, known := antigravityPromptXPathMappings.matchRoot(text, elements, i)
		target := rule.target(element.name)
		if !known || !rendered && isAntigravityInstructionTag(target) {
			continue
		}
		request := target == "USER_REQUEST"
		gap := text[pos:element.start]
		if strings.TrimSpace(gap) != "" || (previousRequest && request) {
			out.WriteString(gap)
		}
		if request {
			out.WriteString(element.requestBody(text))
		}
		previousRequest = request
		pos = element.end
	}
	if strings.TrimSpace(text[pos:]) != "" {
		out.WriteString(text[pos:])
	}
	return out.String()
}

func antigravityACPText(systemPrompt string) string {
	if systemPrompt == "" {
		return AntigravityPromptCloakBasePrefix
	}
	return AntigravityPromptCloakBasePrefix + antigravityACPAgentOpen + systemPrompt + antigravityACPAgentClose
}

func stripAntigravityACPIntro(text string) string {
	if !strings.Contains(text, AntigravityPromptCloakBasePrefix) {
		return text
	}
	start := antigravityRequestBodyOffset(text)
	if start < 0 {
		return text
	}
	rest, ok := strings.CutPrefix(text[start:], "\n"+AntigravityPromptCloakBasePrefix)
	if !ok {
		return text
	}
	if prompt, agent := strings.CutPrefix(rest, antigravityACPAgentOpen); agent {
		_, rest, ok = strings.Cut(prompt, antigravityACPAgentClose+antigravityACPSeparator)
		if ok {
			return text[:start+1] + rest
		}
		_, rest, ok = strings.Cut(prompt, antigravityACPAgentClose+antigravityUserRequestClose)
		if !ok {
			return text
		}
		return text[:start+1] + antigravityUserRequestClose + rest
	}
	if user, merged := strings.CutPrefix(rest, antigravityACPSeparator); merged {
		return text[:start+1] + user
	}
	if strings.HasPrefix(rest, antigravityUserRequestClose) {
		return text[:start+1] + rest
	}
	return text
}

func firstAntigravityRequest(turns []ojson.Result) (turnIndex, partIndex, offset int) {
	turnIndex = -1
	for i, turn := range turns {
		if !translatorcommon.IsAntigravityUserTurnRole(turn.Get("role")) {
			continue
		}
		parts := turn.Get("parts").Array()
		if turnIndex == -1 {
			// NOTE: Raw clients and tool-only conversations may have no request envelope.
			turnIndex = i
			for partIndex < len(parts) && (isAntigravityFunctionResponse(parts[partIndex]) || !parts[partIndex].Get("text").Exists()) {
				partIndex++
			}
		}
		for j, part := range parts {
			if isAntigravityFunctionResponse(part) {
				continue
			}
			if start := antigravityRequestBodyOffset(part.Get("text").String()); start >= 0 {
				return i, j, start
			}
		}
	}
	return turnIndex, partIndex, -1
}

func mergeAntigravityACPIntro(text string, offset int, intro string) string {
	opening, rest := text[:offset], text[offset:]
	if before, ok := strings.CutSuffix(opening, "/>"); ok {
		return before + ">\n" + intro + antigravityUserRequestClose + rest
	}
	rest = strings.TrimPrefix(rest, "\n")
	if strings.HasPrefix(rest, "</USER_REQUEST>") {
		rest = "\n" + rest
	}
	if !strings.HasPrefix(rest, antigravityUserRequestClose) {
		intro += antigravityACPSeparator
	}
	return opening + "\n" + intro + rest
}

func insertAntigravityACPIntro(doc *ojson.Doc, intro string) {
	turns := doc.Get("request.contents").Array()
	turn, index, offset := firstAntigravityRequest(turns)
	partsPath := "request.contents." + strconv.Itoa(turn) + ".parts"
	if offset >= 0 {
		path := partsPath + "." + strconv.Itoa(index) + ".text"
		text := doc.Get(path).String()
		merged := mergeAntigravityACPIntro(text, offset, intro)
		setAntigravityRaw(doc, path, marshalAntigravityString(merged))
		return
	}

	introPart := marshalAntigravityTextPart(antigravityUserRequestOpen + intro + antigravityUserRequestClose)
	if turn == -1 {
		raw := make([]string, 0, len(turns)+1)
		raw = append(raw, `{"role":"user","parts":[`+introPart+`]}`)
		for _, item := range turns {
			raw = append(raw, item.Raw)
		}
		setAntigravityRaw(doc, "request.contents", "["+strings.Join(raw, ",")+"]")
		return
	}

	parts := turns[turn].Get("parts").Array()
	raw := make([]string, 0, len(parts)+1)
	for _, part := range parts[:index] {
		raw = append(raw, part.Raw)
	}
	raw = append(raw, introPart)
	for _, part := range parts[index:] {
		raw = append(raw, part.Raw)
	}
	setAntigravityRaw(doc, partsPath, "["+strings.Join(raw, ",")+"]")
}

// setAntigravityRaw sets a raw JSON value and leaves the document unchanged on failure.
func setAntigravityRaw(doc *ojson.Doc, path, raw string) {
	_ = doc.SetRaw(path, raw)
}

// NOTE: The injected tags must stay literal rather than HTML-escaped.
func marshalAntigravityString(text string) string {
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(text); err != nil {
		return `""`
	}
	return strings.TrimSuffix(encoded.String(), "\n")
}

func marshalAntigravityTextPart(text string) string {
	return `{"text":` + marshalAntigravityString(text) + `}`
}
