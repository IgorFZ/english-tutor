package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFetchReleaseAssetChecksChecksum(t *testing.T) {
	data := []byte("test binary")
	sum := sha256.Sum256(data)
	valid := true
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := string(data)
		if strings.HasSuffix(r.URL.Path, ".sha256") {
			if valid {
				body = fmt.Sprintf("%x  tutor\n", sum)
			} else {
				body = fmt.Sprintf("%064d  tutor\n", 0)
			}
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	got, err := fetchReleaseAsset(client, "https://example.test", "tutor")
	if err != nil || string(got) != string(data) {
		t.Fatalf("%q %v", got, err)
	}
	valid = false
	if _, err := fetchReleaseAsset(client, "https://example.test", "tutor"); err == nil {
		t.Fatal("accepted an invalid checksum")
	}
}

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
	if err := runInstall([]string{"--agent", "codex", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if err := runInstall([]string{"--agent", "codex", "--yes"}); err != nil {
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
