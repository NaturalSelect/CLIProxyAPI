package helps

import (
	"encoding/xml"
	"io"
	"strings"
)

type antigravityPromptElement struct {
	name                            string
	start, openEnd, closeStart, end int
	attrs                           []xml.Attr
	children                        []*antigravityPromptElement
}

// NOTE: Keep source spans instead of re-encoding tokens. Malformed fields are plain text, even after a valid element.
func readAntigravityPromptElements(text string) []*antigravityPromptElement {
	if !strings.Contains(text, "<") {
		return nil
	}
	const prefix = "<raw>"
	decoder := xml.NewDecoder(strings.NewReader(prefix + text + "</raw>"))
	if _, err := decoder.Token(); err != nil {
		return nil
	}
	var root antigravityPromptElement
	stack := []*antigravityPromptElement{&root}
	for {
		start := int(decoder.InputOffset()) - len(prefix)
		token, err := decoder.Token()
		if err != nil {
			return nil
		}
		end := int(decoder.InputOffset()) - len(prefix)
		switch tok := token.(type) {
		case xml.StartElement:
			if len(tok.Attr) > 1 {
				seen := make(map[xml.Name]bool, len(tok.Attr))
				for _, attr := range tok.Attr {
					if seen[attr.Name] {
						return nil
					}
					seen[attr.Name] = true
				}
			}
			// NOTE: Token resolves namespace aliases. Match the literal qualified name, never a namespace URI.
			name := text[start+1 : end]
			name = name[:strings.IndexAny(name, " \t\r\n/>")]
			element := &antigravityPromptElement{name: name, attrs: tok.Attr, start: start, openEnd: end}
			parent := stack[len(stack)-1]
			parent.children = append(parent.children, element)
			stack = append(stack, element)
		case xml.EndElement:
			if len(stack) == 1 {
				if start != len(text) {
					return nil
				}
				if _, errEOF := decoder.Token(); errEOF != io.EOF {
					return nil
				}
				return root.children
			}
			element := stack[len(stack)-1]
			element.closeStart, element.end = start, end
			stack = stack[:len(stack)-1]
		case xml.Directive:
			return nil
		case xml.ProcInst:
			if strings.EqualFold(tok.Target, "xml") {
				return nil
			}
		}
	}
}

// NOTE: Quoted examples are data. Inspect only the gaps outside opaque XML subtrees.
func antigravityLiteralExample(text string, elements []*antigravityPromptElement) bool {
	pos := 0
	for _, element := range elements {
		gap := text[pos:element.start]
		line := strings.TrimSpace(gap[strings.LastIndexByte(gap, '\n')+1:])
		if strings.Count(gap, "`")%2 != 0 || strings.Contains(gap, "``") || strings.Contains(gap, "~~~") ||
			strings.HasPrefix(line, ">") || strings.Count(line, `"`)%2 != 0 || strings.HasSuffix(line, "'") ||
			strings.HasSuffix(line, "“") || strings.HasSuffix(line, "‘") {
			return true
		}
		pos = element.end
	}
	return false
}

// NOTE: Stop at the first top-level request. Its body may span parts or contain literal, malformed markup.
func antigravityRequestBodyOffset(text string) int {
	if strings.HasPrefix(text, antigravityUserRequestTag) {
		return len(antigravityUserRequestTag)
	}
	if !strings.Contains(text, "<USER_REQUEST") {
		return -1
	}
	decoder := xml.NewDecoder(strings.NewReader(text))
	for {
		start := int(decoder.InputOffset())
		token, err := decoder.Token()
		if err != nil {
			return -1
		}
		element, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		if element.Name.Local == "USER_REQUEST" && strings.HasPrefix(text[start:], "<USER_REQUEST") {
			return int(decoder.InputOffset())
		}
		if errSkip := decoder.Skip(); errSkip != nil {
			return -1
		}
	}
}

func (element *antigravityPromptElement) attribute(name string) string {
	for _, attr := range element.attrs {
		if attr.Name == (xml.Name{Local: name}) {
			return attr.Value
		}
	}
	return ""
}

func (rules antigravityPromptRules) matchRoot(text string, elements []*antigravityPromptElement, i int) (antigravityPromptRule, bool) {
	element := elements[i]
	switch element.name {
	case "system-reminder", "EPHEMERAL_MESSAGE", "USER_REQUEST":
		return antigravityPromptRule{opaque: true}, true
	}
	rule, ok := rules[element.name]
	if !ok {
		key, external := strings.CutPrefix(element.name, "external_")
		if external && key != "" && !strings.Contains(key, ":") {
			return antigravityPromptRule{wrap: "untrusted_tool_result", opaque: true}, true
		}
		return rule, false
	}
	switch element.name {
	case "input", "channel":
		ok = element.attribute("source") != ""
	case "event":
		if element.attribute("kind") != "repl-eval" {
			rule.children = nil
		}
	case "skill":
		// NOTE: Pi embeds a Markdown body, whereas Codex has structured fields before its instructions.
		if element.attribute("name") != "" && element.attribute("location") != "" {
			rule.opaque = true
		}
	case "think":
		ok = strings.TrimSpace(text[element.openEnd:element.closeStart]) == ""
	case "path", "type", "content":
		// NOTE: Only the contiguous DeepSeek read-result triple identifies these generic names.
		start := i - map[string]int{"path": 0, "type": 1, "content": 2}[element.name]
		ok = start >= 0 && start+2 < len(elements) && elements[start].name == "path" &&
			elements[start+1].name == "type" && elements[start+2].name == "content"
	}
	return rule, ok
}

func (rule antigravityPromptRule) writeMapped(out *strings.Builder, text string, element *antigravityPromptElement) {
	if rule.wrap != "" {
		out.WriteString("<" + rule.wrap + ">")
	}
	start := element.start
	if rule.rename != "" {
		out.WriteString("<" + rule.rename)
		start += 1 + len(element.name)
	}
	out.WriteString(text[start:element.openEnd])
	if element.closeStart != element.end {
		rule.writeBody(out, text, element)
		start = element.closeStart
		if rule.rename != "" {
			out.WriteString("</" + rule.rename)
			start += 2 + len(element.name)
		}
		out.WriteString(text[start:element.end])
	}
	if rule.wrap != "" {
		out.WriteString("</" + rule.wrap + ">")
	}
}

func (rule antigravityPromptRule) writeBody(out *strings.Builder, text string, element *antigravityPromptElement) {
	pos := element.openEnd
	if !rule.opaque && len(rule.children) > 0 {
		for _, child := range element.children {
			childRule, ok := rule.children[child.name]
			if !ok {
				continue
			}
			out.WriteString(text[pos:child.start])
			childRule.writeMapped(out, text, child)
			pos = child.end
		}
	}
	out.WriteString(text[pos:element.closeStart])
}
