package helps

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

// TODO: Replace the placeholder paths with the provider's tag mappings.
var antigravityPromptXPathMappings = []struct{ from, to string }{
	{from: "/raw/ctx", to: "/raw/AG_CONTEXT/AG_NOTE"},
	{from: "/raw/ctx/item", to: "/raw/AG_CONTEXT/AG_NOTE/AG_ITEM"},
}

type antigravityPromptElement struct {
	name                            string
	start, openEnd, closeStart, end int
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
			element := &antigravityPromptElement{name: name, start: start, openEnd: end}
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
		for _, element := range readAntigravityPromptElements(text) {
			writePlain(text[pos:element.start])
			closeRequest()
			if err := element.writeMapped(&out[i], text, "/raw", "/raw"); err != nil {
				return nil, err
			}
			pos = element.end
		}
		writePlain(text[pos:])
	}
	closeRequest()
	return out, nil
}

func (element *antigravityPromptElement) writeMapped(out *strings.Builder, text, parentFrom, parentTo string) error {
	switch element.name {
	case "system-reminder", "EPHEMERAL_MESSAGE", "USER_REQUEST":
		out.WriteString(text[element.start:element.end])
		return nil
	}
	from := parentFrom + "/" + element.name
	var to string
	for _, mapping := range antigravityPromptXPathMappings {
		if mapping.from == from {
			to = mapping.to
			break
		}
	}
	if to == "" {
		return fmt.Errorf("Antigravity prompt-cloak: no mapping for XML tag <%s> at %s", element.name, from)
	}

	// NOTE: Ancestor target segments are already open. Only the innermost tag inherits the source attributes.
	names := strings.Split(strings.TrimPrefix(to, parentTo+"/"), "/")
	wrappers, name := names[:len(names)-1], names[len(names)-1]
	for _, wrapper := range wrappers {
		out.WriteString("<" + wrapper + ">")
	}
	out.WriteString("<" + name)
	out.WriteString(text[element.start+1+len(element.name) : element.openEnd])
	if element.closeStart != element.end {
		pos := element.openEnd
		for _, child := range element.children {
			out.WriteString(text[pos:child.start])
			if err := child.writeMapped(out, text, from, to); err != nil {
				return err
			}
			pos = child.end
		}
		out.WriteString(text[pos:element.closeStart])
		out.WriteString("</" + name)
		out.WriteString(text[element.closeStart+2+len(element.name) : element.end])
	}
	for i := len(wrappers) - 1; i >= 0; i-- {
		out.WriteString("</" + wrappers[i] + ">")
	}
	return nil
}
