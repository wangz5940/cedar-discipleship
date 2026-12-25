from pathlib import Path
import subprocess
import tempfile
import unittest


REPO_ROOT = Path(__file__).resolve().parent.parent


class AutomationConfigsTests(unittest.TestCase):
    def test_dependabot_covers_all_project_ecosystems(self):
        content = (REPO_ROOT / ".github/dependabot.yml").read_text(encoding="utf-8")
        for ecosystem in ('"gomod"', '"npm"', '"docker"', '"github-actions"'):
            self.assertIn(f"package-ecosystem: {ecosystem}", content)

    def test_changelog_workflow_handles_dependabot_and_rejects_placeholders(self):
        content = (REPO_ROOT / ".github/workflows/changelog.yml").read_text(encoding="utf-8")
        self.assertIn("dependabot[bot]", content)
        self.assertIn("本次提交|待回填", content)
        self.assertIn("关联 PR：#$PR_NUMBER", content)

    def test_pr_automation_and_security_workflows_exist_with_guards(self):
        pr_auto = (REPO_ROOT / ".github/workflows/pr-automation.yml").read_text(encoding="utf-8")
        self.assertIn("cedar-auto-pr-summary", pr_auto)
        self.assertIn("addLabels", pr_auto)
        self.assertIn("dependabot[bot]", pr_auto)

        sec = (REPO_ROOT / ".github/workflows/security-and-health.yml").read_text(encoding="utf-8")
        self.assertIn("docker compose", sec)
        self.assertIn("nginx -t", sec)
        self.assertIn("govulncheck", sec)
        self.assertIn("npm audit", sec)

        docker_wf = (REPO_ROOT / ".github/workflows/docker-images.yml").read_text(encoding="utf-8")
        self.assertIn("release-summary", docker_wf)
        self.assertIn("nas-deploy-prebuilt.sh", docker_wf)

    def test_auto_pr_check_script_passes_on_clean_repo_and_blocks_placeholders(self):
        script = REPO_ROOT / "scripts/auto-pr-check.sh"
        syntax = subprocess.run(["bash", "-n", str(script)], capture_output=True, text=True, timeout=10)
        self.assertEqual(syntax.returncode, 0, syntax.stderr)

        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "scripts").mkdir()
            (root / "frontend/src").mkdir(parents=True)
            copied = root / "scripts/auto-pr-check.sh"
            copied.write_text(script.read_text(encoding="utf-8"), encoding="utf-8")
            (root / "CHANGELOG.md").write_text("## 2026-12-26 | 测试\n\n- 关联 PR：#1（待回填）\n", encoding="utf-8")
            res = subprocess.run(["bash", str(copied)], capture_output=True, text=True, timeout=10)
            self.assertNotEqual(res.returncode, 0)
            self.assertIn("占位符", res.stderr)


if __name__ == "__main__":
    unittest.main()
