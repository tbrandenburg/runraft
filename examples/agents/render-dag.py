#!/usr/bin/env python3
"""Render the trusted DAG template with an explicit, nonsecret environment."""
import json
import os
from pathlib import Path
import re

HERE = Path(__file__).resolve().parent
ENV_NAMES = ("HOME", "PATH", "RUNRAFT_AGENT_OUTPUT", "RUNRAFT_AGENT_MODE",
             "RUNRAFT_AGENT_BASE", "RUNRAFT_AGENT_MODEL")


def yaml_literal(value):
    # JSON string quoting is valid YAML. Reject expression metacharacters
    # because Dagu evaluates env and working_dir values after YAML parsing.
    if any(c in value for c in ("$", "`", "\\", "\n", "\r", "\x00")):
        raise ValueError("Unsupported expression character in DAG setting")
    return json.dumps(value, ensure_ascii=False)


def render(template, environment, working_dir):
    values = {name: environment[name] for name in ENV_NAMES}
    if not all(values.values()):
        raise ValueError("Missing DAG execution setting")
    if values["RUNRAFT_AGENT_MODE"] not in ("synthetic", "live"):
        raise ValueError("Invalid execution mode")
    if not re.fullmatch(r"[a-f0-9]{40,64}", values["RUNRAFT_AGENT_BASE"]):
        raise ValueError("Invalid source revision")
    if template.count("working_dir: .\n") != 1:
        raise ValueError("DAG template working_dir marker missing or duplicated")
    settings = "working_dir: " + yaml_literal(str(working_dir)) + "\nenv:\n"
    settings += "".join("  " + name + ": " + yaml_literal(value) + "\n"
                        for name, value in values.items())
    return template.replace("working_dir: .\n", settings, 1)


def main():
    os.umask(0o077)
    out = Path(os.environ["RUNRAFT_AGENT_OUTPUT"])
    if not out.is_absolute() or out.is_symlink() or not out.is_dir():
        raise ValueError("Expected private absolute result directory")
    info = out.stat()
    if info.st_uid != os.getuid() or info.st_mode & 0o077:
        raise ValueError("Unsafe result directory")
    target = out / "agents.yaml"
    contents = render((HERE / "agents.yaml").read_text(), os.environ, HERE)
    with target.open("x", encoding="utf-8") as file:
        file.write(contents)
    print(target)


if __name__ == "__main__":
    main()
