package config

import "testing"

func TestRequestCompressionLevelDefaultsAndBounds(t *testing.T) {
	for _, tt := range []struct {
		name string
		got  int
		want int
	}{
		{name: "antigravity nil", got: (*AntigravityConfig)(nil).RequestCompressionLevel(), want: 1},
		{name: "antigravity unset", got: (&AntigravityConfig{}).RequestCompressionLevel(), want: 1},
		{name: "antigravity above range", got: (&AntigravityConfig{UpstreamRequestCompressionLevel: 10}).RequestCompressionLevel(), want: 1},
		{name: "antigravity explicit", got: (&AntigravityConfig{UpstreamRequestCompressionLevel: 6}).RequestCompressionLevel(), want: 6},
		{name: "codex nil", got: (*CodexConfig)(nil).RequestCompressionLevel(), want: 3},
		{name: "codex unset", got: (&CodexConfig{}).RequestCompressionLevel(), want: 3},
		{name: "codex negative", got: (&CodexConfig{UpstreamRequestCompressionLevel: -1}).RequestCompressionLevel(), want: 3},
		{name: "codex above range", got: (&CodexConfig{UpstreamRequestCompressionLevel: 23}).RequestCompressionLevel(), want: 3},
		{name: "codex explicit", got: (&CodexConfig{UpstreamRequestCompressionLevel: 19}).RequestCompressionLevel(), want: 19},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Fatalf("RequestCompressionLevel() = %d, want %d", tt.got, tt.want)
			}
		})
	}
}

func TestParseConfigBytesUpstreamRequestCompressionLevel(t *testing.T) {
	for _, tt := range []struct {
		name         string
		yaml         string
		wantCodex    int
		wantAntigrav int
	}{
		{name: "defaults", yaml: "port: 8317\n", wantCodex: 3, wantAntigrav: 1},
		{
			name:         "legacy layout",
			yaml:         "codex:\n  upstream-request-compression-level: 12\nantigravity:\n  upstream-request-compression-level: 7\n",
			wantCodex:    12,
			wantAntigrav: 7,
		},
		{
			name: "v8 layout",
			yaml: "config-version: 8\nupstream:\n  codex:\n    upstream-request-compression-level: 12\n" +
				"oauth:\n  providers:\n    antigravity:\n      upstream-request-compression-level: 7\n",
			wantCodex:    12,
			wantAntigrav: 7,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, errParse := ParseConfigBytes([]byte(tt.yaml))
			if errParse != nil {
				t.Fatalf("ParseConfigBytes() error = %v", errParse)
			}
			if got := cfg.Codex.RequestCompressionLevel(); got != tt.wantCodex {
				t.Fatalf("Codex level = %d, want %d", got, tt.wantCodex)
			}
			if got := cfg.Antigravity.RequestCompressionLevel(); got != tt.wantAntigrav {
				t.Fatalf("Antigravity level = %d, want %d", got, tt.wantAntigrav)
			}
		})
	}
}
