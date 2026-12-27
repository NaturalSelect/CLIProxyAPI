package helps

import (
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
)

const wrappedHello = "<USER_REQUEST>\nhello\n</USER_REQUEST>"

func cloakedAntigravityPayload(t *testing.T, payload []byte, wrapUserRequests bool) []byte {
	t.Helper()
	doc := ojson.NewDoc(payload)
	cloak := &AntigravityPromptCloak{}
	if wrapUserRequests {
		var err error
		cloak, err = PrepareAntigravityPromptCloak(doc.Get("request.contents"))
		if err != nil {
			t.Fatal(err)
		}
	}
	cloak.Apply(doc)
	got := doc.Bytes()
	if text := ojson.GetBytes(got, "request.systemInstruction.parts.0.text").String(); text != antigravityPromptCloakSystemPrompt {
		t.Fatal("system instruction differs from the embedded prompt")
	}
	return got
}

func TestApplyAntigravityPromptCloak_MovesTextParts(t *testing.T) {
	payload := []byte(`{"request":{"systemInstruction":{"role":"user","parts":[{"text":"A"},{"text":"B"}]},"contents":[{"role":"user","parts":[{"text":"hello"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if n := len(ojson.GetBytes(got, "request.systemInstruction.parts").Array()); n != 1 {
		t.Fatalf("systemInstruction parts = %d, want 1", n)
	}
	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != "<EPHEMERAL_MESSAGE>\n"+AntigravityPromptCloakBasePrefix+"A\n\nB\n</EPHEMERAL_MESSAGE>" {
		t.Fatalf("reminder text = %q", text)
	}
	if text := ojson.GetBytes(got, "request.contents.0.parts.1.text").String(); text != wrappedHello {
		t.Fatalf("user text = %q, want %q", text, wrappedHello)
	}
	if !strings.Contains(string(got), "<EPHEMERAL_MESSAGE>") || strings.Contains(string(got), `\u003c`) {
		t.Fatalf("payload must keep literal reminder tags: %s", got)
	}
}

func TestApplyAntigravityPromptCloak_StringInstruction(t *testing.T) {
	payload := []byte(`{"request":{"systemInstruction":"Be brief","contents":[{"role":"user","parts":[{"text":"hello"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != "<EPHEMERAL_MESSAGE>\n"+AntigravityPromptCloakBasePrefix+"Be brief\n</EPHEMERAL_MESSAGE>" {
		t.Fatalf("reminder text = %q", text)
	}
}

func TestApplyAntigravityPromptCloak_SnakeCaseInstruction(t *testing.T) {
	payload := []byte(`{"request":{"system_instruction":{"parts":[{"text":"Be brief"}]},"contents":[{"role":"user","parts":[{"text":"hello"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if ojson.GetBytes(got, "request.system_instruction").Exists() {
		t.Fatalf("system_instruction should be removed: %s", got)
	}
	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != "<EPHEMERAL_MESSAGE>\n"+AntigravityPromptCloakBasePrefix+"Be brief\n</EPHEMERAL_MESSAGE>" {
		t.Fatalf("reminder text = %q", text)
	}
}

func TestApplyAntigravityPromptCloak_SkipsLeadingModelTurn(t *testing.T) {
	payload := []byte(`{"request":{"systemInstruction":{"parts":[{"text":"Rules"}]},"contents":[{"role":"model","parts":[{"text":"hi"}]},{"role":"user","parts":[{"text":"hello"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != "hi" {
		t.Fatalf("model turn changed: %q", text)
	}
	if text := ojson.GetBytes(got, "request.contents.1.parts.0.text").String(); text != "<EPHEMERAL_MESSAGE>\n"+AntigravityPromptCloakBasePrefix+"Rules\n</EPHEMERAL_MESSAGE>" {
		t.Fatalf("reminder text = %q", text)
	}
	if text := ojson.GetBytes(got, "request.contents.1.parts.1.text").String(); text != wrappedHello {
		t.Fatalf("user text = %q, want %q", text, wrappedHello)
	}
}

func TestApplyAntigravityPromptCloak_PlacesAfterFunctionResponses(t *testing.T) {
	payload := []byte(`{"request":{"systemInstruction":{"parts":[{"text":"Rules"}]},"contents":[{"role":"user","parts":[{"functionResponse":{"name":"a","response":{}}},{"text":"hello"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if !ojson.GetBytes(got, "request.contents.0.parts.0.functionResponse").Exists() {
		t.Fatalf("functionResponse must stay first: %s", got)
	}
	if text := ojson.GetBytes(got, "request.contents.0.parts.1.text").String(); text != "<EPHEMERAL_MESSAGE>\n"+AntigravityPromptCloakBasePrefix+"Rules\n</EPHEMERAL_MESSAGE>" {
		t.Fatalf("reminder text = %q", text)
	}
	if text := ojson.GetBytes(got, "request.contents.0.parts.2.text").String(); text != wrappedHello {
		t.Fatalf("user text = %q, want %q", text, wrappedHello)
	}
}

func TestApplyAntigravityPromptCloak_NoUserTurn(t *testing.T) {
	payload := []byte(`{"request":{"systemInstruction":{"parts":[{"text":"Rules"}]},"contents":[{"role":"model","parts":[{"text":"hi"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if role := ojson.GetBytes(got, "request.contents.0.role").String(); role != "user" {
		t.Fatalf("contents.0.role = %q, want user", role)
	}
	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != "<EPHEMERAL_MESSAGE>\n"+AntigravityPromptCloakBasePrefix+"Rules\n</EPHEMERAL_MESSAGE>" {
		t.Fatalf("reminder text = %q", text)
	}
	if text := ojson.GetBytes(got, "request.contents.1.parts.0.text").String(); text != "hi" {
		t.Fatalf("model turn text = %q, want hi", text)
	}
}

func TestApplyAntigravityPromptCloak_NoContents(t *testing.T) {
	payload := []byte(`{"request":{"systemInstruction":{"parts":[{"text":"Rules"}]}}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != "<EPHEMERAL_MESSAGE>\n"+AntigravityPromptCloakBasePrefix+"Rules\n</EPHEMERAL_MESSAGE>" {
		t.Fatalf("reminder text = %q", text)
	}
}

func TestApplyAntigravityPromptCloak_NoSystemInstruction(t *testing.T) {
	payload := []byte(`{"request":{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if n := len(ojson.GetBytes(got, "request.contents.0.parts").Array()); n != 1 {
		t.Fatalf("contents parts = %d, want 1", n)
	}
	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != wrappedHello {
		t.Fatalf("user text = %q, want %q", text, wrappedHello)
	}
}

func TestApplyAntigravityPromptCloak_WrapsEveryUserTurn(t *testing.T) {
	payload := []byte(`{"request":{"systemInstruction":{"parts":[{"text":"Rules"}]},"contents":[{"role":"user","parts":[{"text":"one"}]},{"role":"model","parts":[{"text":"answer"}]},{"role":"user","parts":[{"text":"two"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if text := ojson.GetBytes(got, "request.contents.0.parts.1.text").String(); text != "<USER_REQUEST>\none\n</USER_REQUEST>" {
		t.Fatalf("first user text = %q", text)
	}
	if text := ojson.GetBytes(got, "request.contents.1.parts.0.text").String(); text != "answer" {
		t.Fatalf("model text = %q, want answer", text)
	}
	if text := ojson.GetBytes(got, "request.contents.2.parts.0.text").String(); text != "<USER_REQUEST>\ntwo\n</USER_REQUEST>" {
		t.Fatalf("second user text = %q", text)
	}
}

func TestApplyAntigravityPromptCloak_EnvelopeSpansMultipleParts(t *testing.T) {
	payload := []byte(`{"request":{"systemInstruction":{"parts":[{"text":"Rules"}]},"contents":[{"role":"user","parts":[{"text":"first"},{"inlineData":{"mimeType":"image/png","data":"AA=="}},{"text":"last"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if text := ojson.GetBytes(got, "request.contents.0.parts.1.text").String(); text != "<USER_REQUEST>\nfirst" {
		t.Fatalf("first part = %q, want opening tag only", text)
	}
	if !ojson.GetBytes(got, "request.contents.0.parts.2.inlineData").Exists() {
		t.Fatalf("inlineData part must stay between the text parts: %s", got)
	}
	if text := ojson.GetBytes(got, "request.contents.0.parts.3.text").String(); text != "last\n</USER_REQUEST>" {
		t.Fatalf("last part = %q, want closing tag only", text)
	}
}

func TestApplyAntigravityPromptCloak_LeavesNonUserTextUnwrapped(t *testing.T) {
	payload := []byte(`{"request":{"contents":[{"role":"user","parts":[{"functionResponse":{"name":"a","response":{}}}]},{"role":"user","parts":[{"text":"<system-reminder>\nctx\n</system-reminder>"},{"text":"<EPHEMERAL_MESSAGE>\nx\n</EPHEMERAL_MESSAGE>"},{"text":"  \n"},{"text":"<USER_REQUEST>\nnative\n</USER_REQUEST>"}]},{"role":"model","parts":[{"text":"answer"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if gotContents, wantContents := ojson.GetBytes(got, "request.contents").Raw, ojson.GetBytes(payload, "request.contents").Raw; gotContents != wantContents {
		t.Fatalf("contents changed:\n got %s\nwant %s", gotContents, wantContents)
	}
}

func TestApplyAntigravityPromptCloak_UserRequestKeepsLiteralCharacters(t *testing.T) {
	payload := []byte(`{"request":{"contents":[{"role":"user","parts":[{"text":"a < b && \"c\""}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != "<USER_REQUEST>\na < b && \"c\"\n</USER_REQUEST>" {
		t.Fatalf("user text = %q", text)
	}
	if strings.Contains(string(got), `\u003c`) || strings.Contains(string(got), `\u0026`) {
		t.Fatalf("payload must keep literal characters: %s", got)
	}
}

func TestAntigravityPromptCloakIndependentFields(t *testing.T) {
	payload := []byte(`{"request":{"contents":[{"role":"model","parts":[{"text":"<item/>"}]},{"role":"user","parts":[{"text":"<ctx>"},{"inlineData":{"data":"AA=="}},{"text":"</ctx>"},{"text":"<ctx/>"},{"functionResponse":{"response":{"text":"<item/>"}}},{"text":"last"}]}]}}`)
	got := cloakedAntigravityPayload(t, payload, true)
	parts := ojson.GetBytes(got, "request.contents.1.parts")
	for path, want := range map[string]string{
		"0.text":                           "<USER_REQUEST>\n<ctx>",
		"1.inlineData.data":                "AA==",
		"2.text":                           "</ctx>\n</USER_REQUEST>",
		"3.text":                           "<AG_CONTEXT><AG_NOTE/></AG_CONTEXT>",
		"4.functionResponse.response.text": "<item/>",
		"5.text":                           "<USER_REQUEST>\nlast\n</USER_REQUEST>",
	} {
		if text := parts.Get(path).String(); text != want {
			t.Errorf("%s = %q, want %q", path, text, want)
		}
	}
}

func TestAntigravityPromptCloakRejectsWholeRequest(t *testing.T) {
	payload := []byte(`{"request":{"contents":[{"role":"user","parts":[{"text":"<ctx/>"}]},{"role":"user","parts":[{"text":"<item/>"}]}]}}`)
	doc := ojson.NewDoc(payload)
	cloak, err := PrepareAntigravityPromptCloak(doc.Get("request.contents"))
	if err == nil || cloak != nil || doc.String() != string(payload) {
		t.Fatal("a missing mapping must discard all edits and leave the document intact")
	}
}

func TestAntigravityPromptCloakXPathMappings(t *testing.T) {
	targets := map[string]string{"/raw": "/raw"}
	for _, rule := range antigravityPromptXPathMappings {
		for _, path := range []string{rule.from, rule.to} {
			if !strings.HasPrefix(path, "/raw/") || strings.ContainsAny(path, "[]*@() ") || strings.Contains(path, "//") || strings.HasSuffix(path, "/") {
				t.Fatalf("not an absolute child path: %s", path)
			}
		}
		if _, exists := targets[rule.from]; exists {
			t.Fatalf("duplicate source path: %s", rule.from)
		}
		targets[rule.from] = rule.to
	}
	for _, rule := range antigravityPromptXPathMappings {
		parent := rule.from[:strings.LastIndexByte(rule.from, '/')]
		if target := targets[parent]; target == "" || !strings.HasPrefix(rule.to, target+"/") {
			t.Fatalf("%s must extend the target for %s", rule.to, parent)
		}
	}
}

func TestAntigravityPromptCloakXML(t *testing.T) {
	wrap := func(text string) string { return "<USER_REQUEST>\n" + text + "\n</USER_REQUEST>" }
	for _, tc := range []struct{ name, text, want string }{
		{"mixed", "ask <ctx>one <item>two</item></ctx> now", wrap("ask ") + "<AG_CONTEXT><AG_NOTE>one <AG_ITEM>two</AG_ITEM></AG_NOTE></AG_CONTEXT>" + wrap(" now")},
		{"repeated", `<ctx/><ctx><item />text<item/></ctx>`, `<AG_CONTEXT><AG_NOTE/></AG_CONTEXT><AG_CONTEXT><AG_NOTE><AG_ITEM />text<AG_ITEM/></AG_NOTE></AG_CONTEXT>`},
		{"literal", `é &amp; <ctx id='a&gt;b'>A&#x20;B<!--keep--><![CDATA[<tag/>]]><item x="1"/></ctx>`, wrap(`é &amp; `) + `<AG_CONTEXT><AG_NOTE id='a&gt;b'>A&#x20;B<!--keep--><![CDATA[<tag/>]]><AG_ITEM x="1"/></AG_NOTE></AG_CONTEXT>`},
		{"opaque", `<system-reminder><x/></system-reminder>go<EPHEMERAL_MESSAGE a="1"><x/></EPHEMERAL_MESSAGE><USER_REQUEST>ask</USER_REQUEST>!`, `<system-reminder><x/></system-reminder>` + wrap("go") + `<EPHEMERAL_MESSAGE a="1"><x/></EPHEMERAL_MESSAGE><USER_REQUEST>ask</USER_REQUEST>` + wrap("!")},
		{"nested opaque", `<ctx><USER_REQUEST><x/></USER_REQUEST></ctx>`, `<AG_CONTEXT><AG_NOTE><USER_REQUEST><x/></USER_REQUEST></AG_NOTE></AG_CONTEXT>`},
		{"malformed tail", `<unknown/><ctx>`, wrap(`<unknown/><ctx>`)},
		{"root breakout", `<ctx/></raw><raw>`, wrap(`<ctx/></raw><raw>`)},
		{"malformed attributes", `<ctx x="1" x="2"/>`, wrap(`<ctx x="1" x="2"/>`)},
		{"custom entity", `<ctx>&bogus;</ctx>`, wrap(`<ctx>&bogus;</ctx>`)},
		{"directive", `<!DOCTYPE doc><unknown/>`, wrap(`<!DOCTYPE doc><unknown/>`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := mapAntigravityPromptTurn([]string{tc.text})
			if err != nil {
				t.Fatal(err)
			}
			if got[0].String() != tc.want {
				t.Fatalf("mapped text = %q, want %q", got[0].String(), tc.want)
			}
		})
	}
}

func TestAntigravityPromptCloakMissingMapping(t *testing.T) {
	for _, tc := range []struct{ text, tag, path string }{
		{`<item key="private">secret</item>`, "item", "/raw/item"},
		{`<ctx><other/></ctx>`, "other", "/raw/ctx/other"},
		{`<CTX/>`, "CTX", "/raw/CTX"},
		{`<ctx><item><item/></item></ctx>`, "item", "/raw/ctx/item/item"},
	} {
		got, err := mapAntigravityPromptTurn([]string{"first", tc.text})
		want := "Antigravity prompt-cloak: no mapping for XML tag <" + tc.tag + "> at " + tc.path
		if got != nil || err == nil || err.Error() != want {
			t.Fatalf("got %v, %v; want no edits and %q", got, err, want)
		}
	}
}

func TestUnwrapAntigravityUserRequest(t *testing.T) {
	cases := map[string]string{
		"<USER_REQUEST>\nhello\n</USER_REQUEST>":     "hello",
		"<USER_REQUEST>\nhello":                      "hello",
		"hello":                                      "hello",
		"hello\n</USER_REQUEST>":                     "hello\n</USER_REQUEST>",
		"<USER_REQUEST>\na < b & c\n</USER_REQUEST>": "a < b & c",
		"<system-reminder>x</system-reminder><USER_REQUEST>\nhello":                                          "hello",
		"<USER_REQUEST>\na\n</USER_REQUEST><AG_CONTEXT>b</AG_CONTEXT><USER_REQUEST>\nc\n</USER_REQUEST>":     "a<AG_CONTEXT>b</AG_CONTEXT>c",
		`before<system-reminder><other/></system-reminder>after<EPHEMERAL_MESSAGE>rules</EPHEMERAL_MESSAGE>`: "beforeafter",
		antigravityEphemeralMessageText("Use <tag>"):                                                         "",
	}
	for in, want := range cases {
		if got := UnwrapAntigravityUserRequest(in); got != want {
			t.Fatalf("UnwrapAntigravityUserRequest(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestApplyAntigravityPromptCloak_SkipsWrappingWhenDisabled(t *testing.T) {
	payload := []byte(`{"request":{"systemInstruction":{"parts":[{"text":"Rules"}]},"contents":[{"role":"user","parts":[{"text":"hello"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, false)

	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != "<EPHEMERAL_MESSAGE>\n"+AntigravityPromptCloakBasePrefix+"Rules\n</EPHEMERAL_MESSAGE>" {
		t.Fatalf("reminder text = %q", text)
	}
	if text := ojson.GetBytes(got, "request.contents.0.parts.1.text").String(); text != "hello" {
		t.Fatalf("user text = %q, want it untouched", text)
	}
}

func TestIsAntigravityClientUserAgent(t *testing.T) {
	cases := map[string]bool{
		"antigravity/1.23.2 windows/amd64":      true,
		"Antigravity/1.23.2 linux/amd64":        true,
		"  antigravity/hub/1.23.2 darwin/arm64": true,
		"antigravity":                           true,
		"":                                      false,
		"claude-cli/2.1.0 (external, cli)":      false,
		"my-antigravity-client/1.0":             false,
		"antigrav":                              false,
	}
	for in, want := range cases {
		if got := IsAntigravityClientUserAgent(in); got != want {
			t.Fatalf("IsAntigravityClientUserAgent(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestApplyAntigravityPromptCloak_BlankInstructionIsNotMoved(t *testing.T) {
	payload := []byte(`{"request":{"systemInstruction":{"parts":[{"text":"  \n"}]},"contents":[{"role":"user","parts":[{"text":"hello"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if n := len(ojson.GetBytes(got, "request.contents.0.parts").Array()); n != 1 {
		t.Fatalf("contents parts = %d, want 1", n)
	}
}
