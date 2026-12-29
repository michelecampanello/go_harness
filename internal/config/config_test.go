package config

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestNormalize(t *testing.T) {
	for _, tc := range []struct {
		model        string
		window, want int
	}{
		{"qwen", -1, 8192}, {"docker.io/qwen", -1, 8192}, {"custom", -1, 4096}, {"custom", 0, 0}, {"custom", 1024, 1024},
	} {
		cfg := defaults
		cfg.Runner.QwenModel = "qwen"
		cfg.Runner.QwenContext = 8192
		cfg.Runner.FallbackContext = 4096
		cfg.Model = tc.model
		cfg.ContextTokens = tc.window
		if err := cfg.Normalize(); err != nil || cfg.ContextTokens != tc.want {
			t.Errorf("%+v: %v, %d", tc, err, cfg.ContextTokens)
		}
	}
	for _, invalid := range []Config{{MaxSteps: -1}, {ContextTurns: -1}, {ContextTokens: 1023}, {ContextTokens: -2}} {
		cfg := defaults
		cfg.MaxSteps = invalid.MaxSteps
		cfg.ContextTurns = invalid.ContextTurns
		cfg.ContextTokens = invalid.ContextTokens
		if cfg.Normalize() == nil {
			t.Errorf("configurazione accettata: %+v", cfg)
		}
	}
}

func TestFileAndFlagPrecedence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom.json")
	if err := os.WriteFile(path, []byte(`{"model":"other","max_steps":7,"write":true,"runner":{"fallback_context":8192},"tools":{"read_bytes":128}}`), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := parse([]string{"-write=false", "-config", path, "-max-steps", "0"}, io.Discard)
	if err != nil || c.Write || c.MaxSteps != 0 || c.ContextTokens != 8192 || c.Tools.ReadBytes != 128 || c.Runner.Endpoint != defaults.Runner.Endpoint {
		t.Fatal(c, err)
	}
	if c, err := parse(nil, io.Discard); err != nil || c.Model != defaults.Model || c.Tools != defaults.Tools {
		t.Fatal(c, err)
	}
}

func TestRejectInvalidFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	for _, input := range []string{"null", "{} {}", `{"wrong":1}`, `{"tools":{"read_bytes":2}}`, `{"runner":{"endpoint":"https://example.org"}}`, `{"ui":{"title_chars":0}}`, `{"improve":{"test_seconds":-1}}`} {
		if err := os.WriteFile(path, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := parse([]string{"-config", path}, io.Discard); err == nil {
			t.Errorf("config accettata: %s", input)
		}
	}
}

func TestModelProfiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "models.json")
	data := `{"model":"other","context_turns":5,"max_steps":9,"profiles":{"small":{"context_tokens":2048,"context_turns":0,"max_steps":3,"calls_per_step":1}}}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := parse([]string{"-max-steps", "0", "-config", path, "-model", "docker.io/small"}, io.Discard)
	if err != nil || c.ContextTokens != 2048 || c.ContextTurns != 0 || c.MaxSteps != 0 || c.Tools.CallsPerStep != 1 {
		t.Fatal(c, err)
	}
	c, err = parse([]string{"-config", path}, io.Discard)
	if err != nil || c.MaxSteps != 9 || c.ContextTurns != 5 || c.Tools != defaults.Tools {
		t.Fatal(c, err)
	}
	if err := os.WriteFile(path, []byte(`{"profiles":{"bad":{"calls_per_step":0}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := parse([]string{"-config", path}, io.Discard); err == nil {
		t.Fatal("profilo non valido accettato")
	}
}
