import json
import os
from pathlib import Path
import subprocess
import sys
import tarfile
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
            self.assertIn("practice English", result["additionalContext"])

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

    def test_shortcuts_and_entry_points(self):
        self.run_script("install-global.py")
        launcher = self.home / ".local/bin/english-tutor"
        def call(*args):
            return subprocess.run([str(launcher), *args], env=self.env, text=True, capture_output=True, check=True).stdout
        self.assertIn("enabled: False", call("off"))
        self.assertIn('"enabled": false', call("settings"))
        call("language", "Brazilian Portuguese")
        call("corrections", "occasional")
        prefs = json.loads(call("settings"))
        self.assertEqual(prefs["explanation_language"], "Brazilian Portuguese")
        self.assertEqual(prefs["frequency"], "occasional")
        for path in (".claude/skills/english-tutor/SKILL.md", ".agents/skills/english-tutor/SKILL.md", ".gemini/config/skills/english-tutor/SKILL.md", ".config/opencode/commands/english-tutor.md"):
            self.assertTrue((self.home / path).exists(), path)

    def test_hook_injects_settings_and_respects_off(self):
        self.run_script("tutorctl.py", "language", "Portuguese")
        self.run_script("tutorctl.py", "logging", "off")
        result = json.loads(self.run_script("hooks/tutor.py", "prompt"))["hookSpecificOutput"]["additionalContext"]
        self.assertIn("Explain in Portuguese", result)
        self.assertNotIn("append only", result)
        self.assertNotIn("consult `~/.english-tutor/preferences.json`", result)
        self.run_script("tutorctl.py", "off")
        self.assertEqual(self.run_script("hooks/tutor.py", "prompt"), "")

    def test_shell_installer_from_archive(self):
        archive = self.home / "source.tar.gz"
        with tarfile.open(archive, "w:gz") as tar:
            for path in ("install-global.py", "tutorctl.py", "instructions.md", "hooks/tutor.py", "skills/english-tutor/SKILL.md", "adapters/opencode/english-tutor.md"):
                tar.add(ROOT / path, arcname="english-tutor-main/" + path)
        env = {**self.env, "ENGLISH_TUTOR_ARCHIVE_URL": archive.as_uri()}
        subprocess.run(["bash", str(ROOT / "install.sh")], env=env, text=True, capture_output=True, check=True)
        self.assertTrue((self.home / ".local/bin/english-tutor").exists())


if __name__ == "__main__":
    unittest.main()
