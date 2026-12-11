#!/usr/bin/env python3
"""Emit host hook context; never persist or inspect the submitted prompt."""
import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent

def main():
    mode = sys.argv[1] if len(sys.argv) > 1 else ""
    if mode not in ("session", "prompt"):
        return 0
    event = "SessionStart" if mode == "session" else "UserPromptSubmit"
    context = (ROOT / "instructions.md").read_text(encoding="utf-8")
    if mode == "session":
        context += "\nAt the first opportunity in this session, follow the practice review instruction."
    print(json.dumps({"hookSpecificOutput": {"hookEventName": event, "additionalContext": context}}))
    return 0

if __name__ == "__main__":
    raise SystemExit(main())
