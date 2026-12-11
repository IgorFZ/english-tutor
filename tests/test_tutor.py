import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]


class TutorTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.home = Path(self.temp.name)
        self.env = {**os.environ, "HOME": str(self.home), "ENGLISH_TUTOR_HOME": str(self.home / ".english-tutor")}

    def run_script(self, path, *args):
        return subprocess.run([sys.executable, str(ROOT / path), *args], env=self.env, text=True, capture_output=True, check=True).stdout

    def test_hook_outputs(self):
        for mode, event in (("session", "SessionStart"), ("prompt", "UserPromptSubmit")):
            result = json.loads(self.run_script("hooks/tutor.py", mode))["hookSpecificOutput"]
            self.assertEqual(result["hookEventName"], event)
            self.assertIn("English tutor", result["additionalContext"])

    def test_installer_preserves_settings_and_is_idempotent(self):
        settings = self.home / ".claude/settings.json"
        settings.parent.mkdir(parents=True)
        settings.write_text(json.dumps({"model": "example", "hooks": {"UserPromptSubmit": [{"hooks": [{"type": "command", "command": "existing"}]}]}}))
        self.run_script("install-global.py")
        self.run_script("install-global.py")
        result = json.loads(settings.read_text())
        self.assertEqual(result["model"], "example")
        groups = result["hooks"]["UserPromptSubmit"]
        self.assertEqual(len(groups), 2)
        self.assertEqual(groups[0]["hooks"][0]["command"], "existing")
        self.assertIn("configured", self.run_script("tutorctl.py", "doctor"))

    def test_preferences_and_review(self):
        self.run_script("tutorctl.py", "set", "logging", "false")
        prefs = json.loads(self.run_script("tutorctl.py", "preferences"))
        self.assertFalse(prefs["logging"])
        log = self.home / ".english-tutor/practice.jsonl"
        log.write_text('{"category":"articles"}\ninvalid\n{"category":"articles"}\n')
        self.assertIn("articles: 2", self.run_script("tutorctl.py", "review"))
        self.assertEqual(len(json.loads(self.run_script("tutorctl.py", "export"))), 2)


if __name__ == "__main__":
    unittest.main()
