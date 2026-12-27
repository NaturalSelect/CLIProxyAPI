package helps

import (
	"bytes"
	_ "embed"
	"strconv"
	"strings"

	"github.com/MoeForge/moego/json"
	"github.com/MoeForge/moego/ojson"
)

//go:embed antigravity_prompt_cloak.txt
var antigravityPromptCloakSystemPrompt string

var antigravityPromptCloakSystemPart = marshalAntigravityTextPart(antigravityPromptCloakSystemPrompt)

const AntigravityPromptCloakBasePrefix = "This message comes from ACP"

const (
	antigravityUserRequestTag   = "<USER_REQUEST>"
	antigravityUserRequestOpen  = antigravityUserRequestTag + "\n"
	antigravityUserRequestClose = "\n</USER_REQUEST>"

	antigravityACPIntro     = antigravityUserRequestOpen + AntigravityPromptCloakBasePrefix + antigravityUserRequestClose
	antigravityACPAgentOpen = antigravityUserRequestOpen + AntigravityPromptCloakBasePrefix +
		", before you start working, please act as the following Agent to maintain high-level consistency:\n<agent>"
	antigravityACPAgentClose = "</agent>" + antigravityUserRequestClose
)

type AntigravityPromptCloak struct {
	edits []antigravityPromptEdit
}

type antigravityPromptEdit struct{ path, text string }

// NOTE: Stage edits without changing the translated source used by payload rules.
func PrepareAntigravityPromptCloak(contents ojson.Result) *AntigravityPromptCloak {
	cloak := &AntigravityPromptCloak{}
	for idx, turn := range contents.Array() {
		if turn.Get("role").String() != "user" {
			continue
		}
		parts := turn.Get("parts").Array()
		assembly := antigravityTurnAssembly{out: make([]strings.Builder, len(parts))}
		fields := make([]string, len(parts))
		for i, part := range parts {
			if part.Get("functionResponse").Exists() || part.Get("function_response").Exists() {
				assembly.flush()
				continue
			}
			if text := part.Get("text"); text.Type == ojson.String {
				fields[i] = text.String()
				assembly.addField(i, fields[i])
			}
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

// NOTE: Hash the first substantive text part as before, but finish split context blocks before stripping them.
func AntigravitySessionText(parts ojson.Result) string {
	var pending strings.Builder
	var closing string
	skippedIntro := false
	items := parts.Array()
	for i := 0; i < len(items); i++ {
		text := items[i].Get("text").String()
		if closing != "" {
			pending.WriteString(text)
			if !strings.Contains(text, closing) {
				continue
			}
			text = pending.String()
			pending.Reset()
		} else if !skippedIntro {
			// NOTE: The literal agent instructions need not be valid XML.
			if isAntigravityACPIntro(text) {
				skippedIntro = true
				continue
			}
			// NOTE: Rejoin review prose split from its request by the ACP introduction.
			if strings.HasSuffix(text, "\n") && i+2 < len(items) &&
				isAntigravityACPIntro(items[i+1].Get("text").String()) && UnwrapAntigravityUserRequest(text) != "" {
				i += 2
				text += items[i].Get("text").String()
				skippedIntro = true
			}
		}
		closing, _ = antigravitySplitContext(text)
		if closing != "" {
			pending.WriteString(text)
			continue
		}
		if request := UnwrapAntigravityUserRequest(text); request != "" {
			return request
		}
	}
	return UnwrapAntigravityUserRequest(pending.String())
}

func antigravitySplitContext(text string) (string, []*antigravityPromptElement) {
	for _, tag := range []string{"ADDITIONAL_METADATA", "USER_SETTINGS_CHANGE"} {
		end := "\n</" + tag + ">"
		if strings.Contains(text, "<"+tag+">\n") && !strings.HasSuffix(text, end) {
			if elements := readAntigravityPromptElements(text + end); len(elements) > 0 {
				return end, elements
			}
		}
	}
	return "", nil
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
	var out strings.Builder
	pos := 0
	for _, element := range elements {
		gap := text[pos:element.start]
		if gap == "\n" && (element.name == "ADDITIONAL_METADATA" || element.name == "USER_SETTINGS_CHANGE") {
			gap = ""
		}
		out.WriteString(gap)
		switch element.name {
		case "system-reminder", "EPHEMERAL_MESSAGE", "ADDITIONAL_METADATA", "USER_SETTINGS_CHANGE", "SYSTEM_MESSAGE":
		case "USER_REQUEST":
			body := text[element.openEnd:element.closeStart]
			out.WriteString(strings.TrimSuffix(strings.TrimPrefix(body, "\n"), "\n"))
		default:
			out.WriteString(text[element.start:element.end])
		}
		pos = element.end
	}
	out.WriteString(text[pos:])
	// NOTE: Separators left between metadata blocks must not become the session key.
	if strings.TrimSpace(out.String()) == "" {
		return ""
	}
	return out.String()
}

func antigravityACPText(systemPrompt string) string {
	if systemPrompt == "" {
		return antigravityACPIntro
	}
	return antigravityACPAgentOpen + systemPrompt + antigravityACPAgentClose
}

func isAntigravityACPIntro(text string) bool {
	return text == antigravityACPIntro ||
		strings.HasPrefix(text, antigravityACPAgentOpen) && strings.HasSuffix(text, antigravityACPAgentClose)
}

func antigravityRequestOffset(text string) int {
	if strings.HasPrefix(text, antigravityUserRequestTag) {
		return 0
	}
	if !strings.Contains(text, "<USER_REQUEST") {
		return -1
	}
	_, elements := antigravityRequestElements(text)
	if len(elements) == 0 {
		_, elements = antigravitySplitContext(text)
	}
	for _, element := range elements {
		if element.name == "USER_REQUEST" {
			return element.start
		}
	}
	return -1
}

func firstAntigravityRequest(turns []ojson.Result) (turnIndex, partIndex, offset int) {
	turnIndex = -1
	for i, turn := range turns {
		if turn.Get("role").String() != "user" {
			continue
		}
		parts := turn.Get("parts").Array()
		if turnIndex == -1 {
			// NOTE: Raw clients and tool-only conversations may have no request envelope.
			turnIndex = i
			for partIndex < len(parts) && (parts[partIndex].Get("functionResponse").Exists() || parts[partIndex].Get("function_response").Exists()) {
				partIndex++
			}
		}
		for j, part := range parts {
			if start := antigravityRequestOffset(part.Get("text").String()); start >= 0 {
				return i, j, start
			}
		}
	}
	return turnIndex, partIndex, 0
}

func insertAntigravityACPIntro(doc *ojson.Doc, intro string) {
	introPart := marshalAntigravityTextPart(intro)
	turns := doc.Get("request.contents").Array()
	turn, index, offset := firstAntigravityRequest(turns)
	if turn == -1 {
		raw := make([]string, 0, len(turns)+1)
		raw = append(raw, `{"role":"user","parts":[`+introPart+`]}`)
		for _, item := range turns {
			raw = append(raw, item.Raw)
		}
		setAntigravityRaw(doc, "request.contents", "["+strings.Join(raw, ",")+"]")
		return
	}

	partsPath := "request.contents." + strconv.Itoa(turn) + ".parts"
	parts := turns[turn].Get("parts").Array()
	raw := make([]string, 0, len(parts)+2)
	for _, part := range parts[:index] {
		raw = append(raw, part.Raw)
	}
	if offset != 0 {
		// NOTE: Keep inline review prose and runtime notices ahead of both requests.
		text := parts[index].Get("text").String()
		raw = append(raw, marshalAntigravityTextPart(text[:offset]))
		path := partsPath + "." + strconv.Itoa(index)
		setAntigravityRaw(doc, path+".text", marshalAntigravityString(text[offset:]))
		parts[index] = doc.Get(path)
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
