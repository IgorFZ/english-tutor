package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// actx carries install-wide context and records planned/performed actions
// so --dry-run can report without touching the filesystem.
type actx struct {
	home    string
	bin     string
	dryRun  bool
	actions []string
}

func (c *actx) do(desc string, fn func() error) error {
	c.actions = append(c.actions, desc)
	if c.dryRun {
		return nil
	}
	return fn()
}

const (
	managedMarker = "english-tutor managed entry point"
	blockStart    = "<!-- english-tutor:start -->"
	blockEnd      = "<!-- english-tutor:end -->"
)

// agent describes one coding agent integration. Paths are relative to the
// user's home directory unless a helper says otherwise (COPILOT_HOME etc.).
type agent struct {
	ID       string
	Name     string
	Binaries []string
	// detectDirs are home-relative paths whose existence means the agent
	// is probably installed (config dir / config file).
	detectDirs []string
	// probes are home-relative files; if any contains "english-tutor"
	// the agent counts as configured.
	probes     []string
	aliases    []string
	install    func(c *actx) error
	uninstall  func(c *actx) error
	detectDir  func(h string) []string // overrides detectDirs (env-based homes)
	probePaths func(h string) []string // overrides probes
}

// resolve maps a probe/dir entry to a filesystem path: entries may be
// home-relative or absolute (env-based homes such as COPILOT_HOME).
func resolve(h, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(h, p)
}

func (a *agent) dirs(h string) []string {
	if a.detectDir != nil {
		return a.detectDir(h)
	}
	return a.detectDirs
}

func (a *agent) probeList(h string) []string {
	if a.probePaths != nil {
		return a.probePaths(h)
	}
	return a.probes
}

// status is the detection result for one agent.
type status struct {
	a          *agent
	binary     string // path of first binary found in PATH, "" if none
	configDir  bool
	configured bool
}

func (s status) detected() bool { return s.binary != "" || s.configDir }

func detectAgents(h string, lookPath func(string) (string, error)) []status {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	out := make([]status, 0, len(agents))
	for _, a := range agents {
		st := status{a: a}
		for _, b := range a.Binaries {
			if p, err := lookPath(b); err == nil {
				st.binary = p
				break
			}
		}
		for _, d := range a.dirs(h) {
			if _, err := os.Stat(resolve(h, d)); err == nil {
				st.configDir = true
				break
			}
		}
		for _, p := range a.probeList(h) {
			if b, err := os.ReadFile(resolve(h, p)); err == nil && strings.Contains(string(b), "english-tutor") {
				st.configured = true
				break
			}
		}
		out = append(out, st)
	}
	return out
}

func agentByID(id string) *agent {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, a := range agents {
		if a.ID == id {
			return a
		}
		for _, al := range a.aliases {
			if al == id {
				return a
			}
		}
	}
	return nil
}

// envHome resolves an env-configured home to a single absolute path used
// consistently by install, uninstall, and detection. A relative value is
// interpreted against the current directory (via filepath.Abs) instead of
// silently meaning something different in each of those places.
func envHome(env, fallback string) string {
	d := os.Getenv(env)
	if d == "" {
		return fallback
	}
	if filepath.IsAbs(d) {
		return filepath.Clean(d)
	}
	if abs, err := filepath.Abs(d); err == nil {
		return abs
	}
	return d
}

func copilotHome(h string) string {
	return envHome("COPILOT_HOME", filepath.Join(h, ".copilot"))
}

func kimiHome(h string) string {
	return envHome("KIMI_CODE_HOME", filepath.Join(h, ".kimi-code"))
}

func sharedInstructionsPath(h string) string {
	return filepath.Join(h, ".config/english-tutor/instructions.md")
}

// --- filesystem helpers (pure; callers wrap with actx.do for dry-run) ---

func managedFile(path, body string) error {
	old, err := os.ReadFile(path)
	if err == nil && !strings.Contains(string(old), managedMarker) {
		return fmt.Errorf("refusing to overwrite %s", path)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return write(path, []byte(body+"\n<!-- "+managedMarker+" -->\n"), 0644)
}

func removeManagedFile(path string) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !strings.Contains(string(b), managedMarker) {
		return nil // not ours; leave it alone
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	_ = os.Remove(filepath.Dir(path)) // remove skill dir if now empty
	return nil
}

func dominantEOL(text string) string {
	if strings.Contains(text, "\r\n") {
		return "\r\n"
	}
	return "\n"
}

func trimRightEOL(s, eol string) string {
	for strings.HasSuffix(s, eol) {
		s = strings.TrimSuffix(s, eol)
	}
	return s
}

func trimLeftEOL(s, eol string) string {
	for strings.HasPrefix(s, eol) {
		s = strings.TrimPrefix(s, eol)
	}
	return s
}

func upsertBlock(path, body string) error {
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	text := string(old)
	eol := dominantEOL(text)
	block := blockStart + eol + strings.ReplaceAll(strings.TrimSpace(body), "\n", eol) + eol + blockEnd
	if i := strings.Index(text, blockStart); i >= 0 {
		j := strings.Index(text[i:], blockEnd)
		if j < 0 {
			return errors.New("incomplete existing tutor block in " + path)
		}
		text = text[:i] + block + text[i+j+len(blockEnd):]
	} else {
		text = trimRightEOL(text, eol) + eol + eol + block + eol
	}
	return write(path, []byte(text), 0644)
}

func removeBlock(path string) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	text := string(b)
	eol := dominantEOL(text)
	i := strings.Index(text, blockStart)
	if i < 0 {
		return nil
	}
	j := strings.Index(text[i:], blockEnd)
	if j < 0 {
		return errors.New("incomplete existing tutor block in " + path)
	}
	before, after := text[:i], text[i+j+len(blockEnd):]
	// Mend only the junction where the block was; the rest of the file
	// (including intentional blank lines elsewhere) stays untouched.
	blankSep := strings.HasSuffix(before, eol+eol) || strings.HasPrefix(after, eol+eol)
	beforeT := trimRightEOL(before, eol)
	afterT := trimLeftEOL(after, eol)
	var joined string
	switch {
	case beforeT == "" && afterT == "":
		joined = ""
	case beforeT == "":
		joined = afterT
	case afterT == "":
		joined = beforeT + eol
	case blankSep:
		joined = beforeT + eol + eol + afterT
	default:
		joined = beforeT + eol + afterT
	}
	if strings.TrimSpace(joined) == "" {
		return os.Remove(path)
	}
	return write(path, []byte(joined), 0644)
}

func skillPath(root string) string { return filepath.Join(root, "english-tutor", "SKILL.md") }

// tutorSkillBody is the always-on instructions packaged as a skill, for
// agents whose only global mechanism is skills (the management skill alone
// would never trigger corrections in those hosts).
func tutorSkillBody() string {
	return "---\nname: english-tutor\ndescription: Briefly correct meaningful English errors in the user's prose while completing their request. Always use when the user writes English prose.\n---\n\n" + strings.TrimSpace(instructions) + "\n"
}

func installHooks(path, bin string) error {
	return updateJSON(path, func(m map[string]any) error {
		hooks, ok := m["hooks"].(map[string]any)
		if !ok {
			if m["hooks"] != nil {
				return errors.New("invalid hooks")
			}
			hooks = map[string]any{}
			m["hooks"] = hooks
		}
		for _, event := range []string{"SessionStart", "UserPromptSubmit"} {
			mode := "prompt"
			if event == "SessionStart" {
				mode = "session"
			}
			existing, ok := hooks[event].([]any)
			if !ok && hooks[event] != nil {
				return errors.New("invalid hook list")
			}
			groups := filterTutorHooks(existing)
			group := map[string]any{"hooks": []any{map[string]any{"type": "command", "command": fmt.Sprintf("%q hook %s", bin, mode)}}}
			if event == "SessionStart" {
				group["matcher"] = "startup"
			}
			hooks[event] = append(groups, group)
		}
		return nil
	})
}

func removeHooks(path string) error {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return updateJSON(path, func(m map[string]any) error {
		hooks, ok := m["hooks"].(map[string]any)
		if !ok {
			return nil
		}
		for _, event := range []string{"SessionStart", "UserPromptSubmit"} {
			existing, ok := hooks[event].([]any)
			if !ok {
				continue
			}
			groups := filterTutorHooks(existing)
			if len(groups) == 0 {
				delete(hooks, event)
			} else {
				hooks[event] = groups
			}
		}
		if len(hooks) == 0 {
			delete(m, "hooks")
		}
		return nil
	})
}

// filterTutorHooks drops hook groups (or entries within them) that belong
// to english-tutor, including legacy Python-hook entries.
func filterTutorHooks(existing []any) []any {
	groups := []any{}
	for _, g := range existing {
		group, ok := g.(map[string]any)
		if !ok {
			groups = append(groups, g)
			continue
		}
		hs, ok := group["hooks"].([]any)
		if !ok {
			groups = append(groups, g)
			continue
		}
		kept := []any{}
		for _, item := range hs {
			v, ok := item.(map[string]any)
			if !ok {
				kept = append(kept, item)
				continue
			}
			cmd, _ := v["command"].(string)
			if strings.Contains(cmd, "english-tutor/hooks/tutor.py") || strings.Contains(cmd, "english-tutor\" hook ") {
				continue
			}
			kept = append(kept, item)
		}
		if len(kept) > 0 {
			group["hooks"] = kept
			groups = append(groups, group)
		}
	}
	return groups
}

func jsonListAdd(path, key, value string) error {
	return updateJSON(path, func(m map[string]any) error {
		list, ok := m[key].([]any)
		if !ok && m[key] != nil {
			return errors.New("invalid " + key)
		}
		for _, v := range list {
			if v == value {
				m[key] = list
				return nil
			}
		}
		m[key] = append(list, value)
		return nil
	})
}

func jsonListRemove(path, key, value string) error {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return updateJSON(path, func(m map[string]any) error {
		list, ok := m[key].([]any)
		if !ok {
			return nil
		}
		kept := []any{}
		for _, v := range list {
			if v != value {
				kept = append(kept, v)
			}
		}
		if len(kept) == 0 {
			delete(m, key)
		} else {
			m[key] = kept
		}
		return nil
	})
}

// --- Aider: ensure the shared instructions file is in `read:` ---

// quoteYAML quotes a scalar when plain YAML would misread it (flow
// indicators, comments, whitespace, or a leading indicator character).
func quoteYAML(s string) string {
	if strings.ContainsAny(s, " \t#[]{},:") || strings.HasPrefix(s, "-?:|>*&!%@`\"'") {
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	}
	return s
}

// unquoteYAMLToken returns the string value of a YAML scalar token
// (plain, single-quoted, or double-quoted).
func unquoteYAMLToken(tok string) string {
	tok = strings.TrimSpace(tok)
	if len(tok) >= 2 && tok[0] == '\'' && tok[len(tok)-1] == '\'' {
		return strings.ReplaceAll(tok[1:len(tok)-1], "''", "'")
	}
	if len(tok) >= 2 && tok[0] == '"' && tok[len(tok)-1] == '"' {
		var sb strings.Builder
		for i := 1; i < len(tok)-1; i++ {
			if tok[i] == '\\' && i+1 < len(tok)-1 {
				i++
				switch tok[i] {
				case 'n':
					sb.WriteByte('\n')
				case 't':
					sb.WriteByte('\t')
				default:
					sb.WriteByte(tok[i])
				}
				continue
			}
			sb.WriteByte(tok[i])
		}
		return sb.String()
	}
	return tok
}

// splitFlowList splits the inside of a YAML flow list on commas that are
// not inside quotes, preserving each item's original token text.
func splitFlowList(inner string) []string {
	var out []string
	var cur strings.Builder
	inS, inD := false, false
	flush := func() {
		t := strings.TrimSpace(cur.String())
		if t != "" {
			out = append(out, t)
		}
		cur.Reset()
	}
	for i := 0; i < len(inner); i++ {
		ch := inner[i]
		switch {
		case inS:
			cur.WriteByte(ch)
			if ch == '\'' {
				if i+1 < len(inner) && inner[i+1] == '\'' {
					cur.WriteByte('\'')
					i++
				} else {
					inS = false
				}
			}
		case inD:
			cur.WriteByte(ch)
			if ch == '\\' && i+1 < len(inner) {
				cur.WriteByte(inner[i+1])
				i++
			} else if ch == '"' {
				inD = false
			}
		case ch == '\'':
			inS = true
			cur.WriteByte(ch)
		case ch == '"':
			inD = true
			cur.WriteByte(ch)
		case ch == ',':
			flush()
		default:
			cur.WriteByte(ch)
		}
	}
	flush()
	return out
}

// splitYAMLComment splits "value # comment" at the first comment marker
// outside quotes. The returned comment includes its leading '#'.
func splitYAMLComment(s string) (string, string) {
	inS, inD := false, false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case inS:
			if ch == '\'' {
				inS = false
			}
		case inD:
			if ch == '\\' {
				i++
			} else if ch == '"' {
				inD = false
			}
		case ch == '\'':
			inS = true
		case ch == '"':
			inD = true
		case ch == '#' && i > 0 && (s[i-1] == ' ' || s[i-1] == '\t'):
			return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i:])
		}
	}
	return strings.TrimSpace(s), ""
}

// readEntries returns the unquoted values of the top-level `read:` key.
func readEntries(lines []string) []string {
	var out []string
	for i, ln := range lines {
		if !strings.HasPrefix(ln, "read:") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(ln, "read:"))
		if strings.HasPrefix(rest, "#") {
			rest = "" // `read: # comment` followed by block items
		}
		switch {
		case rest == "":
			for j := i + 1; j < len(lines); j++ {
				t := strings.TrimSpace(lines[j])
				if strings.HasPrefix(t, "- ") {
					v, _ := splitYAMLComment(strings.TrimSpace(t[2:]))
					out = append(out, unquoteYAMLToken(v))
				} else if t != "" {
					break
				}
			}
		case strings.HasPrefix(rest, "["):
			v, _ := splitYAMLComment(rest)
			if strings.HasSuffix(v, "]") {
				for _, tok := range splitFlowList(v[1 : len(v)-1]) {
					out = append(out, unquoteYAMLToken(tok))
				}
			}
		default:
			v, _ := splitYAMLComment(rest)
			out = append(out, unquoteYAMLToken(v))
		}
		break // only the first top-level read: key counts
	}
	return out
}

func aiderReadAdd(confPath, instrPath string) error {
	b, err := os.ReadFile(confPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	text := string(b)
	lines := strings.Split(text, "\n")
	for _, v := range readEntries(lines) {
		if v == instrPath {
			return nil
		}
	}
	for i, ln := range lines {
		if !strings.HasPrefix(ln, "read:") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(ln, "read:"))
		if strings.HasPrefix(rest, "#") {
			rest = ""
		}
		switch {
		case rest == "":
			// Block list following the key; append an item after the last one.
			j := i + 1
			indent := "  "
			for ; j < len(lines); j++ {
				t := strings.TrimSpace(lines[j])
				if strings.HasPrefix(t, "- ") || t == "-" {
					indent = lines[j][:len(lines[j])-len(strings.TrimLeft(lines[j], " \t"))]
				} else {
					break
				}
			}
			lines = append(lines, "")
			copy(lines[j+1:], lines[j:])
			lines[j] = indent + "- " + quoteYAML(instrPath)
			return write(confPath, []byte(strings.Join(lines, "\n")), 0644)
		case strings.HasPrefix(rest, "["):
			val, comment := splitYAMLComment(rest)
			if !strings.HasSuffix(val, "]") {
				return fmt.Errorf("%s: cannot parse `read:` flow list on line %d", confPath, i+1)
			}
			items := splitFlowList(val[1 : len(val)-1])
			items = append(items, quoteYAML(instrPath))
			lines[i] = "read: [" + strings.Join(items, ", ") + "]"
			if comment != "" {
				lines[i] += " " + comment
			}
			return write(confPath, []byte(strings.Join(lines, "\n")), 0644)
		default:
			// Single scalar value: convert to a block list keeping the
			// user's existing entry (and trailing comment) intact.
			val, comment := splitYAMLComment(rest)
			out := make([]string, 0, len(lines)+2)
			out = append(out, lines[:i]...)
			key := "read:"
			if comment != "" {
				key += " " + comment
			}
			out = append(out, key, "  - "+val, "  - "+quoteYAML(instrPath))
			out = append(out, lines[i+1:]...)
			return write(confPath, []byte(strings.Join(out, "\n")), 0644)
		}
	}
	text = strings.TrimRight(text, "\n")
	if text != "" {
		text += "\n"
	}
	text += "# " + managedMarker + "\nread: " + quoteYAML(instrPath) + "\n"
	return write(confPath, []byte(text), 0644)
}

func aiderReadRemove(confPath, instrPath string) error {
	b, err := os.ReadFile(confPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
	out := []string{}
	changed := false
	for i := 0; i < len(lines); i++ {
		ln := lines[i]
		// Standalone entry we added ourselves, with its marker comment.
		if strings.Contains(ln, managedMarker) && i+1 < len(lines) &&
			strings.HasPrefix(strings.TrimSpace(lines[i+1]), "read:") &&
			len(readEntries([]string{strings.TrimSpace(lines[i+1])})) == 1 &&
			readEntries([]string{strings.TrimSpace(lines[i+1])})[0] == instrPath {
			i++
			changed = true
			continue
		}
		if !strings.HasPrefix(ln, "read:") {
			out = append(out, ln)
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(ln, "read:"))
		if strings.HasPrefix(rest, "#") {
			rest = ""
		}
		switch {
		case rest == "":
			// Block list: collect items, drop exact matches, and drop
			// the key entirely if the list becomes empty.
			j := i + 1
			var kept []string
			removed := false
			for ; j < len(lines); j++ {
				t := strings.TrimSpace(lines[j])
				if strings.HasPrefix(t, "- ") || t == "-" {
					v, _ := splitYAMLComment(strings.TrimSpace(strings.TrimPrefix(t, "-")))
					if unquoteYAMLToken(v) == instrPath {
						removed = true
						continue
					}
					kept = append(kept, lines[j])
				} else {
					break
				}
			}
			if !removed {
				out = append(out, lines[i:j]...)
			} else {
				changed = true
				if len(kept) > 0 {
					out = append(out, ln)
					out = append(out, kept...)
				}
			}
			i = j - 1
		case strings.HasPrefix(rest, "["):
			val, comment := splitYAMLComment(rest)
			if !strings.HasSuffix(val, "]") {
				out = append(out, ln)
				continue
			}
			items := splitFlowList(val[1 : len(val)-1])
			kept := items[:0]
			removed := false
			for _, tok := range items {
				if unquoteYAMLToken(tok) == instrPath {
					removed = true
					continue
				}
				kept = append(kept, tok)
			}
			if !removed {
				out = append(out, ln)
			} else {
				changed = true
				if len(kept) > 0 {
					nl := "read: [" + strings.Join(kept, ", ") + "]"
					if comment != "" {
						nl += " " + comment
					}
					out = append(out, nl)
				}
			}
		default:
			val, _ := splitYAMLComment(rest)
			if unquoteYAMLToken(val) == instrPath {
				changed = true
				continue // drop our standalone `read: <path>` line
			}
			out = append(out, ln)
		}
	}
	if !changed {
		return nil
	}
	text := strings.Join(out, "\n")
	if strings.TrimSpace(text) == "" {
		return os.Remove(confPath)
	}
	return write(confPath, []byte(text), 0644)
}

// --- OpenCode ---

// opencodeInstall wires the always-on instructions. When the user already
// has a parseable opencode.json we register the shared instructions file
// there. When their config is opencode.jsonc (JSON with comments, which we
// must not rewrite as plain JSON) we instead use the documented global
// AGENTS.md, leaving the jsonc untouched. A fresh install gets a minimal
// opencode.json. Either way a /english-tutor command and a skill are added.
func opencodeInstall(c *actx) error {
	h := c.home
	jsonPath := filepath.Join(h, ".config/opencode/opencode.json")
	jsoncPath := filepath.Join(h, ".config/opencode/opencode.jsonc")
	agentsMD := filepath.Join(h, ".config/opencode/AGENTS.md")
	shared := sharedInstructionsPath(h)
	if err := c.do("opencode: write /english-tutor command", func() error {
		return managedFile(filepath.Join(h, ".config/opencode/commands/english-tutor.md"), command)
	}); err != nil {
		return err
	}
	if err := c.do("opencode: install skill", func() error {
		return managedFile(skillPath(filepath.Join(h, ".config/opencode/skills")), skill)
	}); err != nil {
		return err
	}
	if err := c.do("opencode: write shared instructions", func() error {
		return write(shared, []byte(instructions), 0644)
	}); err != nil {
		return err
	}
	_, jsonErr := os.Stat(jsonPath)
	_, jsoncErr := os.Stat(jsoncPath)
	switch {
	case jsonErr == nil:
		if err := c.do("opencode: register instructions in opencode.json", func() error {
			return jsonListAdd(jsonPath, "instructions", shared)
		}); err != nil {
			return err
		}
		// Avoid loading the tutor twice if an earlier version of this
		// installer left an AGENTS.md block behind.
		return c.do("opencode: remove duplicate AGENTS.md block", func() error {
			return removeBlock(agentsMD)
		})
	case jsoncErr == nil:
		return c.do("opencode: add instructions block to ~/.config/opencode/AGENTS.md (jsonc config left untouched)", func() error {
			return upsertBlock(agentsMD, instructions)
		})
	default:
		return c.do("opencode: create opencode.json with instructions", func() error {
			return jsonListAdd(jsonPath, "instructions", shared)
		})
	}
}

func opencodeUninstall(c *actx) error {
	h := c.home
	shared := sharedInstructionsPath(h)
	steps := []struct {
		desc string
		fn   func() error
	}{
		{"opencode: remove /english-tutor command", func() error {
			return removeManagedFile(filepath.Join(h, ".config/opencode/commands/english-tutor.md"))
		}},
		{"opencode: remove skill", func() error {
			return removeManagedFile(skillPath(filepath.Join(h, ".config/opencode/skills")))
		}},
		{"opencode: unregister instructions from opencode.json", func() error {
			return jsonListRemove(filepath.Join(h, ".config/opencode/opencode.json"), "instructions", shared)
		}},
		{"opencode: remove AGENTS.md block", func() error {
			return removeBlock(filepath.Join(h, ".config/opencode/AGENTS.md"))
		}},
	}
	for _, s := range steps {
		if err := c.do(s.desc, s.fn); err != nil {
			return err
		}
	}
	return nil
}

// --- agent registry ---

var agents = []*agent{
	{
		ID: "claude", Name: "Claude Code", Binaries: []string{"claude"},
		detectDirs: []string{".claude"},
		probes:     []string{".claude/settings.json", ".claude/skills/english-tutor/SKILL.md"},
		aliases:    []string{"claude-code"},
		install: func(c *actx) error {
			if err := c.do("claude: install skill", func() error {
				return managedFile(skillPath(filepath.Join(c.home, ".claude/skills")), skill)
			}); err != nil {
				return err
			}
			return c.do("claude: add hooks to ~/.claude/settings.json", func() error {
				return installHooks(filepath.Join(c.home, ".claude/settings.json"), c.bin)
			})
		},
		uninstall: func(c *actx) error {
			if err := c.do("claude: remove skill", func() error {
				return removeManagedFile(skillPath(filepath.Join(c.home, ".claude/skills")))
			}); err != nil {
				return err
			}
			return c.do("claude: remove hooks from ~/.claude/settings.json", func() error {
				return removeHooks(filepath.Join(c.home, ".claude/settings.json"))
			})
		},
	},
	{
		ID: "codex", Name: "Codex", Binaries: []string{"codex"},
		detectDirs: []string{".codex"},
		probes:     []string{".codex/hooks.json", ".agents/skills/english-tutor/SKILL.md"},
		install: func(c *actx) error {
			if err := c.do("codex: install skill to ~/.agents/skills", func() error {
				return managedFile(skillPath(filepath.Join(c.home, ".agents/skills")), skill)
			}); err != nil {
				return err
			}
			return c.do("codex: add hooks to ~/.codex/hooks.json", func() error {
				return installHooks(filepath.Join(c.home, ".codex/hooks.json"), c.bin)
			})
		},
		uninstall: func(c *actx) error {
			if err := c.do("codex: remove skill from ~/.agents/skills", func() error {
				return removeManagedFile(skillPath(filepath.Join(c.home, ".agents/skills")))
			}); err != nil {
				return err
			}
			return c.do("codex: remove hooks from ~/.codex/hooks.json", func() error {
				return removeHooks(filepath.Join(c.home, ".codex/hooks.json"))
			})
		},
	},
	{
		ID: "opencode", Name: "OpenCode", Binaries: []string{"opencode"},
		detectDirs: []string{".config/opencode"},
		probes: []string{
			".config/opencode/opencode.json",
			".config/opencode/AGENTS.md",
			".config/opencode/commands/english-tutor.md",
			".config/opencode/skills/english-tutor/SKILL.md",
		},
		install:   opencodeInstall,
		uninstall: opencodeUninstall,
	},
	{
		ID: "gemini", Name: "Gemini CLI / Antigravity", Binaries: []string{"gemini", "agy"},
		detectDirs: []string{".gemini"},
		probes:     []string{".gemini/GEMINI.md", ".gemini/config/skills/english-tutor/SKILL.md"},
		aliases:    []string{"antigravity", "google-gemini", "agy"},
		install: func(c *actx) error {
			if err := c.do("gemini: add instructions block to ~/.gemini/GEMINI.md", func() error {
				return upsertBlock(filepath.Join(c.home, ".gemini/GEMINI.md"), instructions)
			}); err != nil {
				return err
			}
			return c.do("gemini: install skill", func() error {
				return managedFile(skillPath(filepath.Join(c.home, ".gemini/config/skills")), skill)
			})
		},
		uninstall: func(c *actx) error {
			if err := c.do("gemini: remove instructions block", func() error {
				return removeBlock(filepath.Join(c.home, ".gemini/GEMINI.md"))
			}); err != nil {
				return err
			}
			return c.do("gemini: remove skill", func() error {
				return removeManagedFile(skillPath(filepath.Join(c.home, ".gemini/config/skills")))
			})
		},
	},
	{
		ID: "cursor", Name: "Cursor", Binaries: []string{"cursor", "cursor-agent"},
		detectDirs: []string{".cursor"},
		probes:     []string{".cursor/skills/english-tutor/SKILL.md"},
		install: func(c *actx) error {
			return c.do("cursor: install tutor skill to ~/.cursor/skills", func() error {
				return managedFile(skillPath(filepath.Join(c.home, ".cursor/skills")), tutorSkillBody())
			})
		},
		uninstall: func(c *actx) error {
			return c.do("cursor: remove tutor skill", func() error {
				return removeManagedFile(skillPath(filepath.Join(c.home, ".cursor/skills")))
			})
		},
	},
	copilotAgent(),
	qwenAgent(),
	kimiAgent(),
	{
		ID: "amp", Name: "Amp", Binaries: []string{"amp"},
		detectDirs: []string{".config/amp"},
		probes:     []string{".config/amp/AGENTS.md"},
		install: func(c *actx) error {
			return c.do("amp: add instructions block to ~/.config/amp/AGENTS.md", func() error {
				return upsertBlock(filepath.Join(c.home, ".config/amp/AGENTS.md"), instructions)
			})
		},
		uninstall: func(c *actx) error {
			return c.do("amp: remove instructions block", func() error {
				return removeBlock(filepath.Join(c.home, ".config/amp/AGENTS.md"))
			})
		},
	},
	aiderAgent(),
	{
		ID: "windsurf", Name: "Windsurf", Binaries: []string{"windsurf"},
		detectDirs: []string{".codeium/windsurf", ".windsurf"},
		probes:     []string{".codeium/windsurf/memories/global_rules.md"},
		install: func(c *actx) error {
			return c.do("windsurf: add instructions block to global rules", func() error {
				return upsertBlock(filepath.Join(c.home, ".codeium/windsurf/memories/global_rules.md"), instructions)
			})
		},
		uninstall: func(c *actx) error {
			return c.do("windsurf: remove instructions block", func() error {
				return removeBlock(filepath.Join(c.home, ".codeium/windsurf/memories/global_rules.md"))
			})
		},
	},
	{
		ID: "continue", Name: "Continue", Binaries: nil,
		detectDirs: []string{".continue"},
		probes:     []string{".continue/rules/english-tutor.md"},
		install: func(c *actx) error {
			return c.do("continue: install rule to ~/.continue/rules", func() error {
				return managedFile(filepath.Join(c.home, ".continue/rules/english-tutor.md"), instructions)
			})
		},
		uninstall: func(c *actx) error {
			return c.do("continue: remove rule", func() error {
				return removeManagedFile(filepath.Join(c.home, ".continue/rules/english-tutor.md"))
			})
		},
	},
	{
		ID: "crush", Name: "Crush", Binaries: []string{"crush"},
		detectDirs: []string{".config/crush"},
		probes:     []string{".config/crush/CRUSH.md"},
		install: func(c *actx) error {
			return c.do("crush: add instructions block to ~/.config/crush/CRUSH.md", func() error {
				return upsertBlock(filepath.Join(c.home, ".config/crush/CRUSH.md"), instructions)
			})
		},
		uninstall: func(c *actx) error {
			return c.do("crush: remove instructions block", func() error {
				return removeBlock(filepath.Join(c.home, ".config/crush/CRUSH.md"))
			})
		},
	},
}

func copilotAgent() *agent {
	return &agent{
		ID: "copilot", Name: "GitHub Copilot CLI", Binaries: []string{"copilot"},
		aliases: []string{"github-copilot"},
		detectDir: func(h string) []string {
			d := copilotHome(h)
			if !filepath.IsAbs(d) {
				return []string{d}
			}
			if rel, err := filepath.Rel(h, d); err == nil && !strings.HasPrefix(rel, "..") {
				return []string{rel}
			}
			return []string{".copilot"}
		},
		probePaths: func(h string) []string {
			return []string{filepath.Join(copilotHome(h), "copilot-instructions.md")}
		},
		install: func(c *actx) error {
			p := filepath.Join(copilotHome(c.home), "copilot-instructions.md")
			return c.do("copilot: add instructions block to "+p, func() error {
				return upsertBlock(p, instructions)
			})
		},
		uninstall: func(c *actx) error {
			p := filepath.Join(copilotHome(c.home), "copilot-instructions.md")
			return c.do("copilot: remove instructions block from "+p, func() error {
				return removeBlock(p)
			})
		},
	}
}

func qwenAgent() *agent {
	return &agent{
		ID: "qwen", Name: "Qwen Code", Binaries: []string{"qwen"},
		detectDirs: []string{".qwen"},
		probes:     []string{".qwen/QWEN.md"},
		install: func(c *actx) error {
			return c.do("qwen: add instructions block to ~/.qwen/QWEN.md", func() error {
				return upsertBlock(filepath.Join(c.home, ".qwen/QWEN.md"), instructions)
			})
		},
		uninstall: func(c *actx) error {
			return c.do("qwen: remove instructions block", func() error {
				return removeBlock(filepath.Join(c.home, ".qwen/QWEN.md"))
			})
		},
	}
}

func kimiAgent() *agent {
	return &agent{
		ID: "kimi", Name: "Kimi Code", Binaries: []string{"kimi"},
		aliases: []string{"kimi-code"},
		detectDir: func(h string) []string {
			d := kimiHome(h)
			if rel, err := filepath.Rel(h, d); err == nil && !strings.HasPrefix(rel, "..") {
				return []string{rel}
			}
			return []string{".kimi-code"}
		},
		probePaths: func(h string) []string {
			return []string{filepath.Join(kimiHome(h), "AGENTS.md")}
		},
		install: func(c *actx) error {
			p := filepath.Join(kimiHome(c.home), "AGENTS.md")
			return c.do("kimi: add instructions block to "+p, func() error {
				return upsertBlock(p, instructions)
			})
		},
		uninstall: func(c *actx) error {
			p := filepath.Join(kimiHome(c.home), "AGENTS.md")
			return c.do("kimi: remove instructions block from "+p, func() error {
				return removeBlock(p)
			})
		},
	}
}

func aiderAgent() *agent {
	conf := func(h string) string { return filepath.Join(h, ".aider.conf.yml") }
	return &agent{
		ID: "aider", Name: "Aider", Binaries: []string{"aider"},
		detectDirs: []string{".aider.conf.yml"},
		probes:     []string{".aider.conf.yml"},
		install: func(c *actx) error {
			shared := sharedInstructionsPath(c.home)
			if err := c.do("aider: write shared instructions", func() error {
				return write(shared, []byte(instructions), 0644)
			}); err != nil {
				return err
			}
			return c.do("aider: add instructions to `read:` in ~/.aider.conf.yml", func() error {
				return aiderReadAdd(conf(c.home), shared)
			})
		},
		uninstall: func(c *actx) error {
			return c.do("aider: remove instructions from `read:` in ~/.aider.conf.yml", func() error {
				return aiderReadRemove(conf(c.home), sharedInstructionsPath(c.home))
			})
		},
	}
}

// needsSharedInstructions reports whether any of the agents still keeps
// using the shared instructions file after the given selection change.
func needsSharedInstructions(ids map[string]bool) bool {
	return ids["aider"] || ids["opencode"]
}
