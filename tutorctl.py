#!/usr/bin/env python3
"""Manage English tutor preferences and its local practice history."""
import argparse
import json
import os
from collections import Counter
from pathlib import Path

HOME = Path.home()
DATA = Path(os.environ.get("ENGLISH_TUTOR_HOME", HOME / ".english-tutor"))
CONFIG = DATA / "preferences.json"
LOG = DATA / "practice.jsonl"
DEFAULTS = {"enabled": True, "logging": True, "mode": "grammar", "explanation_language": "English", "frequency": "each-message"}

def preferences():
    return {**DEFAULTS, **(json.loads(CONFIG.read_text()) if CONFIG.exists() else {})}

def entries():
    if not LOG.exists():
        return []
    result = []
    for line in LOG.read_text(encoding="utf-8").splitlines():
        try:
            item = json.loads(line)
            if isinstance(item, dict):
                result.append(item)
        except json.JSONDecodeError:
            continue
    return result

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="action", required=True)
    sub.add_parser("preferences")
    setting = sub.add_parser("set")
    setting.add_argument("key", choices=DEFAULTS)
    setting.add_argument("value")
    sub.add_parser("review")
    sub.add_parser("export")
    sub.add_parser("doctor")
    args = parser.parse_args()
    if args.action == "set":
        choices = {"enabled": ("true", "false"), "logging": ("true", "false"), "mode": ("grammar", "natural"), "frequency": ("each-message", "occasional")}
        if args.key in choices and args.value not in choices[args.key]:
            parser.error("Invalid value; choose " + ", ".join(choices[args.key]))
        if not args.value.strip() or len(args.value) > 60:
            parser.error("Value must be 1–60 characters")
        data = preferences()
        data[args.key] = args.value == "true" if args.key in ("enabled", "logging") else args.value
        DATA.mkdir(parents=True, exist_ok=True, mode=0o700)
        CONFIG.write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")
        CONFIG.chmod(0o600)
    elif args.action == "preferences":
        print(json.dumps(preferences(), indent=2))
    elif args.action == "export":
        print(json.dumps(entries(), indent=2, ensure_ascii=False))
    elif args.action == "review":
        rows = entries()
        counts = Counter(str(x.get("category", "other")) for x in rows)
        print(f"{len(rows)} corrections recorded.")
        for category, count in counts.most_common(5):
            print(f"- {category}: {count}")
        if rows:
            print("Ask your assistant to review these patterns and suggest a short exercise.")
    else:
        for name, path in (("Claude", HOME / ".claude/settings.json"), ("Codex", HOME / ".codex/hooks.json"), ("OpenCode", HOME / ".config/opencode/opencode.json"), ("Antigravity", HOME / ".gemini/GEMINI.md")):
            contents = path.read_text(encoding="utf-8") if path.exists() else ""
            print(f"{name}: {'configured' if 'english-tutor' in contents else 'not detected'}")
        print("Codex hooks require trust in /hooks. Configuration detection does not verify runtime behavior.")

if __name__ == "__main__":
    main()
