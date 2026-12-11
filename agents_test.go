package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := write(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Stat(path)
	return err == nil
}

func TestParseSelOpts(t *testing.T) {
	o, err := parseSelOpts([]string{"--agent", "opencode,claude-code"}, "u")
	if err != nil || len(o.explicit) != 2 || o.explicit[0] != "opencode" || o.explicit[1] != "claude" {
		t.Fatalf("%+v %v", o, err)
	}
	o, err = parseSelOpts([]string{"--agents=cursor", "copilot", "--dry-run"}, "u")
	if err != nil || len(o.explicit) != 2 || !o.dryRun {
		t.Fatalf("%+v %v", o, err)
	}
	if _, err := parseSelOpts([]string{"--agent", "nope"}, "u"); err == nil {
		t.Fatal("unknown agent accepted")
	}
	if _, err := parseSelOpts([]string{"--bogus"}, "u"); err == nil {
		t.Fatal("unknown flag accepted")
	}
	if _, err := parseSelOpts([]string{"--all", "--agent", "claude"}, "u"); err == nil {
		t.Fatal("--all with --agent accepted")
	}
}

func TestDetection(t *testing.T) {
	h := isolate(t)
	stub := filepath.Join(h, "bin")
	mustWrite(t, filepath.Join(stub, "qwen"), "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(stub, "qwen"), 0755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(h, ".cursor/cli.json"), "{}\n")
	t.Setenv("PATH", stub)
	byID := map[string]status{}
	for _, s := range detectAgents(h, nil) {
		byID[s.a.ID] = s
	}
	if !byID["qwen"].detected() || byID["qwen"].binary == "" {
		t.Fatalf("qwen not detected via PATH: %+v", byID["qwen"])
	}
	if !byID["cursor"].detected() {
		t.Fatalf("cursor not detected via config dir: %+v", byID["cursor"])
	}
	if byID["aider"].detected() || byID["kimi"].detected() {
		t.Fatal("false positive detection")
	}
	if byID["qwen"].configured {
		t.Fatal("qwen reported configured before install")
	}
}

func TestAutoSelectionAndFallback(t *testing.T) {
	empty := []status{}
	for _, a := range agents {
		empty = append(empty, status{a: a})
	}
	sel, fallback, err := resolveSelection(empty, installState{}, selOpts{yes: true}, false)
	if err != nil || !fallback || len(sel) != len(agents) {
		t.Fatalf("empty detection should fall back to all: %d %v %v", len(sel), fallback, err)
	}
	// detected/configured/state agents win over fallback
	mk := func(id string) status { return status{a: agentByID(id)} }
	sts := []status{mk("claude"), mk("codex")}
	sts[0].configDir = true
	st := installState{Agents: []string{"amp"}}
	sel, fallback, err = resolveSelection(sts, st, selOpts{yes: true}, false)
	if err != nil || fallback || len(sel) != 2 {
		t.Fatalf("auto selection: %v %v %v", sel, fallback, err)
	}
	ids := map[string]bool{}
	for _, a := range sel {
		ids[a.ID] = true
	}
	if !ids["claude"] || !ids["amp"] {
		t.Fatalf("auto selection ids: %v", ids)
	}
	// uninstall with nothing installed is an error, not a silent all
	if _, _, err := resolveSelection(empty, installState{}, selOpts{yes: true}, true); err == nil {
		t.Fatal("uninstall fallback accepted")
	}
}

func TestPromptToggles(t *testing.T) {
	sts := []status{
		{a: agentByID("claude")},
		{a: agentByID("codex")},
		{a: agentByID("opencode")},
	}
	sel, err := promptSelection(sts, map[string]bool{"claude": true}, strings.NewReader("2,3\n1\n\n"), &strings.Builder{})
	if err != nil {
		t.Fatal(err)
	}
	if sel["claude"] || !sel["codex"] || !sel["opencode"] {
		t.Fatalf("prompt selection: %v", sel)
	}
	sel, err = promptSelection(sts, nil, strings.NewReader("all\n\n"), &strings.Builder{})
	if err != nil || len(sel) != 3 {
		t.Fatalf("all: %v %v", sel, err)
	}
	if _, err := promptSelection(sts, nil, strings.NewReader("q\n"), &strings.Builder{}); err == nil {
		t.Fatal("quit accepted")
	}
}

func TestOpenCodeJSONCUsesAgentsMD(t *testing.T) {
	h := isolate(t)
	jsonc := filepath.Join(h, ".config/opencode/opencode.jsonc")
	mustWrite(t, jsonc, "{\n  // user comment\n  \"theme\": \"dark\"\n}\n")
	if err := runInstall([]string{"--agent", "opencode", "--yes"}); err != nil {
		t.Fatal(err)
	}
	agentsMD := read(t, filepath.Join(h, ".config/opencode/AGENTS.md"))
	if !strings.Contains(agentsMD, blockStart) {
		t.Fatal("AGENTS.md block missing")
	}
	if exists(t, filepath.Join(h, ".config/opencode/opencode.json")) {
		t.Fatal("opencode.json created next to existing jsonc")
	}
	if got := read(t, jsonc); !strings.Contains(got, "// user comment") {
		t.Fatal("jsonc was modified")
	}
	if err := runUninstall([]string{"--agent", "opencode", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if exists(t, filepath.Join(h, ".config/opencode/AGENTS.md")) {
		t.Fatal("AGENTS.md not removed by uninstall")
	}
}

func TestOpenCodeJSONInstructionsIdempotent(t *testing.T) {
	h := isolate(t)
	jsonPath := filepath.Join(h, ".config/opencode/opencode.json")
	mustWrite(t, jsonPath, "{\"instructions\": [\"/other.md\"], \"theme\": \"dark\"}\n")
	for i := 0; i < 2; i++ {
		if err := runInstall([]string{"--agent", "opencode", "--yes"}); err != nil {
			t.Fatal(err)
		}
	}
	got := read(t, jsonPath)
	shared := sharedInstructionsPath(h)
	if strings.Count(got, shared) != 1 || !strings.Contains(got, "/other.md") || !strings.Contains(got, "\"dark\"") {
		t.Fatalf("opencode.json after install: %s", got)
	}
	// agentS should report configured
	for _, s := range detectAgents(h, nil) {
		if s.a.ID == "opencode" && !s.configured {
			t.Fatal("opencode not detected as configured")
		}
	}
}

func TestCopilotBlockPreservesAndRemoves(t *testing.T) {
	h := isolate(t)
	t.Setenv("COPILOT_HOME", "")
	p := filepath.Join(h, ".copilot/copilot-instructions.md")
	mustWrite(t, p, "# Mine\n\nKeep this.\n")
	if err := runInstall([]string{"--agent", "copilot", "--yes"}); err != nil {
		t.Fatal(err)
	}
	got := read(t, p)
	if !strings.Contains(got, "Keep this.") || !strings.Contains(got, blockStart) {
		t.Fatalf("after install: %s", got)
	}
	if err := runUninstall([]string{"--agent", "copilot", "--yes"}); err != nil {
		t.Fatal(err)
	}
	got = read(t, p)
	if strings.Contains(got, "english-tutor") || !strings.Contains(got, "Keep this.") {
		t.Fatalf("after uninstall: %s", got)
	}
}

func TestAiderReadLifecycle(t *testing.T) {
	h := isolate(t)
	conf := filepath.Join(h, ".aider.conf.yml")
	shared := sharedInstructionsPath(h)
	if err := runInstall([]string{"--agent", "aider", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, conf); !strings.Contains(got, "read: "+shared) {
		t.Fatalf("aider conf: %s", got)
	}
	if err := runUninstall([]string{"--agent", "aider", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if exists(t, conf) {
		t.Fatalf("conf should be removed when only tutor entry existed: %s", read(t, conf))
	}
	// existing inline list gets appended, and removal keeps other entries
	mustWrite(t, conf, "model: gpt-5\nread: [CONVENTIONS.md]\n")
	if err := runInstall([]string{"--agent", "aider", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, conf); !strings.Contains(got, "CONVENTIONS.md") || !strings.Contains(got, shared) {
		t.Fatalf("inline conf after install: %s", got)
	}
	if err := runUninstall([]string{"--agent", "aider", "--yes"}); err != nil {
		t.Fatal(err)
	}
	got := read(t, conf)
	if strings.Contains(got, shared) || !strings.Contains(got, "CONVENTIONS.md") || !strings.Contains(got, "model: gpt-5") {
		t.Fatalf("inline conf after uninstall: %s", got)
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	h := isolate(t)
	if err := runInstall([]string{"--agent", "claude,copilot", "--dry-run"}); err != nil {
		t.Fatal(err)
	}
	if exists(t, filepath.Join(h, ".claude")) || exists(t, filepath.Join(h, ".copilot")) ||
		exists(t, filepath.Join(h, ".local/bin/english-tutor")) || exists(t, filepath.Join(h, ".english-tutor/installed.json")) {
		t.Fatal("dry run wrote files")
	}
}

func TestUninstallRemovesHooksKeepsOthers(t *testing.T) {
	h := isolate(t)
	p := filepath.Join(h, ".codex/hooks.json")
	mustWrite(t, p, `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"user-cmd"}]}]}}`)
	if err := runInstall([]string{"--agent", "codex", "--yes"}); err != nil {
		t.Fatal(err)
	}
	got := read(t, p)
	if !strings.Contains(got, "english-tutor\\\" hook prompt") || !strings.Contains(got, "user-cmd") {
		t.Fatalf("hooks missing tutor or user hook: %s", got)
	}
	if err := runUninstall([]string{"--agent", "codex", "--yes"}); err != nil {
		t.Fatal(err)
	}
	got = read(t, p)
	if strings.Contains(got, "english-tutor") || !strings.Contains(got, "user-cmd") {
		t.Fatalf("after uninstall (tutor gone, user hook kept): %s", got)
	}
	if exists(t, filepath.Join(h, ".agents/skills/english-tutor/SKILL.md")) {
		t.Fatal("skill not removed")
	}
	if exists(t, filepath.Join(h, ".english-tutor/installed.json")) {
		t.Fatal("state file not cleaned up")
	}
}

func TestCursorSkillIsTutorBody(t *testing.T) {
	h := isolate(t)
	if err := runInstall([]string{"--agent", "cursor", "--yes"}); err != nil {
		t.Fatal(err)
	}
	got := read(t, filepath.Join(h, ".cursor/skills/english-tutor/SKILL.md"))
	if !strings.Contains(got, "name: english-tutor") || !strings.Contains(got, "Help the user practice English") {
		t.Fatalf("cursor skill body: %.200s", got)
	}
	if err := runUninstall([]string{"--agent", "cursor", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if exists(t, filepath.Join(h, ".cursor/skills/english-tutor/SKILL.md")) {
		t.Fatal("cursor skill not removed")
	}
}
