package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolate(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("ENGLISH_TUTOR_HOME", filepath.Join(h, ".english-tutor"))
	return h
}
func TestSettingsRoundTrip(t *testing.T) {
	isolate(t)
	if err := set("explanation_language", "Portuguese"); err != nil {
		t.Fatal(err)
	}
	if err := set("logging", "false"); err != nil {
		t.Fatal(err)
	}
	p, err := load()
	if err != nil || p.Language != "Portuguese" || p.Logging {
		t.Fatalf("%+v %v", p, err)
	}
	if set("mode", "wrong") == nil {
		t.Fatal("invalid mode accepted")
	}
}
func TestInstallationMigratesHooks(t *testing.T) {
	h := isolate(t)
	path := filepath.Join(h, ".codex/hooks.json")
	if err := write(path, []byte(`{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"existing"},{"type":"command","command":"python3 \"/home/me/.config/english-tutor/hooks/tutor.py\" prompt"}]}]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := install(); err != nil {
		t.Fatal(err)
	}
	if err := install(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err = json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, "existing") || strings.Contains(s, "tutor.py") || strings.Count(s, "hook prompt") != 1 {
		t.Fatal(s)
	}
}
func TestLogSkipsInvalidEntries(t *testing.T) {
	isolate(t)
	if e := write(filepath.Join(dataDir(), "practice.jsonl"), []byte("{\"category\":\"articles\"}\ninvalid\n"), 0600); e != nil {
		t.Fatal(e)
	}
	rows, e := records()
	if e != nil || len(rows) != 1 {
		t.Fatalf("%v %v", rows, e)
	}
}
