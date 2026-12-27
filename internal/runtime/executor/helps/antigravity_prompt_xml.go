package helps

import (
	"encoding/xml"
	"fmt"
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

// NOTE: Parse fields separately, but let ordinary text share an envelope across media parts.
func mapAntigravityPromptTurn(fields []string) ([]strings.Builder, error) {
	out := make([]strings.Builder, len(fields))
	var lastPlain *strings.Builder
	closeRequest := func() {
		if lastPlain != nil {
			lastPlain.WriteString(antigravityUserRequestClose)
			lastPlain = nil
		}
	}
	for i, text := range fields {
		writePlain := func(run string) {
			if strings.TrimSpace(run) != "" {
				if lastPlain == nil {
					out[i].WriteString(antigravityUserRequestOpen)
				}
				lastPlain = &out[i]
			}
			out[i].WriteString(run)
		}
		pos := 0
		elements := readAntigravityPromptElements(text)
		for j, element := range elements {
			writePlain(text[pos:element.start])
			closeRequest()
			if err := antigravityPromptXPathMappings.writeMapped(&out[i], text, "/raw", elements, j); err != nil {
				return nil, err
			}
			pos = element.end
		}
		writePlain(text[pos:])
	}
	closeRequest()
	return out, nil
}

func (element *antigravityPromptElement) attribute(name string) string {
	for _, attr := range element.attrs {
		if attr.Name == (xml.Name{Local: name}) {
			return attr.Value
		}
	}
	return ""
}

func (rules antigravityPromptRules) match(text, parent string, elements []*antigravityPromptElement, i int) (antigravityPromptRule, bool) {
	element := elements[i]
	switch element.name {
	case "system-reminder", "EPHEMERAL_MESSAGE", "USER_REQUEST":
		return antigravityPromptRule{opaque: true}, true
	}
	rule, ok := rules[element.name]
	if parent != "/raw" {
		return rule, ok
	}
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

func (rules antigravityPromptRules) writeMapped(out *strings.Builder, text, parent string, siblings []*antigravityPromptElement, index int) error {
	element := siblings[index]
	rule, ok := rules.match(text, parent, siblings, index)
	if !ok {
		return fmt.Errorf("Antigravity prompt-cloak: no mapping for XML tag <%s> at %s/%s", element.name, parent, element.name)
	}
	if rule.wrap != "" {
		out.WriteString("<" + rule.wrap + ">")
	}
	pos := element.start
	if rule.rename != "" {
		out.WriteString("<" + rule.rename)
		pos += 1 + len(element.name)
	}
	if !rule.opaque && len(element.children) > 0 {
		path := parent + "/" + element.name
		for i, child := range element.children {
			out.WriteString(text[pos:child.start])
			if err := rule.children.writeMapped(out, text, path, element.children, i); err != nil {
				return err
			}
			pos = child.end
		}
	}
	if rule.rename != "" && element.closeStart != element.end {
		out.WriteString(text[pos:element.closeStart])
		out.WriteString("</" + rule.rename)
		pos = element.closeStart + 2 + len(element.name)
	}
	out.WriteString(text[pos:element.end])
	if rule.wrap != "" {
		out.WriteString("</" + rule.wrap + ">")
	}
	return nil
}
