#!/usr/bin/env python3
"""Install the tutor into user configuration without replacing other entries."""
import json
import shutil
from pathlib import Path

home = Path.home()
source = Path(__file__).resolve().parent
target = home / ".config" / "english-tutor"
target.mkdir(parents=True, exist_ok=True)
for name in ("instructions.md", "hooks/tutor.py", "tutorctl.py"):
    destination = target / name
    destination.parent.mkdir(parents=True, exist_ok=True)
    shutil.copy2(source / name, destination)

def update_json(path, edit):
    path.parent.mkdir(parents=True, exist_ok=True)
    data = json.loads(path.read_text()) if path.exists() else {}
    edit(data)
    path.write_text(json.dumps(data, indent=2, ensure_ascii=False) + "\n")

def install_hooks(data):
    hooks = data.setdefault("hooks", {})
    for event, mode in (("SessionStart", "session"), ("UserPromptSubmit", "prompt")):
        command = 'python3 "' + str(target / "hooks/tutor.py") + '" ' + mode
        groups = hooks.setdefault(event, [])
        if not any(h.get("command") == command for group in groups for h in group.get("hooks", [])):
            group = {"hooks": [{"type": "command", "command": command}]}
            if event == "SessionStart":
                group["matcher"] = "startup"
            groups.append(group)

update_json(home / ".claude/settings.json", install_hooks)
update_json(home / ".codex/hooks.json", install_hooks)

def install_opencode(data):
    instructions = data.setdefault("instructions", [])
    path = str(target / "instructions.md")
    if path not in instructions:
        instructions.append(path)

update_json(home / ".config/opencode/opencode.json", install_opencode)

agy = home / ".gemini" / "GEMINI.md"
agy.parent.mkdir(parents=True, exist_ok=True)
start, end = "<!-- english-tutor:start -->", "<!-- english-tutor:end -->"
current = agy.read_text() if agy.exists() else ""
block = start + "\n" + (target / "instructions.md").read_text().strip() + "\n" + end
if start in current and end in current:
    before, rest = current.split(start, 1)
    _, after = rest.split(end, 1)
    current = before + block + after
else:
    current = current.rstrip() + ("\n\n" if current.strip() else "") + block + "\n"
agy.write_text(current)
print("Installed global configurations for Claude Code, Codex, OpenCode, and Antigravity.")
