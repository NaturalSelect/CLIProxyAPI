package helps

import (
	"cmp"
	"slices"
	"strings"
)

type antigravityInputPosition int

const (
	antigravitySeparateStep antigravityInputPosition = iota
	antigravityReview
	antigravityRequest
	antigravityIdentity
	antigravityState
	antigravityReference
	antigravityImage
	antigravityAudio
	antigravitySettings
)

func antigravityInputOrder(tag, source string) antigravityInputPosition {
	switch tag {
	case "USER_REQUEST":
		return antigravityRequest
	case "USER_SETTINGS_CHANGE":
		return antigravitySettings
	case "ADDITIONAL_METADATA":
		return antigravityMetadataPosition(source)
	default:
		return antigravitySeparateStep
	}
}

func antigravityMetadataPosition(source string) antigravityInputPosition {
	switch source {
	case "sender":
		return antigravityIdentity
	case "environment_context", "user_info", "views", "scope":
		return antigravityState
	case "image_files", "image":
		return antigravityImage
	case "audio":
		return antigravityAudio
	default:
		return antigravityReference
	}
}

type antigravityInputEntry struct {
	position antigravityInputPosition
	tag      string
	text     string
}

type antigravityTurnAssembly struct {
	out           []strings.Builder
	fields        []int
	entries       []antigravityInputEntry
	empty         *strings.Builder
	sessionText   string
	contextFields antigravityContextFields
}

func (turn *antigravityTurnAssembly) add(field int, entry antigravityInputEntry) {
	if entry.text == "" {
		turn.empty = &turn.out[field]
		return
	}
	turn.fields = append(turn.fields, field)
	turn.entries = append(turn.entries, entry)
}

// NOTE: Parse fields independently, before ordering. Incomplete fragments can't validate each other.
func (turn *antigravityTurnAssembly) addField(field int, text string, native bool) {
	elements := readAntigravityPromptElements(text)
	if antigravityLiteralExample(text, elements) {
		elements = nil
		native = false
	}
	if turn.sessionText == "" {
		source, roots := text, elements
		if native && (len(elements) == 0 || turn.contextFields.closing != "") {
			// NOTE: Native envelopes can span media. Join context for selection only, never for mapping.
			source, roots = antigravityRequestElements(turn.contextFields.join(text))
		}
		if input := antigravityRequestText(source, roots, false); strings.TrimSpace(input) != "" {
			turn.sessionText = input
		}
	}
	if native && !antigravityHasInstructionMarkup(text, elements) {
		// NOTE: Native formatting is optional, but a User-Agent cannot authorize instructions.
		turn.flush()
		turn.out[field].WriteString(text)
		return
	}
	var previous antigravityInputEntry
	pos := 0
	for i, element := range elements {
		rule, ok := antigravityPromptXPathMappings.matchRoot(text, elements, i)
		if !ok || isAntigravityInstructionTag(rule.target(element.name)) {
			// NOTE: User markup cannot establish the origin of a runtime instruction.
			continue
		}
		entry := rule.inputEntry(text, element)
		prose := text[pos:element.start]
		if prose != "" && strings.TrimSpace(prose) == "" && previous.position == antigravityRequest && entry.position == antigravityRequest {
			// NOTE: Keep the source gap outside protected envelopes, not in a new request.
			gapTag := "USER_REQUEST"
			if previous.tag == "" || entry.tag == "" {
				gapTag = ""
			}
			turn.add(field, antigravityInputEntry{antigravityRequest, gapTag, prose})
			prose = ""
		} else if strings.TrimSpace(prose) != "" {
			// NOTE: Already rendered reviews are outside the native request. Never split ordinary prose by headings.
			if i == 0 && element.name == "USER_REQUEST" && strings.HasSuffix(prose, "\n") {
				turn.add(field, antigravityInputEntry{antigravityReview, "", strings.TrimSuffix(prose, "\n")})
			} else {
				turn.add(field, antigravityInputEntry{antigravityRequest, "USER_REQUEST", prose})
			}
			prose = ""
		}
		previous = entry
		if entry.position == antigravitySeparateStep {
			// NOTE: Runtime notices, history and results are separate steps, not fields of a submission.
			turn.flush()
			turn.out[field].WriteString(prose)
			rule.writeMapped(&turn.out[field], text, element)
		} else {
			if len(turn.entries) == 0 && pos > 0 && turn.empty == nil {
				turn.out[field].WriteString(prose)
			}
			turn.add(field, entry)
		}
		pos = element.end
	}
	if text == "" || strings.TrimSpace(text[pos:]) != "" {
		turn.add(field, antigravityInputEntry{antigravityRequest, "USER_REQUEST", text[pos:]})
	} else if pos == 0 || len(turn.entries) == 0 {
		turn.out[field].WriteString(text[pos:])
	}
}

func (element *antigravityPromptElement) requestBody(text string) string {
	body := text[element.openEnd:element.closeStart]
	if element.name == "USER_REQUEST" {
		return strings.TrimSuffix(strings.TrimPrefix(body, "\n"), "\n")
	}
	return body
}

func (rule antigravityPromptRule) target(source string) string {
	return cmp.Or(rule.wrap, rule.rename, source)
}

func antigravityHasInstructionMarkup(text string, elements []*antigravityPromptElement) bool {
	for _, element := range elements {
		if isAntigravityInstructionTag(antigravityPromptXPathMappings[element.name].target(element.name)) {
			return true
		}
	}
	if len(elements) != 0 {
		return false
	}
	// NOTE: Malformed fields are never parsed piecemeal. Only decide whether to wrap the whole field.
	for {
		_, rest, ok := strings.Cut(text, "<")
		if !ok {
			break
		}
		text = rest
		name := rest
		if end := strings.IndexAny(name, " \t\r\n/><"); end >= 0 {
			name = name[:end]
		}
		if isAntigravityInstructionTag(antigravityPromptXPathMappings[name].target(name)) {
			return true
		}
	}
	return false
}

func isAntigravityInstructionTag(tag string) bool {
	switch tag {
	case "system-reminder", "EPHEMERAL_MESSAGE", "SYSTEM_MESSAGE", "current_turn_system_message",
		"voice_instructions", "memory_session_notice", "fork_notice":
		return true
	}
	return false
}

func (rule antigravityPromptRule) inputEntry(text string, element *antigravityPromptElement) antigravityInputEntry {
	tag := rule.target(element.name)
	entry := antigravityInputEntry{position: antigravityInputOrder(tag, element.name), tag: tag}
	if entry.position == antigravitySeparateStep {
		return entry
	}
	var body strings.Builder
	if rule.wrap != "" || element.name == "USER_REQUEST" || len(element.attrs) != 0 {
		// NOTE: Keep protected requests and attributed envelopes whole. Only generated outer tags can be shared.
		entry.tag = rule.wrap
		rule.wrap = ""
		rule.writeMapped(&body, text, element)
	} else {
		rule.writeBody(&body, text, element)
	}
	entry.text = body.String()
	if element.name == tag && strings.HasPrefix(entry.text, "\n") && strings.HasSuffix(entry.text, "\n") {
		entry.text = strings.TrimSuffix(entry.text[1:], "\n")
	}
	if tag != "USER_REQUEST" && strings.TrimSpace(entry.text) == "" {
		entry.text = ""
	}
	return entry
}

// NOTE: Keep the original text slots so media, side channels and payload-rule indices never move.
func (turn *antigravityTurnAssembly) flush() {
	if turn.empty != nil {
		if len(turn.entries) == 0 {
			turn.empty.WriteString(antigravityUserRequestOpen + antigravityUserRequestClose)
		}
		turn.empty = nil
	}
	if len(turn.entries) == 0 {
		return
	}
	slices.SortStableFunc(turn.entries, func(a, b antigravityInputEntry) int {
		return cmp.Compare(a.position, b.position)
	})
	if turn.entries[0].position > antigravityRequest {
		turn.out[turn.fields[0]].WriteString(antigravityUserRequestOpen + antigravityUserRequestClose + "\n")
	}
	for i, entry := range turn.entries {
		out := &turn.out[turn.fields[i]]
		if i > 0 && (entry.position != antigravityRequest || turn.entries[i-1].position != antigravityRequest) {
			out.WriteByte('\n')
		}
		if entry.tag != "" && (i == 0 || turn.entries[i-1].tag != entry.tag) {
			out.WriteString("<" + entry.tag + ">\n")
		}
		out.WriteString(entry.text)
		if entry.tag != "" && (i+1 == len(turn.entries) || turn.entries[i+1].tag != entry.tag) {
			out.WriteString("\n</" + entry.tag + ">")
		}
	}
	turn.entries = turn.entries[:0]
	turn.fields = turn.fields[:0]
}
