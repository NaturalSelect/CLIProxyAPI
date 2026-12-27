package config_test

import (
	"testing"

	"github.com/MoeForge/moego/json"
	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/config"
)

func TestAntigravityPromptCloakSDK(t *testing.T) {
	cfg := config.Config{Antigravity: config.AntigravityConfig{PromptCloak: true}}
	raw, err := json.Marshal(cfg.Antigravity)
	if err != nil {
		t.Fatal(err)
	}
	if !ojson.GetBytes(raw, "prompt-cloak").Bool() || ojson.GetBytes(raw, "system-reminder").Exists() {
		t.Fatalf("unexpected JSON keys: %s", raw)
	}
	for _, tc := range []struct {
		body string
		want bool
	}{
		{`{}`, false},
		{`{"system-reminder":true}`, false},
		{`{"prompt-cloak":true}`, true},
		{`{"prompt-cloak":false,"system-reminder":true}`, false},
	} {
		var provider config.AntigravityConfig
		if errDecode := json.Unmarshal([]byte(tc.body), &provider); errDecode != nil {
			t.Fatal(errDecode)
		}
		if provider.PromptCloak != tc.want {
			t.Errorf("decoding %s: got %v, want %v", tc.body, provider.PromptCloak, tc.want)
		}
	}
}

func TestAntigravityPromptCloakSDKYAML(t *testing.T) {
	for _, tc := range []struct {
		body string
		want bool
	}{
		{"antigravity: {}", false},
		{"antigravity: {system-reminder: true}", true},
		{"antigravity: {prompt-cloak: true}", true},
		{"antigravity: {system-reminder: true, prompt-cloak: false}", false},
		{"oauth: {providers: {antigravity: {system-reminder: true}}}", true},
		{"oauth: {providers: {antigravity: {prompt-cloak: true}}}", true},
		{"oauth: {providers: {antigravity: {prompt-cloak: false, system-reminder: true}}}", false},
		{"antigravity: {prompt-cloak: true}\noauth: {providers: {antigravity: {system-reminder: false}}}", false},
	} {
		cfg, err := config.ParseConfigBytes([]byte(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Antigravity.PromptCloak != tc.want {
			t.Errorf("parsing %s: got %v, want %v", tc.body, cfg.Antigravity.PromptCloak, tc.want)
		}
	}
}
