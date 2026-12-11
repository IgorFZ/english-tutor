package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Regression tests for the adversarial review findings (H1-H5, M1-M7, L3).

func TestFailedInstallNotRecordedInState(t *testing.T) { // H2
	h := isolate(t)
	mustWrite(t, filepath.Join(h, ".claude/settings.json"), "{invalid json")
	if err := runInstall([]string{"--agent", "claude", "--yes"}); err == nil {
		t.Fatal("install with corrupt settings should fail")
	}
	st, err := loadState()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Agents) != 0 {
		t.Fatalf("failed agent recorded in state: %v", st.Agents)
	}
}

func TestFailedUninstallAllKeepsBinaryAndState(t *testing.T) { // H1
	h := isolate(t)
	if err := runInstall([]string{"--agent", "claude", "--yes"}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(h, ".claude/settings.json")
	mustWrite(t, p, "{corrupted")
	if err := runUninstall([]string{"--all", "--yes"}); err == nil {
		t.Fatal("uninstall with corrupt settings should fail")
	}
	if !exists(t, filepath.Join(h, ".local/bin/english-tutor")) {
		t.Fatal("binary deleted despite failed uninstall")
	}
	if !exists(t, filepath.Join(h, ".english-tutor/installed.json")) {
		t.Fatal("state deleted despite failed uninstall")
	}
	st, _ := loadState()
	found := false
	for _, id := range st.Agents {
		if id == "claude" {
			found = true
		}
	}
	if !found {
		t.Fatalf("claude dropped from state despite failed removal: %v", st.Agents)
	}
}

func TestRelativeEnvHomeResolvedConsistently(t *testing.T) { // H3
	h := isolate(t)
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)
	if err := os.Chdir(h); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COPILOT_HOME", "relcopilot")
	if got := copilotHome(h); filepath.IsAbs(got) != true || !strings.HasSuffix(got, "relcopilot") {
		t.Fatalf("copilotHome not absolutized: %s", got)
	}
	if err := runInstall([]string{"--agent", "copilot", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if !exists(t, filepath.Join(h, "relcopilot/copilot-instructions.md")) {
		t.Fatal("relative COPILOT_HOME install landed in unexpected place")
	}
	for _, s := range detectAgents(h, nil) {
		if s.a.ID == "copilot" && !s.configured {
			t.Fatal("copilot not detected as configured after install (detection/install disagree)")
		}
	}
}

func TestNullJSONConfigNoPanic(t *testing.T) { // M1
	h := isolate(t)
	mustWrite(t, filepath.Join(h, ".claude/settings.json"), "null")
	if err := runInstall([]string{"--agent", "claude", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(t, filepath.Join(h, ".claude/settings.json")), "english-tutor") {
		t.Fatal("hooks not installed into null config")
	}
}

func TestCorruptStateTolerated(t *testing.T) { // M2
	h := isolate(t)
	p := filepath.Join(h, ".english-tutor/installed.json")
	mustWrite(t, p, "{\"agents\": [")
	if err := runInstall([]string{"--agent", "cursor", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if !exists(t, p+".corrupt") {
		t.Fatal("corrupt state not preserved as .corrupt")
	}
	if err := runUninstall([]string{"--all", "--yes"}); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateRejectsListAndDryRun(t *testing.T) { // M5
	isolate(t)
	for _, args := range [][]string{{"--list"}, {"--dry-run"}, {"--agent", "claude", "--dry-run"}} {
		if err := update(args); err == nil {
			t.Fatalf("update %v accepted", args)
		}
	}
}

func TestBigJSONIntPreserved(t *testing.T) { // M6
	h := isolate(t)
	p := filepath.Join(h, ".config/opencode/opencode.json")
	mustWrite(t, p, "{\"big\": 9007199254740993}\n")
	if err := runInstall([]string{"--agent", "opencode", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, p); !strings.Contains(got, "9007199254740993") {
		t.Fatalf("big int lost precision: %s", got)
	}
}

func TestRemoveBlockKeepsOtherBlankLines(t *testing.T) { // M7
	h := isolate(t)
	p := filepath.Join(h, ".gemini/GEMINI.md")
	mustWrite(t, p, "# Mine\n\n```\nline\n\n\nline2\n```\n")
	if err := runInstall([]string{"--agent", "gemini", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if err := runUninstall([]string{"--agent", "gemini", "--yes"}); err != nil {
		t.Fatal(err)
	}
	got := read(t, p)
	if !strings.Contains(got, "line\n\n\nline2") {
		t.Fatalf("unrelated blank lines collapsed: %q", got)
	}
	if strings.Contains(got, "english-tutor") {
		t.Fatalf("tutor block remains: %q", got)
	}
}

func TestAiderSingleValueReadConverted(t *testing.T) { // H5
	h := isolate(t)
	conf := filepath.Join(h, ".aider.conf.yml")
	mustWrite(t, conf, "model: gpt-5\nread: CONVENTIONS.md\n")
	if err := runInstall([]string{"--agent", "aider", "--yes"}); err != nil {
		t.Fatal(err)
	}
	got := read(t, conf)
	if !strings.Contains(got, "CONVENTIONS.md") || !strings.Contains(got, sharedInstructionsPath(h)) {
		t.Fatalf("single-value read after install: %s", got)
	}
	if err := runUninstall([]string{"--agent", "aider", "--yes"}); err != nil {
		t.Fatal(err)
	}
	got = read(t, conf)
	if strings.Contains(got, sharedInstructionsPath(h)) || !strings.Contains(got, "CONVENTIONS.md") {
		t.Fatalf("single-value read after uninstall: %s", got)
	}
}

func TestAiderCommentMentioningPathSurvivesUninstall(t *testing.T) { // M3a
	h := isolate(t)
	conf := filepath.Join(h, ".aider.conf.yml")
	shared := sharedInstructionsPath(h)
	mustWrite(t, conf, "read: CONVENTIONS.md # see "+shared+"\n")
	if err := runInstall([]string{"--agent", "aider", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if err := runUninstall([]string{"--agent", "aider", "--yes"}); err != nil {
		t.Fatal(err)
	}
	got := read(t, conf)
	if !strings.Contains(got, "CONVENTIONS.md") {
		t.Fatalf("user read entry deleted via comment match: %s", got)
	}
	if strings.Contains(got, "- "+shared) || strings.Contains(got, "- '"+shared+"'") {
		t.Fatalf("tutor entry remains: %s", got)
	}
}

func TestAiderQuotedCommaFilenamePreserved(t *testing.T) { // M3b
	h := isolate(t)
	conf := filepath.Join(h, ".aider.conf.yml")
	mustWrite(t, conf, "read: [CONVENTIONS.md, \"notes,draft.md\"]\n")
	if err := runInstall([]string{"--agent", "aider", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if err := runUninstall([]string{"--agent", "aider", "--yes"}); err != nil {
		t.Fatal(err)
	}
	got := read(t, conf)
	if !strings.Contains(got, `"notes,draft.md"`) || strings.Contains(got, sharedInstructionsPath(h)) {
		t.Fatalf("quoted comma filename corrupted: %s", got)
	}
}

func TestAiderBlockListOnlyTutorDropsKey(t *testing.T) { // M4
	h := isolate(t)
	conf := filepath.Join(h, ".aider.conf.yml")
	mustWrite(t, conf, "model: gpt-5\n")
	if err := runInstall([]string{"--agent", "aider", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if err := runUninstall([]string{"--agent", "aider", "--yes"}); err != nil {
		t.Fatal(err)
	}
	// standalone append case: whole conf (only our entry) is removed
	if exists(t, conf) && strings.Contains(read(t, conf), "read:") {
		t.Fatalf("empty read: key left behind: %s", read(t, conf))
	}
	// block-list form built by hand
	mustWrite(t, conf, "model: gpt-5\nread:\n  - "+sharedInstructionsPath(h)+"\n")
	if err := runUninstall([]string{"--agent", "aider", "--yes"}); err != nil {
		t.Fatal(err)
	}
	got := read(t, conf)
	if strings.Contains(got, "read:") || !strings.Contains(got, "model: gpt-5") {
		t.Fatalf("block-list-only-tutor uninstall: %s", got)
	}
}

func TestNonInteractiveEnvParsing(t *testing.T) { // L3
	isolate(t)
	for _, tc := range []struct {
		v    string
		want bool
	}{{"", false}, {"0", false}, {"false", false}, {"off", false}, {"1", true}, {"true", true}, {"yes", true}} {
		t.Setenv("ENGLISH_TUTOR_NONINTERACTIVE", tc.v)
		if got := nonInteractive(selOpts{}); got != tc.want {
			t.Fatalf("ENGLISH_TUTOR_NONINTERACTIVE=%q: got %v want %v", tc.v, got, tc.want)
		}
	}
}

func TestCRLFBlockRoundTrip(t *testing.T) { // L2
	h := isolate(t)
	p := filepath.Join(h, ".gemini/GEMINI.md")
	mustWrite(t, p, "# Mine\r\n\r\nKeep.\r\n")
	if err := runInstall([]string{"--agent", "gemini", "--yes"}); err != nil {
		t.Fatal(err)
	}
	got := read(t, p)
	if strings.ReplaceAll(got, "\r\n", "") != strings.ReplaceAll(got, "\n", "") && !strings.Contains(got, "\r\n"+blockStart) {
		t.Fatalf("block not inserted with CRLF: %q", got)
	}
	if err := runUninstall([]string{"--agent", "gemini", "--yes"}); err != nil {
		t.Fatal(err)
	}
	got = read(t, p)
	if strings.Contains(got, blockStart) || !strings.Contains(got, "Keep.") {
		t.Fatalf("CRLF uninstall: %q", got)
	}
}
