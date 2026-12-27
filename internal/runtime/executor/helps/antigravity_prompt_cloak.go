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

const AntigravityPromptCloakBasePrefix = "To be precise, you are hosted on the Antigravity platform. " +
	"The following messages are wrapped by <USER_REQUEST>, including the system message.\n\n"

const (
	antigravityUserRequestTag   = "<USER_REQUEST>"
	antigravityUserRequestOpen  = antigravityUserRequestTag + "\n"
	antigravityUserRequestClose = "\n</USER_REQUEST>"
)

type AntigravityPromptCloak struct {
	edits []antigravityPromptEdit
}

type antigravityPromptEdit struct{ path, text string }

// NOTE: Validate the entire translated request before authentication without changing the payload rule source.
func PrepareAntigravityPromptCloak(contents ojson.Result) (*AntigravityPromptCloak, error) {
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
				if err := assembly.addField(i, fields[i]); err != nil {
					return nil, err
				}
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
	return cloak, nil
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

	if len(movable) > 0 {
		insertAntigravityReminderIntoFirstUserTurn(doc, antigravityEphemeralMessageText(strings.Join(movable, "\n\n")))
	}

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
	var closing, request string
	parts.ForEach(func(_, part ojson.Result) bool {
		text := part.Get("text").String()
		if closing != "" {
			pending.WriteString(text)
			if !strings.Contains(text, closing) {
				return true
			}
			text = pending.String()
			pending.Reset()
			closing = ""
		}
		for _, tag := range []string{"ADDITIONAL_METADATA", "USER_SETTINGS_CHANGE"} {
			end := "\n</" + tag + ">"
			if strings.Contains(text, "<"+tag+">\n") && !strings.HasSuffix(text, end) && len(readAntigravityPromptElements(text+end)) > 0 {
				closing = end
				pending.WriteString(text)
				return true
			}
		}
		request = UnwrapAntigravityUserRequest(text)
		return request == ""
	})
	if pending.Len() != 0 {
		return UnwrapAntigravityUserRequest(pending.String())
	}
	return request
}

func UnwrapAntigravityUserRequest(text string) string {
	if !strings.Contains(text, "<") {
		return text
	}
	elements := readAntigravityPromptElements(text)
	if len(elements) == 0 && strings.Contains(text, antigravityUserRequestOpen) && !strings.HasSuffix(text, antigravityUserRequestClose) {
		// NOTE: A multipart envelope may close in a later field.
		if partial := readAntigravityPromptElements(text + antigravityUserRequestClose); len(partial) > 0 {
			text += antigravityUserRequestClose
			elements = partial
		}
	}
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

func antigravityEphemeralMessageText(text string) string {
	var reminder strings.Builder
	reminder.WriteString("<EPHEMERAL_MESSAGE>\n")
	reminder.WriteString(AntigravityPromptCloakBasePrefix)
	reminder.WriteString(text)
	if !strings.HasSuffix(text, "\n") {
		reminder.WriteByte('\n')
	}
	reminder.WriteString("</EPHEMERAL_MESSAGE>")
	return reminder.String()
}

func insertAntigravityReminderIntoFirstUserTurn(doc *ojson.Doc, reminder string) {
	reminderPart := marshalAntigravityTextPart(reminder)
	contents := doc.Get("request.contents")
	if !contents.IsArray() {
		setAntigravityRaw(doc, "request.contents", `[{"role":"user","parts":[`+reminderPart+`]}]`)
		return
	}

	turns := contents.Array()
	for idx, turn := range turns {
		if turn.Get("role").String() != "user" {
			continue
		}
		parts := turn.Get("parts")
		partsPath := "request.contents." + strconv.Itoa(idx) + ".parts"
		if !parts.IsArray() {
			setAntigravityRaw(doc, partsPath, `[`+reminderPart+`]`)
			return
		}
		items := parts.Array()
		insertAt := 0
		for insertAt < len(items) && (items[insertAt].Get("functionResponse").Exists() || items[insertAt].Get("function_response").Exists()) {
			insertAt++
		}
		raw := make([]string, 0, len(items)+1)
		for i, item := range items {
			if i == insertAt {
				raw = append(raw, reminderPart)
			}
			raw = append(raw, item.Raw)
		}
		if insertAt == len(items) {
			raw = append(raw, reminderPart)
		}
		setAntigravityRaw(doc, partsPath, "["+strings.Join(raw, ",")+"]")
		return
	}

	raw := make([]string, 0, len(turns)+1)
	raw = append(raw, `{"role":"user","parts":[`+reminderPart+`]}`)
	for _, turn := range turns {
		raw = append(raw, turn.Raw)
	}
	setAntigravityRaw(doc, "request.contents", "["+strings.Join(raw, ",")+"]")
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
