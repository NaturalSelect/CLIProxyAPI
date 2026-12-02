package config

import "testing"

func TestClaudeConfigRequestCompressionMinBytes(t *testing.T) {
	for _, tt := range []struct {
		name string
		cfg  *ClaudeConfig
		want int
	}{
		{name: "nil", want: 4096},
		{name: "zero", cfg: &ClaudeConfig{}, want: 4096},
		{name: "negative", cfg: &ClaudeConfig{UpstreamRequestCompressionMinBytes: -1}, want: 4096},
		{name: "explicit", cfg: &ClaudeConfig{UpstreamRequestCompressionMinBytes: 2048}, want: 2048},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.RequestCompressionMinBytes(); got != tt.want {
				t.Fatalf("RequestCompressionMinBytes()=%d, want %d", got, tt.want)
			}
		})
	}
}

func TestParseConfigBytesClaudeUpstreamRequestCompression(t *testing.T) {
	tests := []struct {
		name     string
		yaml     string
		want     bool
		wantMini int
	}{
		{name: "defaults to disabled", yaml: "port: 8317\n", want: false, wantMini: 4096},
		{name: "legacy layout", yaml: "claude:\n  upstream-request-compression: true\n  upstream-request-compression-min-bytes: 8192\n", want: true, wantMini: 8192},
		{name: "v8 layout", yaml: "config-version: 8\nupstream:\n  claude:\n    upstream-request-compression: true\n    upstream-request-compression-min-bytes: 8192\n", want: true, wantMini: 8192},
		{name: "v8 explicit false", yaml: "config-version: 8\nupstream:\n  claude:\n    upstream-request-compression: false\n", want: false, wantMini: 4096},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, errParse := ParseConfigBytes([]byte(tt.yaml))
			if errParse != nil {
				t.Fatalf("ParseConfigBytes() error = %v", errParse)
			}
			if got := cfg.Claude.UpstreamRequestCompression; got != tt.want {
				t.Fatalf("cfg.Claude.UpstreamRequestCompression = %t, want %t", got, tt.want)
			}
			if got := cfg.Claude.RequestCompressionMinBytes(); got != tt.wantMini {
				t.Fatalf("cfg.Claude.RequestCompressionMinBytes() = %d, want %d", got, tt.wantMini)
			}
		})
	}
}
