package common

import (
	"context"
	"strings"

	"github.com/MoeForge/moego/ojson"
)

type PromptOrigin uint8

const (
	UserText PromptOrigin = iota
	InstructionText
	DocumentText
)

type promptOriginsKey struct{}

// NOTE: User turns can merge and tool responses can move. Track the ordered text stream out of band.
type PromptOrigins struct {
	parts   []promptPartOrigin
	special int
}

type promptPartOrigin struct {
	text string
	kind PromptOrigin
}

func WithPromptOrigins(ctx context.Context, origins *PromptOrigins) context.Context {
	return context.WithValue(ctx, promptOriginsKey{}, origins)
}

func PromptOriginsFromContext(ctx context.Context) *PromptOrigins {
	if ctx == nil {
		return nil
	}
	origins, _ := ctx.Value(promptOriginsKey{}).(*PromptOrigins)
	return origins
}

func (origins *PromptOrigins) Record(text string, kind PromptOrigin) {
	if origins != nil && text != "" {
		origins.parts = append(origins.parts, promptPartOrigin{text, kind})
		if kind != UserText {
			origins.special++
		}
	}
}

func IsAntigravityUserTurnRole(role ojson.Result) bool {
	if !role.Exists() || role.Type == ojson.Null {
		return true
	}
	if role.Type != ojson.String {
		return false
	}
	trimmed := strings.TrimSpace(role.Str)
	return trimmed == "" || strings.EqualFold(trimmed, "user")
}

// NOTE: If a later transformation changed the text stream, no part inherits instruction authority.
func (origins *PromptOrigins) Match(contents ojson.Result) map[[2]int]PromptOrigin {
	if origins == nil || origins.special == 0 {
		return nil
	}
	matched := make(map[[2]int]PromptOrigin, origins.special)
	n := 0
	for i, turn := range contents.Array() {
		if !IsAntigravityUserTurnRole(turn.Get("role")) {
			continue
		}
		for j, part := range turn.Get("parts").Array() {
			text := part.Get("text").String()
			if text == "" || GeminiPartFunctionResponse(part).Exists() {
				continue
			}
			if n == len(origins.parts) || origins.parts[n].text != text {
				return nil
			}
			if kind := origins.parts[n].kind; kind != UserText {
				matched[[2]int{i, j}] = kind
			}
			n++
		}
	}
	if n != len(origins.parts) {
		return nil
	}
	return matched
}
