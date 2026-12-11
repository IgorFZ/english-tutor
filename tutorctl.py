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
    sub.add_parser("preferences", aliases=["settings"])
    sub.add_parser("on")
    sub.add_parser("off")
    language = sub.add_parser("language")
    language.add_argument("value")
    correction = sub.add_parser("corrections")
    correction.add_argument("value", choices=["occasional", "each-message"])
    mode = sub.add_parser("mode")
    mode.add_argument("value", choices=["grammar", "natural"])
    logging = sub.add_parser("logging")
    logging.add_argument("value", choices=["on", "off"])
    setting = sub.add_parser("set")
    setting.add_argument("key", choices=DEFAULTS)
    setting.add_argument("value")
    sub.add_parser("review")
    sub.add_parser("export")
    sub.add_parser("doctor")
    args = parser.parse_args()
    shortcuts = {
        "on": ("enabled", "true"), "off": ("enabled", "false"),
        "language": ("explanation_language", getattr(args, "value", None)),
        "corrections": ("frequency", getattr(args, "value", None)),
        "mode": ("mode", getattr(args, "value", None)),
        "logging": ("logging", "true" if getattr(args, "value", None) == "on" else "false"),
    }
    if args.action in shortcuts:
        args.key, args.value = shortcuts[args.action]
        args.action = "set"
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
        print(f"{args.key}: {data[args.key]}")
    elif args.action in ("preferences", "settings"):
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
