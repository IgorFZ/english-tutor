package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type selOpts struct {
	explicit []string
	all      bool
	list     bool
	dryRun   bool
	yes      bool
}

func parseSelOpts(args []string, usage string) (selOpts, error) {
	var o selOpts
	seen := map[string]bool{}
	add := func(id string) error {
		a := agentByID(id)
		if a == nil {
			ids := make([]string, len(agents))
			for i, x := range agents {
				ids[i] = x.ID
			}
			return fmt.Errorf("unknown agent %q (known: %s)", id, strings.Join(ids, ", "))
		}
		if !seen[a.ID] {
			seen[a.ID] = true
			o.explicit = append(o.explicit, a.ID)
		}
		return nil
	}
	addList := func(s string) error {
		for _, id := range strings.Split(s, ",") {
			if strings.TrimSpace(id) == "" {
				continue
			}
			if err := add(id); err != nil {
				return err
			}
		}
		return nil
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--all":
			o.all = true
		case arg == "--list":
			o.list = true
		case arg == "--dry-run":
			o.dryRun = true
		case arg == "-y" || arg == "--yes":
			o.yes = true
		case arg == "--agent" || arg == "--agents":
			if i+1 >= len(args) {
				return o, fmt.Errorf("%s requires a value", arg)
			}
			i++
			if err := addList(args[i]); err != nil {
				return o, err
			}
		case strings.HasPrefix(arg, "--agent="):
			if err := addList(strings.TrimPrefix(arg, "--agent=")); err != nil {
				return o, err
			}
		case strings.HasPrefix(arg, "--agents="):
			if err := addList(strings.TrimPrefix(arg, "--agents=")); err != nil {
				return o, err
			}
		case strings.HasPrefix(arg, "--"):
			return o, fmt.Errorf("unknown option %q\nusage: %s", arg, usage)
		default:
			if err := add(arg); err != nil {
				return o, err
			}
		}
	}
	if o.all && len(o.explicit) > 0 {
		return o, errors.New("--all cannot be combined with --agent")
	}
	if o.list && (o.all || len(o.explicit) > 0) {
		return o, errors.New("--list cannot be combined with --agent/--all")
	}
	return o, nil
}

type installState struct {
	Agents  []string `json:"agents"`
	Bin     string   `json:"binary,omitempty"`
	Updated string   `json:"updated_at,omitempty"`
}

func loadState() (installState, error) {
	var st installState
	path := filepath.Join(dataDir(), "installed.json")
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(b, &st); err != nil {
		// A corrupt state file must not brick install/uninstall: keep
		// it aside for inspection and start from an empty state.
		_ = os.Rename(path, path+".corrupt")
		fmt.Fprintf(os.Stderr, "english-tutor: ignoring corrupt %s (saved as %s.corrupt): %v\n", path, path, err)
		return installState{}, nil
	}
	return st, nil
}

func saveState(st installState) error {
	if err := os.MkdirAll(dataDir(), 0700); err != nil {
		return err
	}
	sort.Strings(st.Agents)
	st.Updated = time.Now().UTC().Format(time.RFC3339)
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return write(filepath.Join(dataDir(), "installed.json"), append(b, '\n'), 0600)
}

func stateSet(st installState) map[string]bool {
	m := map[string]bool{}
	for _, id := range st.Agents {
		if a := agentByID(id); a != nil {
			m[a.ID] = true
		}
	}
	return m
}

func isTTY(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func nonInteractive(o selOpts) bool {
	if o.yes {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("ENGLISH_TUTOR_NONINTERACTIVE"))) {
	case "", "0", "false", "off", "no":
		return false
	default:
		return true
	}
}

// preselected returns agents pre-checked in prompts / auto selection:
// detected, already configured, or recorded in the install state.
func preselected(statuses []status, st installState) map[string]bool {
	m := map[string]bool{}
	for _, s := range statuses {
		if s.detected() || s.configured {
			m[s.a.ID] = true
		}
	}
	for id := range stateSet(st) {
		m[id] = true
	}
	return m
}

// promptSelection is a line-based checklist: numbers toggle an agent,
// empty line confirms, "all"/"none" select everything/nothing, "q" aborts.
func promptSelection(statuses []status, pre map[string]bool, r io.Reader, w io.Writer) (map[string]bool, error) {
	sel := map[string]bool{}
	for id, v := range pre {
		sel[id] = v
	}
	render := func() {
		fmt.Fprintln(w, "Coding agents (number toggles, Enter confirms, q quits):")
		for i, s := range statuses {
			mark := " "
			if sel[s.a.ID] {
				mark = "x"
			}
			note := ""
			switch {
			case s.configured:
				note = "configured"
			case s.binary != "":
				note = "found: " + s.binary
			case s.configDir:
				note = "config found"
			default:
				note = "not detected"
			}
			fmt.Fprintf(w, "  %2d. [%s] %-28s %s\n", i+1, mark, s.a.Name+" ("+s.a.ID+")", note)
		}
	}
	render()
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "":
			return sel, nil
		case line == "q" || line == "quit":
			return nil, errors.New("cancelled")
		case line == "all":
			for _, s := range statuses {
				sel[s.a.ID] = true
			}
		case line == "none":
			for _, s := range statuses {
				sel[s.a.ID] = false
			}
		default:
			ok := true
			for _, part := range strings.FieldsFunc(line, func(r rune) bool { return r == ',' || r == ' ' }) {
				n, err := strconv.Atoi(part)
				if err != nil || n < 1 || n > len(statuses) {
					ok = false
					break
				}
				id := statuses[n-1].a.ID
				sel[id] = !sel[id]
			}
			if !ok {
				fmt.Fprintln(w, "Please enter agent numbers, 'all', 'none', or press Enter.")
				continue
			}
		}
		render()
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return sel, nil
}

func resolveSelection(statuses []status, st installState, o selOpts, forUninstall bool) ([]*agent, bool, error) {
	// returns selected agents and whether the install fallback (all
	// agents, because nothing was detected/configured/recorded) applied.
	pick := func(m map[string]bool) []*agent {
		var out []*agent
		for _, a := range agents {
			if m[a.ID] {
				out = append(out, a)
			}
		}
		return out
	}
	if len(o.explicit) > 0 {
		m := map[string]bool{}
		for _, id := range o.explicit {
			m[id] = true
		}
		return pick(m), false, nil
	}
	if o.all {
		return agents, false, nil
	}
	pre := preselected(statuses, st)
	if !forUninstall && !nonInteractive(o) && isTTY(os.Stdin) {
		sel, err := promptSelection(statuses, pre, os.Stdin, os.Stdout)
		if err != nil {
			return nil, false, err
		}
		return pick(sel), false, nil
	}
	if forUninstall && !nonInteractive(o) && isTTY(os.Stdin) {
		// Default uninstall targets: recorded or still-configured agents.
		m := map[string]bool{}
		for id := range stateSet(st) {
			m[id] = true
		}
		for _, s := range statuses {
			if s.configured {
				m[s.a.ID] = true
			}
		}
		sel, err := promptSelection(statuses, m, os.Stdin, os.Stdout)
		if err != nil {
			return nil, false, err
		}
		return pick(sel), false, nil
	}
	if forUninstall {
		// Non-interactive uninstall targets recorded/configured agents
		// only — a merely detected agent has nothing to remove.
		m := map[string]bool{}
		for id := range stateSet(st) {
			m[id] = true
		}
		for _, s := range statuses {
			if s.configured {
				m[s.a.ID] = true
			}
		}
		if len(m) > 0 {
			return pick(m), false, nil
		}
		return nil, false, errors.New("english-tutor is not installed for any agent (run `english-tutor install` first)")
	}
	if len(pre) > 0 {
		return pick(pre), false, nil
	}
	return agents, true, nil
}

func printAgentList(statuses []status) {
	fmt.Printf("%-26s %-28s %-8s %s\n", "AGENT", "BINARY", "CONFIG", "ENGLISH-TUTOR")
	for _, s := range statuses {
		bin := s.binary
		if bin == "" {
			bin = "-"
		}
		if len(bin) > 28 {
			bin = bin[:27] + "…"
		}
		cfg := "no"
		if s.configDir {
			cfg = "yes"
		}
		conf := "not configured"
		if s.configured {
			conf = "configured"
		}
		fmt.Printf("%-26s %-28s %-8s %s\n", s.a.Name+" ("+s.a.ID+")", bin, cfg, conf)
	}
}

func installBinary(bin string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(executable)
	if err != nil {
		return err
	}
	if err := write(bin+".new", raw, 0755); err != nil {
		return err
	}
	if err := os.Rename(bin+".new", bin); err != nil {
		return err
	}
	return os.Chmod(bin, 0755)
}

const installUsage = "english-tutor install [--agent id,...] [--all] [--list] [--dry-run] [-y] | install <agent>..."

func runInstall(args []string) error {
	o, err := parseSelOpts(args, installUsage)
	if err != nil {
		return err
	}
	h := home()
	statuses := detectAgents(h, nil)
	if o.list {
		printAgentList(statuses)
		return nil
	}
	st, err := loadState()
	if err != nil {
		return err
	}
	selected, fallback, err := resolveSelection(statuses, st, o, false)
	if err != nil {
		return err
	}
	if len(selected) == 0 {
		fmt.Println("No agents selected; nothing installed.")
		return nil
	}
	bin := filepath.Join(h, ".local/bin/english-tutor")
	if !o.dryRun {
		if err := installBinary(bin); err != nil {
			return err
		}
	}
	ctx := &actx{home: h, bin: bin, dryRun: o.dryRun}
	var errs []error
	succeeded := map[string]bool{}
	for _, a := range selected {
		if err := a.install(ctx); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", a.ID, err))
		} else {
			succeeded[a.ID] = true
		}
	}
	if o.dryRun {
		fmt.Println("Dry run — would make these changes:")
		for _, a := range selected {
			fmt.Printf("  %-10s %s\n", a.ID, a.Name)
		}
	} else if len(succeeded) > 0 {
		fmt.Println("Installed English Tutor for:")
		for _, a := range selected {
			if succeeded[a.ID] {
				fmt.Printf("  %-10s %s\n", a.ID, a.Name)
			}
		}
	}
	for _, act := range ctx.actions {
		fmt.Println("  - " + act)
	}
	if len(errs) > 0 && !o.dryRun {
		fmt.Println("Failed:")
		for _, e := range errs {
			fmt.Println("  - " + e.Error())
		}
	}
	if fallback && !o.dryRun && len(succeeded) > 0 {
		fmt.Println("No known coding agent was detected, so integrations were installed for all supported agents. Use `english-tutor install --agent <id>` to limit this.")
	}
	if !o.dryRun {
		// Only agents that actually installed get recorded; a failed
		// agent must not be remembered as installed.
		merged := stateSet(st)
		for id := range succeeded {
			merged[id] = true
		}
		ids := make([]string, 0, len(merged))
		for id := range merged {
			ids = append(ids, id)
		}
		if err := saveState(installState{Agents: ids, Bin: bin}); err != nil {
			errs = append(errs, err)
		}
		if len(succeeded) > 0 {
			fmt.Println("Restart your agents. Codex users: review and trust the hooks with /hooks.")
		}
	}
	if len(errs) > 0 {
		msgs := make([]string, len(errs))
		for i, e := range errs {
			msgs[i] = e.Error()
		}
		return errors.New(strings.Join(msgs, "; "))
	}
	return nil
}

const uninstallUsage = "english-tutor uninstall [--agent id,...] [--all] [--dry-run] [-y] | uninstall <agent>..."

func runUninstall(args []string) error {
	o, err := parseSelOpts(args, uninstallUsage)
	if err != nil {
		return err
	}
	if o.list {
		return errors.New("--list is not supported for uninstall (use `english-tutor agents`)")
	}
	h := home()
	statuses := detectAgents(h, nil)
	st, err := loadState()
	if err != nil {
		return err
	}
	selected, _, err := resolveSelection(statuses, st, o, true)
	if err != nil {
		return err
	}
	if len(selected) == 0 {
		fmt.Println("No agents selected; nothing removed.")
		return nil
	}
	bin := filepath.Join(h, ".local/bin/english-tutor")
	ctx := &actx{home: h, bin: bin, dryRun: o.dryRun}
	var errs []error
	succeeded := map[string]bool{}
	for _, a := range selected {
		if err := a.uninstall(ctx); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", a.ID, err))
		} else {
			succeeded[a.ID] = true
		}
	}
	// Only successfully removed agents leave the state; a failed removal
	// must stay recorded (and keep the binary/shared file alive).
	remaining := stateSet(st)
	// Agents configured on disk but not in state also count as remaining.
	for _, s := range statuses {
		if s.configured {
			remaining[s.a.ID] = true
		}
	}
	for id := range succeeded {
		delete(remaining, id)
	}
	if o.dryRun {
		fmt.Println("Dry run — would remove English Tutor from:")
		for _, a := range selected {
			fmt.Printf("  %-10s %s\n", a.ID, a.Name)
		}
	} else if len(succeeded) > 0 {
		fmt.Println("Removed English Tutor from:")
		for _, a := range selected {
			if succeeded[a.ID] {
				fmt.Printf("  %-10s %s\n", a.ID, a.Name)
			}
		}
	}
	for _, act := range ctx.actions {
		fmt.Println("  - " + act)
	}
	if len(errs) > 0 && !o.dryRun {
		fmt.Println("Failed:")
		for _, e := range errs {
			fmt.Println("  - " + e.Error())
		}
	}
	if !o.dryRun {
		ids := make([]string, 0, len(remaining))
		for id := range remaining {
			ids = append(ids, id)
		}
		if len(ids) == 0 {
			_ = os.Remove(filepath.Join(dataDir(), "installed.json"))
		} else if err := saveState(installState{Agents: ids, Bin: bin}); err != nil {
			errs = append(errs, err)
		}
		if o.all && len(ids) == 0 && len(errs) == 0 {
			_ = os.Remove(bin)
			_ = os.Remove(sharedInstructionsPath(h))
			fmt.Println("Removed the english-tutor binary and shared instructions. Settings and practice history in ~/.english-tutor/ were kept.")
		} else if !needsSharedInstructions(remaining) && len(succeeded) > 0 {
			_ = os.Remove(sharedInstructionsPath(h))
		}
		if len(succeeded) > 0 {
			fmt.Println("Restart your agents to apply the removal.")
		}
	}
	if len(errs) > 0 {
		msgs := make([]string, len(errs))
		for i, e := range errs {
			msgs[i] = e.Error()
		}
		return errors.New(strings.Join(msgs, "; "))
	}
	return nil
}

func runAgents(args []string) error {
	if len(args) > 0 && args[0] != "list" {
		return errors.New("usage: english-tutor agents [list]")
	}
	printAgentList(detectAgents(home(), nil))
	return nil
}

func runDoctor(args []string) error {
	asJSON := false
	for _, a := range args {
		if a == "--json" {
			asJSON = true
		} else {
			return fmt.Errorf("unknown doctor option %q", a)
		}
	}
	statuses := detectAgents(home(), nil)
	if asJSON {
		type row struct {
			ID         string `json:"id"`
			Name       string `json:"name"`
			Binary     string `json:"binary,omitempty"`
			Detected   bool   `json:"detected"`
			Configured bool   `json:"configured"`
		}
		rows := []row{}
		for _, s := range statuses {
			rows = append(rows, row{s.a.ID, s.a.Name, s.binary, s.detected(), s.configured})
		}
		return output(rows)
	}
	for _, s := range statuses {
		switch {
		case s.configured && s.detected():
			fmt.Printf("%s (%s): configured\n", s.a.Name, s.a.ID)
		case s.configured:
			fmt.Printf("%s (%s): configured, but the agent was not detected on this machine\n", s.a.Name, s.a.ID)
		case s.detected():
			where := s.binary
			if where == "" {
				where = "config found"
			}
			fmt.Printf("%s (%s): detected (%s), english-tutor not configured — run: english-tutor install --agent %s\n", s.a.Name, s.a.ID, where, s.a.ID)
		default:
			fmt.Printf("%s (%s): not detected\n", s.a.Name, s.a.ID)
		}
	}
	fmt.Println("Note: detection checks binaries/config files on disk; it does not verify agent runtime behavior. Codex hooks require trust in /hooks.")
	return nil
}
