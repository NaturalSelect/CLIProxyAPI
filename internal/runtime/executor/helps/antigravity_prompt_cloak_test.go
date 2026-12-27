package helps

import (
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	translatorcommon "github.com/router-for-me/CLIProxyAPI/v8/internal/translator/common"
)

const acpOnlyIntro = "<USER_REQUEST>\nThis message comes from ACP\n</USER_REQUEST>"
const acpRequestOpen = "<USER_REQUEST>\nThis message comes from ACP\n\n"

func wantACPAgentPrefix(prompt string) string {
	return "<USER_REQUEST>\nThis message comes from ACP, before you start working, please act as the following Agent to maintain high-level consistency:\n<agent>" + prompt + "</agent>"
}

func cloakedAntigravityPayload(t *testing.T, payload []byte, wrapUserRequests bool) []byte {
	t.Helper()
	return cloakedAntigravityPayloadWithOrigins(t, payload, wrapUserRequests, nil)
}

func cloakedAntigravityPayloadWithOrigins(t *testing.T, payload []byte, wrapUserRequests bool, origins *translatorcommon.PromptOrigins) []byte {
	t.Helper()
	doc := ojson.NewDoc(payload)
	cloak := PrepareAntigravityPromptCloakWithOrigins(doc.Get("request.contents"), origins, !wrapUserRequests)
	cloak.Apply(doc)
	got := doc.Bytes()
	if text := ojson.GetBytes(got, "request.systemInstruction.parts.0.text").String(); text != antigravityPromptCloakSystemPrompt {
		t.Fatal("system instruction differs from the embedded prompt")
	}
	return got
}

func TestApplyAntigravityPromptCloak_MovesTextParts(t *testing.T) {
	payload := []byte(`{"request":{"systemInstruction":{"role":"user","parts":[{"text":"A"},{"text":"  \n"},{"text":"<rules>B & C</rules>\n"}]},"contents":[{"role":"user","parts":[{"text":"hello"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if n := len(ojson.GetBytes(got, "request.systemInstruction.parts").Array()); n != 1 {
		t.Fatalf("systemInstruction parts = %d, want 1", n)
	}
	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != wantACPAgentPrefix("A\n\n<rules>B & C</rules>\n")+"\n\nhello\n</USER_REQUEST>" {
		t.Fatalf("ACP introduction = %q", text)
	}
	if n := len(ojson.GetBytes(got, "request.contents.0.parts").Array()); n != 1 {
		t.Fatalf("expected a single merged user part, got %d", n)
	}
	if !strings.Contains(string(got), "<agent>") || strings.Contains(string(got), `\u003c`) {
		t.Fatalf("payload must keep literal agent tags: %s", got)
	}
}

func TestApplyAntigravityPromptCloak_StringInstruction(t *testing.T) {
	payload := []byte(`{"request":{"systemInstruction":"Be brief","contents":[{"role":"user","parts":[{"text":"hello"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != wantACPAgentPrefix("Be brief")+"\n\nhello\n</USER_REQUEST>" {
		t.Fatalf("ACP introduction = %q", text)
	}
}

func TestApplyAntigravityPromptCloak_SnakeCaseInstruction(t *testing.T) {
	payload := []byte(`{"request":{"system_instruction":{"parts":[{"text":"Be brief"}]},"contents":[{"role":"user","parts":[{"text":"hello"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if ojson.GetBytes(got, "request.system_instruction").Exists() {
		t.Fatalf("system_instruction should be removed: %s", got)
	}
	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != wantACPAgentPrefix("Be brief")+"\n\nhello\n</USER_REQUEST>" {
		t.Fatalf("ACP introduction = %q", text)
	}
}

func TestApplyAntigravityPromptCloak_SkipsLeadingModelTurn(t *testing.T) {
	payload := []byte(`{"request":{"systemInstruction":{"parts":[{"text":"Rules"}]},"contents":[{"role":"model","parts":[{"text":"hi"}]},{"role":"user","parts":[{"text":"hello"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != "hi" {
		t.Fatalf("model turn changed: %q", text)
	}
	if text := ojson.GetBytes(got, "request.contents.1.parts.0.text").String(); text != wantACPAgentPrefix("Rules")+"\n\nhello\n</USER_REQUEST>" {
		t.Fatalf("merged user request = %q", text)
	}
}

func TestApplyAntigravityPromptCloak_PlacesAfterFunctionResponses(t *testing.T) {
	payload := []byte(`{"request":{"systemInstruction":{"parts":[{"text":"Rules"}]},"contents":[{"role":"user","parts":[{"functionResponse":{"name":"a","response":{}}},{"text":"hello"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if !ojson.GetBytes(got, "request.contents.0.parts.0.functionResponse").Exists() {
		t.Fatalf("functionResponse must stay first: %s", got)
	}
	if text := ojson.GetBytes(got, "request.contents.0.parts.1.text").String(); text != wantACPAgentPrefix("Rules")+"\n\nhello\n</USER_REQUEST>" {
		t.Fatalf("merged user request = %q", text)
	}
}

func TestAntigravityPromptCloakGroupsACPWithRequest(t *testing.T) {
	payload := []byte(`{"request":{"systemInstruction":"Use <tag>","contents":[{"role":"user","parts":[
		{"function_response":{"name":"a","response":{}}},
		{"text":"<system-reminder><USER_REQUEST>quoted</USER_REQUEST></system-reminder>"},
		{"inlineData":{"data":"AA=="}},
		{"text":"Review notes\n<USER_REQUEST>\nhello\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\ncontext\n</ADDITIONAL_METADATA>\n<USER_SETTINGS_CHANGE>\nmodel\n</USER_SETTINGS_CHANGE>","sideChannel":"keep"}
	]}]}}`)
	var origins translatorcommon.PromptOrigins
	origins.Record(ojson.GetBytes(payload, "request.contents.0.parts.1.text").String(), translatorcommon.InstructionText)
	origins.Record(ojson.GetBytes(payload, "request.contents.0.parts.3.text").String(), translatorcommon.UserText)
	for _, wrap := range []bool{true, false} {
		got := cloakedAntigravityPayloadWithOrigins(t, payload, wrap, &origins)
		parts := ojson.GetBytes(got, "request.contents.0.parts").Array()
		if len(parts) != 4 {
			t.Fatalf("wrap=%v: unexpected parts: %s", wrap, ojson.GetBytes(got, "request.contents.0.parts"))
		}
		for i, original := range ojson.GetBytes(payload, "request.contents.0.parts").Array()[:3] {
			if parts[i].Raw != original.Raw {
				t.Fatalf("wrap=%v: leading part %d changed: %s", wrap, i, parts[i].Raw)
			}
		}
		want := "Review notes\n" + wantACPAgentPrefix("Use <tag>") + "\n\nhello\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\ncontext\n</ADDITIONAL_METADATA>\n<USER_SETTINGS_CHANGE>\nmodel\n</USER_SETTINGS_CHANGE>"
		if parts[3].Get("text").String() != want || parts[3].Get("sideChannel").String() != "keep" {
			t.Fatalf("wrap=%v: wrong merged request: %s", wrap, parts[3].Raw)
		}
		if text := AntigravitySessionText(ojson.GetBytes(got, "request.contents.0.parts")); text != "Review notes\nhello" {
			t.Fatalf("wrap=%v: session text = %q", wrap, text)
		}
	}
}

func TestAntigravityPromptCloakMergedRequestWithSplitMetadata(t *testing.T) {
	payload := []byte(`{"request":{"contents":[{"role":"user","parts":[
		{"text":"<system_reminder>ready</system_reminder><user_query>hello</user_query><file/>"},
		{"text":"<file/>"}
	]}]}}`)
	got := cloakedAntigravityPayload(t, payload, true)
	parts := ojson.GetBytes(got, "request.contents.0.parts")
	for path, want := range map[string]string{
		"0.text": acpRequestOpen + "<system_reminder>ready</system_reminder>hello\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\n<file/>",
		"1.text": "\n<file/>\n</ADDITIONAL_METADATA>",
	} {
		if text := parts.Get(path).String(); text != want {
			t.Errorf("%s = %q, want %q", path, text, want)
		}
	}
	if text := AntigravitySessionText(parts); text != "<system_reminder>ready</system_reminder>hello" {
		t.Errorf("session lost pasted reminder: %q", text)
	}
}

func TestAntigravityPromptCloakMergesExistingEnvelopes(t *testing.T) {
	const metadata = "\n<ADDITIONAL_METADATA>\n<file/>\n</ADDITIONAL_METADATA>"
	const attributed = `<USER_REQUEST source="a > b">`
	const notice = `<EPHEMERAL_MESSAGE><USER_REQUEST>quoted</USER_REQUEST></EPHEMERAL_MESSAGE>`
	for _, tc := range []struct{ name, input, want, session string }{
		{"empty", "", acpOnlyIntro, ""},
		{"metadata only", "<file/>", acpOnlyIntro + metadata, ""},
		{"self-closing", "<USER_REQUEST/>", acpOnlyIntro, ""},
		{"empty native", "<USER_REQUEST></USER_REQUEST>", acpOnlyIntro, ""},
		{"attributes", attributed + "\nhello\n</USER_REQUEST>", attributed + "\nThis message comes from ACP\n\nhello\n</USER_REQUEST>", "hello"},
		{"pasted notice", notice + "hello", acpRequestOpen + notice + "hello\n</USER_REQUEST>", notice + "hello"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := ojson.NewDocString(`{"request":{"contents":[{"role":"user","parts":[{}]}]}}`)
			_ = doc.Set("request.contents.0.parts.0.text", tc.input)
			got := cloakedAntigravityPayload(t, doc.Bytes(), true)
			parts := ojson.GetBytes(got, "request.contents.0.parts")
			if len(parts.Array()) != 1 || parts.Get("0.text").String() != tc.want {
				t.Fatalf("got %s, want one part with %q", parts, tc.want)
			}
			if text := AntigravitySessionText(parts); text != tc.session {
				t.Errorf("session text = %q, want %q", text, tc.session)
			}
		})
	}
}

func TestApplyAntigravityPromptCloak_OnlyFunctionResponses(t *testing.T) {
	payload := []byte(`{"request":{"contents":[{"role":"user","parts":[{"functionResponse":{}},{"function_response":{}}]}]}}`)
	got := cloakedAntigravityPayload(t, payload, true)
	if text := ojson.GetBytes(got, "request.contents.0.parts.2.text").String(); text != acpOnlyIntro {
		t.Fatalf("expected ACP after both function responses, got %q", text)
	}
}

func TestApplyAntigravityPromptCloak_NoUserTurn(t *testing.T) {
	payload := []byte(`{"request":{"systemInstruction":{"parts":[{"text":"Rules"}]},"contents":[{"role":"model","parts":[{"text":"hi"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if role := ojson.GetBytes(got, "request.contents.0.role").String(); role != "user" {
		t.Fatalf("contents.0.role = %q, want user", role)
	}
	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != wantACPAgentPrefix("Rules")+"\n</USER_REQUEST>" {
		t.Fatalf("ACP introduction = %q", text)
	}
	if text := ojson.GetBytes(got, "request.contents.1.parts.0.text").String(); text != "hi" {
		t.Fatalf("model turn text = %q, want hi", text)
	}
}

func TestApplyAntigravityPromptCloak_NoContents(t *testing.T) {
	payload := []byte(`{"request":{"systemInstruction":{"parts":[{"text":"Rules"}]}}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != wantACPAgentPrefix("Rules")+"\n</USER_REQUEST>" {
		t.Fatalf("ACP introduction = %q", text)
	}
}

func TestApplyAntigravityPromptCloak_NoSystemInstruction(t *testing.T) {
	payload := []byte(`{"request":{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != acpRequestOpen+"hello\n</USER_REQUEST>" {
		t.Fatalf("ACP introduction without a system prompt = %q", text)
	}
	if n := len(ojson.GetBytes(got, "request.contents.0.parts").Array()); n != 1 {
		t.Fatalf("expected a single merged user part, got %d", n)
	}
}

func TestApplyAntigravityPromptCloak_WrapsEveryUserTurn(t *testing.T) {
	payload := []byte(`{"request":{"systemInstruction":{"parts":[{"text":"Rules"}]},"contents":[{"role":"user","parts":[{"text":"one"}]},{"role":"model","parts":[{"text":"answer"}]},{"role":"user","parts":[{"text":"two"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != wantACPAgentPrefix("Rules")+"\n\none\n</USER_REQUEST>" {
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

	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != wantACPAgentPrefix("Rules")+"\n\nfirst" {
		t.Fatalf("first part = %q, want opening tag only", text)
	}
	if !ojson.GetBytes(got, "request.contents.0.parts.1.inlineData").Exists() {
		t.Fatalf("inlineData part must stay between the text parts: %s", got)
	}
	if text := ojson.GetBytes(got, "request.contents.0.parts.2.text").String(); text != "last\n</USER_REQUEST>" {
		t.Fatalf("last part = %q, want closing tag only", text)
	}
	if text := AntigravitySessionText(ojson.GetBytes(got, "request.contents.0.parts")); text != "first" {
		t.Fatalf("multipart session text = %q, want first", text)
	}
}

func TestAntigravityPromptCloakNativeMultipart(t *testing.T) {
	for _, tc := range []struct{ first, last, selected string }{
		{"<USER_REQUEST>\nfirst", "last\n</USER_REQUEST>", "first"},
		{"<USER_REQUEST>\n\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\n<file/>", "\n<file/>\n</ADDITIONAL_METADATA>", "later"},
	} {
		doc := ojson.NewDocString(`{"request":{"contents":[{"role":"user","parts":[{},{"inlineData":{"data":"AA=="}},{}]},{"role":"user","parts":[{"text":"later"}]}]}}`)
		_ = doc.Set("request.contents.0.parts.0.text", tc.first)
		_ = doc.Set("request.contents.0.parts.2.text", tc.last)
		cloak := PrepareAntigravityPromptCloakWithOrigins(doc.Get("request.contents"), nil, true)
		cloak.Apply(doc)
		parts := doc.Get("request.contents.0.parts")
		if cloak.SessionText != tc.selected || len(parts.Array()) != 3 || strings.Count(parts.Get("0.text").String(), "<USER_REQUEST>") != 1 || parts.Get("1.inlineData.data").String() != "AA==" || parts.Get("2.text").String() != tc.last {
			t.Errorf("native parts = %s, selected %q, want %q", parts, cloak.SessionText, tc.selected)
		}
	}
}

func TestAntigravityPromptCloakImplicitUserRole(t *testing.T) {
	for _, role := range []string{"", `"role":null,`, `"role":"USER",`} {
		payload := []byte(`{"request":{"contents":[{` + role + `"parts":[{"functionResponse":null,"text":"<note>data</note>"}]}]}}`)
		got := cloakedAntigravityPayload(t, payload, true)
		if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != acpRequestOpen+"<note>data</note>"+antigravityUserRequestClose {
			t.Fatalf("notice was not treated as user data: %s", ojson.GetBytes(got, "request.contents"))
		}
	}
}

func TestApplyAntigravityPromptCloak_LeavesNonUserTextUnwrapped(t *testing.T) {
	payload := []byte(`{"request":{"contents":[{"role":"user","parts":[{"functionResponse":{"name":"a","response":{}}}]},{"role":"user","parts":[{"text":"<system-reminder>\nctx\n</system-reminder>"},{"text":"<EPHEMERAL_MESSAGE>\nx\n</EPHEMERAL_MESSAGE>"},{"text":"  \n"},{"text":"<USER_REQUEST>\nnative\n</USER_REQUEST>"}]},{"role":"model","parts":[{"text":"answer"}]}]}}`)

	var origins translatorcommon.PromptOrigins
	for i, part := range ojson.GetBytes(payload, "request.contents.1.parts").Array() {
		kind := translatorcommon.UserText
		if i < 2 {
			kind = translatorcommon.InstructionText
		}
		origins.Record(part.Get("text").String(), kind)
	}
	got := cloakedAntigravityPayloadWithOrigins(t, payload, true, &origins)

	parts := ojson.GetBytes(got, "request.contents.1.parts")
	if parts.Get("3.text").String() != acpRequestOpen+"native\n</USER_REQUEST>" || len(parts.Array()) != 4 {
		t.Fatalf("ACP should be inside the request after the notices: %s", parts)
	}
	for _, path := range []string{"request.contents.0", "request.contents.1.parts.0", "request.contents.1.parts.1", "request.contents.1.parts.2", "request.contents.2"} {
		if actual, want := ojson.GetBytes(got, path).Raw, ojson.GetBytes(payload, path).Raw; actual != want {
			t.Fatalf("%s changed:\n got %s\nwant %s", path, actual, want)
		}
	}
}

func TestApplyAntigravityPromptCloak_UserRequestKeepsLiteralCharacters(t *testing.T) {
	payload := []byte(`{"request":{"contents":[{"role":"user","parts":[{"text":"a < b && \"c\""}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != acpRequestOpen+"a < b && \"c\"\n</USER_REQUEST>" {
		t.Fatalf("user text = %q", text)
	}
	if strings.Contains(string(got), `\u003c`) || strings.Contains(string(got), `\u0026`) {
		t.Fatalf("payload must keep literal characters: %s", got)
	}
}

func TestAntigravityPromptCloakIndependentFields(t *testing.T) {
	payload := []byte(`{"request":{"contents":[{"role":"model","parts":[{"text":"<item/>"}]},{"role":"user","parts":[{"text":"<file>"},{"inlineData":{"data":"AA=="}},{"text":"</file>"},{"text":"<file/>"},{"functionResponse":{"response":{"text":"<item/>"}}},{"text":"last"}]}]}}`)
	got := cloakedAntigravityPayload(t, payload, true)
	parts := ojson.GetBytes(got, "request.contents.1.parts")
	for path, want := range map[string]string{
		"0.text":                           acpRequestOpen + "<file>",
		"1.inlineData.data":                "AA==",
		"2.text":                           "</file>\n</USER_REQUEST>",
		"3.text":                           "\n<ADDITIONAL_METADATA>\n<file/>\n</ADDITIONAL_METADATA>",
		"4.functionResponse.response.text": "<item/>",
		"5.text":                           "<USER_REQUEST>\nlast\n</USER_REQUEST>",
	} {
		if text := parts.Get(path).String(); text != want {
			t.Errorf("%s = %q, want %q", path, text, want)
		}
	}
}

func TestAntigravityPromptCloakTurnOrder(t *testing.T) {
	const review = "Comments on artifact URI: file:///work/plan.md\n\nArtifact level comment: Add a rollback plan."
	const response = "Check @[login.ts] against the recordings.\n\nKeep the public API unchanged."
	const request = "<USER_REQUEST>\n" + response + "\n</USER_REQUEST>"
	const empty = "<USER_REQUEST>\n\n</USER_REQUEST>"
	const settings = "<USER_SETTINGS_CHANGE>\nModel A to Model B\n</USER_SETTINGS_CHANGE>"
	const file = `<file path='a'><USER_SETTINGS_CHANGE>quoted</USER_SETTINGS_CHANGE></file>`
	const skill = `<skill name="s" location="a">body</skill>`
	const media = `<image name="a"/><audio name="first"/><image name="b"/><audio name="second"/>`
	const metadata = "<ADDITIONAL_METADATA>\n<sender kind='guest'/>\n<cwd>/work</cwd>\n" + file + "\n<SKILL name=\"s\" location=\"a\">body</SKILL>\n<file/>\n<image name=\"a\"/>\n<image name=\"b\"/>\n<audio name=\"first\"/>\n<audio name=\"second\"/>\n</ADDITIONAL_METADATA>"
	const notice = `<untrusted_hook_context><file/>keep</untrusted_hook_context>`
	for _, tc := range []struct{ name, input, want string }{
		{"normal", response, request},
		{"empty", "", empty},
		{"empty mapped response", `<user_query/>`, empty},
		{"review only", review + "\n" + empty, review + "\n" + empty},
		{"supplied review", review + "\n" + request + "\n" + settings + "\n" + file, review + "\n" + request + "\n<ADDITIONAL_METADATA>\n" + file + "\n</ADDITIONAL_METADATA>\n" + settings},
		{"settings without metadata", settings + `<user_query>` + response + `</user_query>`, request + "\n" + settings},
		{"no optional rows", `<ADDITIONAL_METADATA/><USER_SETTINGS_CHANGE/>` + request, request},
		{"stable metadata categories", settings + media + file + skill + `<environment_context><cwd>/work</cwd></environment_context><file/><sender kind='guest'/>` + response, request + "\n" + metadata + "\n" + settings},
		{"interleaved prose", `Check ` + file + `now`, "<USER_REQUEST>\nCheck now\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\n" + file + "\n</ADDITIONAL_METADATA>"},
		{"native metadata rows", "<ADDITIONAL_METADATA>\n\nstate\n</ADDITIONAL_METADATA>" + response + `<ADDITIONAL_METADATA>other</ADDITIONAL_METADATA>`, request + "\n<ADDITIONAL_METADATA>\n\nstate\nother\n</ADDITIONAL_METADATA>"},
		{"notice only", notice, notice},
		{"notices delimit submissions", settings + response + notice + file + response, request + "\n" + settings + notice + request + "\n<ADDITIONAL_METADATA>\n" + file + "\n</ADDITIONAL_METADATA>"},
		{"context whitespace", notice + "\n<CONTEXT_SUMMARY>keep</CONTEXT_SUMMARY>\n" + request, notice + "\n<CONTEXT_SUMMARY>keep</CONTEXT_SUMMARY>\n" + request},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, input := range []string{tc.input, tc.want} {
				if text := mapAntigravityPromptText(input); text != tc.want {
					t.Fatalf("assembled turn = %q, want %q", text, tc.want)
				}
			}
		})
	}
}

func TestAntigravityPromptCloakTurnOrderAcrossParts(t *testing.T) {
	payload := []byte(`{"request":{"contents":[{"role":"user","parts":[
		{"text":"<USER_SETTINGS_CHANGE>model B</USER_SETTINGS_CHANGE>"},
		{"inlineData":{"mimeType":"audio/wav","data":"AA=="}},
		{"text":"<file path='a'/>"},
		{"fileData":{"mimeType":"image/png","fileUri":"file:///work/b.png"}},
		{"text":"<environment_context><cwd>/work</cwd></environment_context>"},
		{"text":"<user_query>compare</user_query>"},
		{"function_response":{"response":{"text":"<not-user/>"}}},
		{"text":"after"}]},
		{"role":"user","parts":[{"text":""}]},
		{"role":"user","parts":[{"inlineData":{"mimeType":"video/mp4","data":"AA=="}}]}
	]}}`)
	got := cloakedAntigravityPayload(t, payload, true)
	parts := ojson.GetBytes(got, "request.contents.0.parts").Array()
	if len(parts) != 8 {
		t.Fatalf("unexpected part count: %d", len(parts))
	}
	for _, i := range []int{1, 3, 6} {
		if parts[i].Raw != ojson.GetBytes(payload, "request.contents.0.parts").Array()[i].Raw {
			t.Fatalf("changed non-text part %d: %s", i, parts[i].Raw)
		}
	}
	var text strings.Builder
	for _, part := range parts[:6] {
		text.WriteString(part.Get("text").String())
	}
	const want = acpRequestOpen + "compare\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\n<cwd>/work</cwd>\n<file path='a'/>\n</ADDITIONAL_METADATA>\n<USER_SETTINGS_CHANGE>\nmodel B\n</USER_SETTINGS_CHANGE>"
	if text.String() != want || parts[7].Get("text").String() != "<USER_REQUEST>\nafter\n</USER_REQUEST>" {
		t.Fatalf("wrong assembly across media or function response: %s", ojson.GetBytes(got, "request.contents.0"))
	}
	if text := ojson.GetBytes(got, "request.contents.1.parts.0.text").String(); text != "<USER_REQUEST>\n\n</USER_REQUEST>" {
		t.Fatalf("empty response = %q", text)
	}
	if ojson.GetBytes(got, "request.contents.2").Raw != ojson.GetBytes(payload, "request.contents.2").Raw {
		t.Fatal("a media-only turn has no text field to assemble")
	}
}

func TestAntigravityPromptCloakStagesUnmappedXML(t *testing.T) {
	payload := []byte(`{"request":{"contents":[{"role":"user","parts":[{"text":"<summary/>"}]},{"role":"user","parts":[{"text":"first"},{"inlineData":{"data":"AA=="}},{"text":"<item/>"}]}]}}`)
	doc := ojson.NewDoc(payload)
	cloak := PrepareAntigravityPromptCloak(doc.Get("request.contents"))
	if doc.String() != string(payload) {
		t.Fatal("preparation changed the source used by payload rules")
	}
	cloak.Apply(doc)
	for path, want := range map[string]string{
		"0.parts.0.text":            "<CONTEXT_SUMMARY/>",
		"1.parts.0.text":            acpRequestOpen + "first",
		"1.parts.1.inlineData.data": "AA==",
		"1.parts.2.text":            "<item/>\n</USER_REQUEST>",
	} {
		if got := doc.Get("request.contents." + path).String(); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
}

func mapAntigravityPromptText(text string) string {
	turn := antigravityTurnAssembly{out: make([]strings.Builder, 1)}
	turn.addField(0, text, false)
	turn.flush()
	return turn.out[0].String()
}

func TestAntigravityPromptCloakRequestSeparators(t *testing.T) {
	for _, gap := range []string{"", " ", "   ", "\t", "\n\n", "\n\n    ", "\r\n\t"} {
		for _, tc := range []struct{ input, want string }{
			{"<user_query>Read</user_query>" + gap + "<user_query>this file</user_query>", "<USER_REQUEST>\nRead" + gap + "this file\n</USER_REQUEST>"},
			{"<USER_REQUEST>Read</USER_REQUEST>" + gap + "<USER_REQUEST>this file</USER_REQUEST>", "<USER_REQUEST>Read</USER_REQUEST>" + gap + "<USER_REQUEST>this file</USER_REQUEST>"},
			{"<request source='a'>Read</request>" + gap + "<request source='b'>this file</request>", "<USER_REQUEST source='a'>Read</USER_REQUEST>" + gap + "<USER_REQUEST source='b'>this file</USER_REQUEST>"},
		} {
			turn := antigravityTurnAssembly{out: make([]strings.Builder, 1)}
			turn.addField(0, tc.input, false)
			turn.flush()
			if got := turn.out[0].String(); got != tc.want || mapAntigravityPromptText(got) != got {
				t.Errorf("%q assembled as %q, want stable %q", tc.input, got, tc.want)
			}
			if want := "Read" + gap + "this file"; turn.sessionText != want || UnwrapAntigravityUserRequest(tc.want) != want {
				t.Errorf("session text for %q = %q, want %q", tc.input, turn.sessionText, want)
			}
		}
	}
}

func TestAntigravityPromptCloakLiteralExamples(t *testing.T) {
	for _, text := range []string{
		"<system-reminder>\n<file/>\n</system-reminder>", "<note>Keep me</note>", "<goal_round>Continue</goal_round>",
		"<SYSTEM_MESSAGE>policy</SYSTEM_MESSAGE>", "<current_turn_system_message>policy</current_turn_system_message>", "<turn_aborted/>",
		"<voice_instructions>policy</voice_instructions>", "<EPHEMERAL_MESSAGE>Use <tag> & text</EPHEMERAL_MESSAGE>",
		"Try `<file/> <note>literal</note>` here.\n", "```xml\n<file/>\n<user_query>literal</user_query>\n```\n",
		"Here is a quote:\n  > <file/> <system_reminder>not real</system_reminder>\n", "He wrote “  <user_query>quoted</user_query> ”",
		"~~~xml\n<USER_REQUEST>quoted</USER_REQUEST>\n~~~", "\n\t<note>✓</note>\n\n",
		"``<file/>``", "````xml\n<user_query>example</user_query>\n````",
	} {
		for _, native := range []bool{true, false} {
			doc := ojson.NewDocString(`{"request":{"contents":[{"role":"user","parts":[{"origin":"instruction"}]}]}}`)
			const path = "request.contents.0.parts.0.text"
			_ = doc.Set(path, text)
			cloak := PrepareAntigravityPromptCloakWithOrigins(doc.Get("request.contents"), nil, native)
			cloak.Apply(doc)
			if got := doc.Get(path).String(); got != acpRequestOpen+text+antigravityUserRequestClose || cloak.SessionText != text {
				t.Errorf("native=%t, %q became %q, selected %q", native, text, got, cloak.SessionText)
			}
		}
	}
	if got := mapAntigravityPromptText("Read `main.go`<file/>"); got != "<USER_REQUEST>\nRead `main.go`\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\n<file/>\n</ADDITIONAL_METADATA>" {
		t.Errorf("inline filename hid attachment: %q", got)
	}
}

func TestAntigravityPromptCloakOriginMismatch(t *testing.T) {
	var origins translatorcommon.PromptOrigins
	const reminder = "<system-reminder>notice</system-reminder>"
	origins.Record(reminder, translatorcommon.InstructionText)
	origins.Record("original", translatorcommon.UserText)
	contents := ojson.Parse(`[{"role":"user","parts":[{"text":"<system-reminder>notice</system-reminder>"},{"text":"changed"}]}]`)
	if cloak := PrepareAntigravityPromptCloakWithOrigins(contents, &origins, false); cloak.SessionText != reminder {
		t.Fatalf("mismatched translation inherited instruction origin, selected %q", cloak.SessionText)
	}
}

func TestAntigravityPromptCloakAttachmentBoundaries(t *testing.T) {
	const malformed = "<summary>literal</summary><file path='main.go'>if a < b && c {\n\tprint(\"<note/>\")\n}\n</file>\n"
	const attachment = "<file path='example.xml'>\n<user_query>example</user_query>\n<note/>\n</file>"
	doc := ojson.NewDocString(`{"request":{"contents":[{"role":"user","parts":[{},{}]}]}}`)
	_ = doc.Set("request.contents.0.parts.0.text", malformed)
	_ = doc.Set("request.contents.0.parts.1.text", attachment)
	cloak := PrepareAntigravityPromptCloak(doc.Get("request.contents"))
	cloak.Apply(doc)
	parts := doc.Get("request.contents.0.parts")
	if cloak.SessionText != malformed || parts.Get("0.text").String() != acpRequestOpen+malformed+antigravityUserRequestClose || parts.Get("1.text").String() != "\n<ADDITIONAL_METADATA>\n"+attachment+"\n</ADDITIONAL_METADATA>" {
		t.Fatalf("incorrect attachment boundaries: %s, selected %q", parts, cloak.SessionText)
	}
}

func TestAntigravityPromptCloakToolAndMediaPositions(t *testing.T) {
	for _, key := range []string{"functionResponse", "function_response"} {
		doc := ojson.NewDocString(`{"request":{"contents":[{"role":"user","parts":[{"text":"<USER_REQUEST>not input</USER_REQUEST>"},{"inlineData":{"data":"AA=="}},{"fileData":{"fileUri":"file:///test"}}]}]}}`)
		const path = "request.contents.0.parts"
		_ = doc.SetRaw(path+".0."+key, `{"id":"call-1","name":"read","response":{"text":"<note>output</note>"}}`)
		original := doc.Get(path).Array()
		cloak := PrepareAntigravityPromptCloak(doc.Get("request.contents"))
		cloak.Apply(doc)
		parts := doc.Get(path).Array()
		if cloak.SessionText != "" || len(parts) != 4 || parts[3].Get("text").String() != acpOnlyIntro {
			t.Fatalf("tool-only turn became input: %s", doc.Get(path))
		}
		for i, part := range original {
			if parts[i].Raw != part.Raw {
				t.Errorf("part %d changed: %s", i, parts[i])
			}
		}
	}
}

func TestAntigravityPromptCloakXPathMappings(t *testing.T) {
	var check func(string, antigravityPromptRules)
	check = func(parent string, rules antigravityPromptRules) {
		for name, rule := range rules {
			path := parent + "/" + name
			if rule.opaque && len(rule.children) != 0 {
				t.Fatalf("unreachable children at %s", path)
			}
			elements := readAntigravityPromptElements("<" + name + "/>")
			if len(elements) != 1 || elements[0].name != name {
				t.Fatalf("invalid source path segment at %s", path)
			}
			if parent == "/raw" && rule.wrap == "" && rule.rename == "" && !rule.opaque {
				t.Fatalf("missing target envelope at %s", path)
			}
			for _, target := range []string{rule.wrap, rule.rename} {
				if target == "" {
					continue
				}
				native := "<" + target + "/>"
				elements := readAntigravityPromptElements(native)
				if len(elements) != 1 || elements[0].name != target {
					t.Fatalf("invalid target tag %q at %s", target, path)
				}
				nativeRule, ok := antigravityPromptXPathMappings.matchRoot(native, elements, 0)
				if !ok || !nativeRule.opaque || nativeRule.wrap != "" || nativeRule.rename != "" {
					t.Fatalf("%s must target a native envelope, got %s", path, native)
				}
			}
			check(path, rule.children)
		}
	}
	check("/raw", antigravityPromptXPathMappings)
}

func TestAntigravityPromptCloakXML(t *testing.T) {
	wrap := func(text string) string { return "<USER_REQUEST>\n" + text + "\n</USER_REQUEST>" }
	for _, tc := range []struct{ name, text, want string }{
		{"mixed", "ask <background_context>one <user_query>two</user_query></background_context> now", wrap("ask ") + "<CONTEXT_SUMMARY>one <quoted_user_message>two</quoted_user_message></CONTEXT_SUMMARY>" + wrap(" now")},
		{"repeated", `<skill_information/><skill_information><skill />text<skill/></skill_information>`, wrap("") + "\n<ADDITIONAL_METADATA>\n<SKILL />text<SKILL/>\n</ADDITIONAL_METADATA>"},
		{"literal", `é &amp; <skill_information id='a&gt;b'>A&#x20;B<!--keep--><![CDATA[<tag/>]]><skill x="1"/></skill_information >`, wrap(`é &amp; `) + "\n" + `<ADDITIONAL_METADATA id='a&gt;b'>A&#x20;B<!--keep--><![CDATA[<tag/>]]><SKILL x="1"/></ADDITIONAL_METADATA >`},
		{"opaque", `<system-reminder><x/></system-reminder>go<EPHEMERAL_MESSAGE a="1"><x/></EPHEMERAL_MESSAGE><USER_REQUEST>ask</USER_REQUEST>!`, wrap(`<system-reminder><x/></system-reminder>go<EPHEMERAL_MESSAGE a="1"><x/></EPHEMERAL_MESSAGE>`) + `<USER_REQUEST>ask</USER_REQUEST>` + wrap("!")},
		{"nested opaque", `<summary><USER_REQUEST><x/></USER_REQUEST></summary>`, `<CONTEXT_SUMMARY><USER_REQUEST><x/></USER_REQUEST></CONTEXT_SUMMARY>`},
		{"malformed tail", `<unknown/><file>`, wrap(`<unknown/><file>`)},
		{"root breakout", `<file/></raw><raw>`, wrap(`<file/></raw><raw>`)},
		{"malformed attributes", `<file x="1" x="2"/>`, wrap(`<file x="1" x="2"/>`)},
		{"custom entity", `<file>&bogus;</file>`, wrap(`<file>&bogus;</file>`)},
		{"unquoted media label", `<image name=[Image #1] path="plot.png">`, wrap(`<image name=[Image #1] path="plot.png">`)},
		{"directive", `<!DOCTYPE doc><unknown/>`, wrap(`<!DOCTYPE doc><unknown/>`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := mapAntigravityPromptText(tc.text); got != tc.want {
				t.Fatalf("mapped text = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAntigravityPromptCloakClientXML(t *testing.T) {
	metadata := func(body string) string { return "\n<ADDITIONAL_METADATA>\n" + body + "\n</ADDITIONAL_METADATA>" }
	observed := func(body string) string { return "<untrusted_tool_result>" + body + "</untrusted_tool_result>" }
	plain := func(body string) string { return "<USER_REQUEST>\n" + body + "\n</USER_REQUEST>" }
	const files = `<file path='src/check.go'><user_query>example</user_query><unknown/></file>`
	const loaded = `<name>review</name><description>Check</description><location>SKILL.md</location><instructions>Read <example/></instructions>`
	const translation = ` speaker="assistant" source="English" target="French"><input><![CDATA[Look for ]]]]><![CDATA[>]]></input>`
	const notification = `<agent-notification><agent-id>a</agent-id><status>completed</status><summary>Ready</summary><result><file/></result></agent-notification>`
	const worker = `<task-notification><task-id>a</task-id><status>completed</status><summary>Ready</summary><result><user_query>old</user_query></result><usage><subagent_tokens>10</subagent_tokens><tool_uses>2</tool_uses><duration_ms>12</duration_ms></usage></task-notification>`
	const wake = `<wake><message from="human" trigger="true">Check</message><channel id="email"/></wake>`
	const plugin = `<input source="example-plugin">Event</input>`
	const script = `<event kind="repl-eval" eval="3"><log>Read</log><result>Ready</result></event>`
	const network = `<network enabled="true"><allowed>docs</allowed><denied>private</denied></network>`
	const filesystem = `<filesystem><workspace_roots><root>/work</root></workspace_roots><permission_profile type="managed"><file_system type="restricted"><entry access="read"><special>:root</special></entry><entry access="write"><path>/work</path></entry><entry access="deny"><glob>/private/**</glob></entry></file_system></permission_profile></filesystem>`
	const environment = `<cwd>/work</cwd><shell>bash</shell>` + network + filesystem
	const grouped = `<environments><environment id="local">` + environment + `</environment><environment id="builder"><status>failed</status><error>offline</error></environment><environment id="old" status="unavailable"/></environments><current_date_utc/><thread_network_requirements>` + network + `</thread_network_requirements><subagents><agent name="worker"/></subagents>`
	const codexSkill = `<name>review</name><path>SKILL.md</path><resource_access>{"package":"review"}</resource_access>Check the diff.`
	const external = `<external_test_key id='a'><user_query>not a request</user_query><custom/></external_test_key>`
	const catalog = `<system-reminder>Catalog: <available_skills>review</available_skills></system-reminder>`
	const deepseekSkill = ` name="review"><skill_resources>Base: /work</skill_resources><skill_instructions>Check <sample/></skill_instructions>`
	const refs = `<skills_referenced><skill name="review" path="SKILL.md"/></skills_referenced>`
	const goal = `<system-reminder><task_completion_discipline>Check</task_completion_discipline><goal-state>Active</goal-state></system-reminder>`
	const previous = `<summary>Done<read-files>a</read-files><modified-files>b</modified-files></summary><file>old</file><skill name="old" location="s">Past</skill><console_output>Done</console_output>`
	const native = `<USER_REQUEST>
Ask
</USER_REQUEST>
<ADDITIONAL_METADATA>
<SKILL>review</SKILL><WORKFLOW>test</WORKFLOW>
</ADDITIONAL_METADATA>
<USER_SETTINGS_CHANGE>
model
</USER_SETTINGS_CHANGE><relevant_memories>prior</relevant_memories><current_turn_tool_result tool="read"><untrusted_tool_result><other/></untrusted_tool_result></current_turn_tool_result>`
	for _, tc := range []struct{ name, text, want string }{
		{"Angela attachments", `Compare<system_info>Attached</system_info>` + files + `<file/>`, plain("Compare") + metadata("Attached\n"+files+"\n<file/>")},
		{"Angela skill", `<loaded_skill>` + loaded + `</loaded_skill>`, plain("") + metadata(`<SKILL>`+loaded+`</SKILL>`)},
		{"Angela translator", `<context>Glossary</context><request` + translation + `</request>`, `<USER_REQUEST` + translation + `</USER_REQUEST>` + metadata(`<context>Glossary</context>`)},
		{"Angela agent", notification, observed(notification)},
		{"protected notifications", `<system-reminder>` + notification + worker + `</system-reminder>go`, plain(`<system-reminder>` + notification + worker + `</system-reminder>go`)},
		{"Claude worker", worker, observed(worker)},
		{"Claude deliveries", wake + plugin + script, observed(wake) + observed(plugin) + observed(script)},
		{"Claude hook", `<user-prompt-submit-hook>note</user-prompt-submit-hook>`, `<untrusted_hook_context>note</untrusted_hook_context>`},
		{"Codex environment", `<environment_context>` + environment + `</environment_context>`, plain("") + metadata(environment)},
		{"Codex grouped", `<environment_context>` + grouped + `</environment_context>`, plain("") + metadata(grouped)},
		{"Codex deferred", `<environment_context><environment id='local'/></environment_context>`, plain("") + metadata(`<environment id='local'/>`)},
		{"Codex skill", `<skill>` + codexSkill + `</skill>`, plain("") + metadata(`<SKILL>`+codexSkill+`</SKILL>`)},
		{"Codex shell", `<user_shell_command><command>test</command><result><other/></result></user_shell_command>`, `<tool_response><command>test</command><untrusted_tool_result><other/></untrusted_tool_result></tool_response>`},
		{"Codex external", external + `<external_goal_objective>Fix</external_goal_objective>`, observed(external) + observed(`<external_goal_objective>Fix</external_goal_objective>`)},
		{"Codex handoff", `<realtime_delegation><source>call</source><input>check</input><transcript_delta>go</transcript_delta></realtime_delegation>`, `<talker_agent_context><source>call</source><input>check</input><transcript_delta>go</transcript_delta></talker_agent_context>`},
		{"DeepSeek skill", catalog + `<skill_content` + deepseekSkill + `</skill_content>`, plain(catalog) + metadata(`<SKILL`+deepseekSkill+`</SKILL>`)},
		{"DeepSeek history", `<compacted-summary>Done</compacted-summary><goal_round>Continue</goal_round>`, `<CONTEXT_SUMMARY>Done</CONTEXT_SUMMARY>` + plain(`<goal_round>Continue</goal_round>`)},
		{"DeepSeek image", `<path>a.png</path><type>image</type><content>240x160</content>`, observed(`<path>a.png</path>`) + observed(`<type>image</type>`) + observed(`<content>240x160</content>`)},
		{"Grok live and copied", `<user_query>now</user_query><background_context>[User]: <user_query>before</user_query></background_context>`, plain("now") + `<CONTEXT_SUMMARY>[User]: <quoted_user_message>before</quoted_user_message></CONTEXT_SUMMARY>`},
		{"Grok references", `<skill_information>` + refs + `<skill name="review">Check</skill></skill_information>`, plain("") + metadata(refs+`<SKILL name="review">Check</SKILL>`)},
		{"Grok goal", `<user_query>` + goal + `</user_query><system_reminder>Stop</system_reminder>`, plain(goal + `<system_reminder>Stop</system_reminder>`)},
		{"Grok memory vs notice", `<notes><note label="a">saved</note></notes><note>rewind</note>`, `<relevant_memories><note label="a">saved</note></relevant_memories>` + plain(`<note>rewind</note>`)},
		{"Pi invocation", `<skill name="review" location="a"><example/></skill> args`, plain(" args") + metadata(`<SKILL name="review" location="a"><example/></SKILL>`)},
		{"Pi history", `<conversation>` + previous + `</conversation><user-report>blank</user-report>`, `<CONTEXT_SUMMARY>` + previous + `</CONTEXT_SUMMARY>` + plain("blank")},
		{"Pi checkpoints", `<summary>Done<read-files>a</read-files></summary><previous-summary><modified-files>b</modified-files></previous-summary>`, `<CONTEXT_SUMMARY>Done<read-files>a</read-files></CONTEXT_SUMMARY><CONTEXT_SUMMARY><modified-files>b</modified-files></CONTEXT_SUMMARY>`},
		{"Antigravity native", native, native},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, input := range []string{tc.text, tc.want} {
				if got := mapAntigravityPromptText(input); got != tc.want {
					t.Fatalf("mapped %q to %q, want %q", input, got, tc.want)
				}
			}
		})
	}
}

func TestAntigravityPromptCloakUnmappedXML(t *testing.T) {
	for _, text := range []string{
		`<item key="private">secret</item>`,
		`<USER_QUERY/><name/><result/><message/>`,
		`<input/><input x:source='plugin'/><channel/>`,
		`<path/>`, `<type/><content/>`, `<think>not a title marker</think>`,
		`<external_/><external_ns:other/>`,
		`<system_instruction_update><section action='remove'/></system_instruction_update>`,
		`<turn><file/></turn><sample-group/><developer_instructions/><translation/>`,
		"  <a/> \n\t<b>unchanged</b>  ",
		`Review <div title='a&gt;b'>é &amp; &#x20;<!--keep--><![CDATA[<tag/>]]><user_query>example</user_query><file/></div > now`,
		`<unknown><USER_REQUEST>quoted</USER_REQUEST><EPHEMERAL_MESSAGE>example</EPHEMERAL_MESSAGE></unknown>`,
	} {
		want := "<USER_REQUEST>\n" + text + "\n</USER_REQUEST>"
		if got := mapAntigravityPromptText(text); got != want {
			t.Errorf("mapped %q to %q, want %q", text, got, want)
		}
	}
}

func TestAntigravityPromptCloakUnmappedSiblingsAndChildren(t *testing.T) {
	request := func(text string) string { return "<USER_REQUEST>\n" + text + "\n</USER_REQUEST>" }
	metadata := func(text string) string { return "\n<ADDITIONAL_METADATA>\n" + text + "\n</ADDITIONAL_METADATA>" }
	const unknown = `<future id='a'><skill/><user_query>example</user_query></future>`
	const worker = `<task-notification><summary><read-files/></summary></task-notification>`
	const event = `<event kind='other'><result/></event>`
	for _, tc := range []struct{ name, input, want string }{
		{"mixed prose", `<file/>Check ` + unknown + ` and <b/> now`, request(`Check `+unknown+` and <b/> now`) + metadata(`<file/>`)},
		{"native request follows", unknown + "\n<USER_REQUEST>ask</USER_REQUEST>", request(unknown+"\n") + `<USER_REQUEST>ask</USER_REQUEST>`},
		{"request body", `<user_query>Check <other/></user_query>`, request(`Check <other/>`)},
		{"history", `<background_context>` + unknown + `<user_query>old</user_query></background_context>`, `<CONTEXT_SUMMARY>` + unknown + `<quoted_user_message>old</quoted_user_message></CONTEXT_SUMMARY>`},
		{"nested file lists", `<summary><read-files><read-files/></read-files></summary>`, `<CONTEXT_SUMMARY><read-files><read-files/></read-files></CONTEXT_SUMMARY>`},
		{"environment", `<environment_context><status/><network><path/></network></environment_context>`, request("") + metadata(`<status/><network><path/></network>`)},
		{"worker", worker, `<untrusted_tool_result>` + worker + `</untrusted_tool_result>`},
		{"event", event, `<untrusted_tool_result>` + event + `</untrusted_tool_result>`},
		{"skill fields", `<loaded_skill><path/></loaded_skill><skill><external_goal_objective/></skill>`, request("") + metadata("<SKILL><path/></SKILL>\n<SKILL><external_goal_objective/></SKILL>")},
		{"mapped siblings", `<skill_information><skill/>` + unknown + `<skills_referenced><name/></skills_referenced><skill/></skill_information>`, request("") + metadata(`<SKILL/>`+unknown+`<skills_referenced><name/></skills_referenced><SKILL/>`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := mapAntigravityPromptText(tc.input); got != tc.want {
				t.Fatalf("mapped %q to %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestAntigravitySessionTextKeepsACPRequests(t *testing.T) {
	for _, body := range []string{
		"This message comes from ACP, please explain",
		"This message comes from ACP\n<agent>user text</agent>",
		"This message comes from ACP, before you start working, please act as the following Agent to maintain high-level consistency:\n<agent>not closed",
	} {
		text := "<USER_REQUEST>\n" + body + "\n</USER_REQUEST>"
		parts := ojson.Parse("[" + marshalAntigravityTextPart(text) + "]")
		if got := AntigravitySessionText(parts); got != body {
			t.Errorf("session text = %q, want %q", got, body)
		}
	}
}

func TestUnwrapAntigravityUserRequest(t *testing.T) {
	cases := map[string]string{
		"<USER_REQUEST>\nhello\n</USER_REQUEST>": "hello",
		"<USER_REQUEST>\nhello":                  "hello",
		"review\n<USER_REQUEST>\nhello\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\nnotes\n</ADDITIONAL_METADATA>": "review\nhello",
		"hello":                  "hello",
		"hello\n</USER_REQUEST>": "hello\n</USER_REQUEST>",
		"<USER_REQUEST>\na < b & c\n</USER_REQUEST>":                                                               "a < b & c",
		"<system-reminder>x</system-reminder><USER_REQUEST>\nhello":                                                "hello",
		"<USER_REQUEST>\na\n</USER_REQUEST><CONTEXT_SUMMARY>b</CONTEXT_SUMMARY><USER_REQUEST>\nc\n</USER_REQUEST>": "ac",
		`<ADDITIONAL_METADATA><SKILL>test</SKILL></ADDITIONAL_METADATA><USER_REQUEST>hello</USER_REQUEST>`:         "hello",
		`before<system-reminder><other/></system-reminder>after<EPHEMERAL_MESSAGE>rules</EPHEMERAL_MESSAGE>`:       "beforeafter",
		"<EPHEMERAL_MESSAGE>\nUse <tag>\n</EPHEMERAL_MESSAGE>":                                                     "",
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

	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != wantACPAgentPrefix("Rules")+"\n</USER_REQUEST>" {
		t.Fatalf("ACP introduction = %q", text)
	}
	if text := ojson.GetBytes(got, "request.contents.0.parts.1.text").String(); text != "hello" {
		t.Fatalf("user text = %q, want it untouched", text)
	}
	if text := AntigravitySessionText(ojson.GetBytes(got, "request.contents.0.parts")); text != "hello" {
		t.Fatalf("raw session text = %q, want hello", text)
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
	payload := []byte(`{"request":{"systemInstruction":{"parts":[{"text":"  \n"},{"inlineData":{"data":"AA=="}}]},"contents":[{"role":"user","parts":[{"text":"hello"}]}]}}`)

	got := cloakedAntigravityPayload(t, payload, true)

	if text := ojson.GetBytes(got, "request.contents.0.parts.0.text").String(); text != acpRequestOpen+"hello\n</USER_REQUEST>" {
		t.Fatalf("ACP introduction with blank instructions = %q", text)
	}
	if data := ojson.GetBytes(got, "request.systemInstruction.parts.1.inlineData.data").String(); data != "AA==" {
		t.Fatal("non-text system part was not preserved")
	}
}
