import importlib.util
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("agent_dag", ROOT / "examples/agents/render-dag.py")
dag = importlib.util.module_from_spec(spec)
spec.loader.exec_module(dag)


class AgentDagTests(unittest.TestCase):
    def setUp(self):
        self.template = (ROOT / "examples/agents/agents.yaml").read_text()
        self.env = {
            "HOME": "/home/user", "PATH": "/usr/bin:/opt/bin",
            "RUNRAFT_AGENT_OUTPUT": "/tmp/private path",
            "RUNRAFT_AGENT_MODE": "synthetic",
            "RUNRAFT_AGENT_BASE": "a" * 40, "RUNRAFT_AGENT_MODEL": "unused",
            "OPENAI_API_KEY": "synthetic-openai-never-copy",
            "GITHUB_COPILOT_OAUTH_TOKEN": "synthetic-secret-never-copy",
            "GH_TOKEN": "synthetic-github-never-copy",
            "GITHUB_TOKEN": "synthetic-actions-never-copy",
        }

    def test_explicit_settings_only(self):
        result = dag.render(self.template, self.env, "/checkout/examples/agents")
        self.assertIn('working_dir: "/checkout/examples/agents"', result)
        self.assertIn("dotenv: []", result)
        for name in dag.ENV_NAMES:
            self.assertIn("  " + name + ": ", result)
        for name in ("OPENAI_API_KEY", "GITHUB_COPILOT_OAUTH_TOKEN", "GH_TOKEN", "GITHUB_TOKEN"):
            self.assertNotIn(name, result)
            self.assertNotIn(self.env[name], result)
        self.assertIn("depends: [preflight]", result)

    def test_no_dagu_expression_in_literal(self):
        for value in ("$HOME", "`whoami`", "line\nbreak"):
            with self.subTest(value=value), self.assertRaises(ValueError):
                dag.render(self.template, dict(self.env, RUNRAFT_AGENT_OUTPUT=value), "/checkout")

    def test_missing_and_invalid_settings(self):
        for key in dag.ENV_NAMES:
            missing = dict(self.env)
            del missing[key]
            with self.subTest(key=key), self.assertRaises(KeyError):
                dag.render(self.template, missing, "/checkout")
        with self.assertRaises(ValueError):
            dag.render(self.template, dict(self.env, RUNRAFT_AGENT_MODE="other"), "/checkout")


if __name__ == "__main__":
    unittest.main()
