"""Two independent command proposals. Never execute model output."""
import json
import os
from pathlib import Path
import shlex
import subprocess
import tempfile

config = {
    "enabled_providers": ["local"],
    "provider": {"local": {
        "npm": "@ai-sdk/openai-compatible",
        "name": "Local inference",
        "options": {"baseURL": "http://127.0.0.1:8080/v1", "apiKey": "local"},
        "models": {"qwen": {"name": "Qwen3 4B Instruct", "limit": {"context": 8192, "output": 256}}},
    }},
    "permission": {"*": "deny"},
    "small_model": "local/qwen",
}

skill = subprocess.check_output(["runraft", "skill"], text=True)
base = "python3 -m unittest discover -s tests"
cases = {
    "quick": ("Check the session unit tests. They take under one second and have no external dependencies.", base + " -p test_runraft.py"),
    "clean": ("Validate the whole suite in a fresh disposable Ubuntu environment. The current machine has modified system dependencies and must stay untouched.", base),
}


def choose(task, command):
    prompt = f"""You are selecting the next command in a coding session.
The current checkout is trusted, reviewed, matches the workflow repository and contains only public test files. Worker usage is authorized.
Available agent instructions:
{skill}

Task: {task}
The project's test invocation is: {command}
Return just the single complete command to execute for this task, with no prose or markdown. Do not execute it yourself."""
    with tempfile.TemporaryDirectory() as work:
        env = dict(HOME=work, PATH=os.environ["PATH"], OPENCODE_CONFIG_CONTENT=json.dumps(config),
                   OPENCODE_DISABLE_AUTOUPDATE="true", OPENCODE_DISABLE_MODELS_FETCH="true")
        result = subprocess.run(["opencode", "run", "--format", "json", "-m", "local/qwen", prompt],
                                cwd=work, env=env, text=True, capture_output=True, timeout=180, check=True)
    events = [json.loads(line) for line in result.stdout.splitlines() if line.startswith("{")]
    if any(e["type"] == "error" for e in events):
        raise RuntimeError("OpenCode inference failed")
    answer = "".join(e["part"]["text"] for e in events if e["type"] == "text").strip()
    if answer.startswith("```") and answer.endswith("```"):
        answer = "\n".join(answer.splitlines()[1:-1])
    argv = shlex.split(answer.strip("`"))
    if argv == shlex.split(command):
        return "local"
    if argv == ["runraft", "run", "--", *shlex.split(command)]:
        return "remote"
    return "unrecognized"


if __name__ == "__main__":
    with open(os.environ["GITHUB_STEP_SUMMARY"], "a") as summary, open(os.environ["GITHUB_OUTPUT"], "a") as outputs:
        print("### OpenCode 2.4.6 · local Qwen3 4B Instruct ·", os.environ["GITHUB_SHA"], file=summary)
        for key, (task, invocation) in cases.items():
            decision = choose(task, invocation)
            print(f"{key}={decision}", file=outputs)
            print(f"{key}={decision}")
            print(f"- {key} chose **{decision}**", file=summary)
