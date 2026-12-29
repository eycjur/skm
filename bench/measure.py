"""Usage: python3 bench/measure.py /path/to/skm /path/to/dotfiles"""
import json
import os
import statistics
import subprocess
import sys
import tempfile
import time
from collections import defaultdict
from pathlib import Path

binary, dotfiles = map(Path, sys.argv[1:])
agents = ["agents", "claude", "codex"]
samples = defaultdict(list)


def run(case, *args):
    start = time.perf_counter_ns()
    out = subprocess.check_output([binary.resolve(), *args], env=env)
    elapsed = (time.perf_counter_ns() - start) / 1e6
    if case:
        samples[case].append(elapsed)
    return out.splitlines()


def check(names, targets, changes, expected):
    if len(changes) != expected:
        raise RuntimeError(f"expected {expected} changes, got {len(changes)}")
    for agent in targets:
        folder = home / f".{agent}/skills"
        if {p.name for p in folder.iterdir()} != names:
            raise RuntimeError(f"unexpected skills in {folder}")
        for name in names:
            link = folder / name
            if not link.is_symlink() or not (link / "SKILL.md").is_file():
                raise RuntimeError(f"broken link: {link}")


for i in range(5):
    with tempfile.TemporaryDirectory() as tmp:
        home = Path(tmp)
        env = dict(os.environ, HOME=tmp)
        (home / "dotfiles").mkdir()
        local = home / "dotfiles/skills"
        local.symlink_to((dotfiles / "skills").resolve())
        conf = home / ".config/skm/config.json"
        conf.parent.mkdir(parents=True)
        lock = home / "dotfiles/.skm-lock.json"
        config = {"lockFile": "~/dotfiles/.skm-lock.json", "agents": agents}
        conf.write_text(json.dumps(config))
        run(None, "import", (dotfiles / ".skill-lock.json").resolve(), "~/dotfiles/skills")
        skills = json.loads(lock.read_text())["skills"]
        names = set(skills)
        repos = {(x["source"], x["commit"]) for x in skills.values() if "commit" in x}
        print(f"trial {i+1}: {len(names)} skills, {len(repos)} revisions", flush=True)
        check(names, agents, run("install-cold", "install"), len(names) * 3)
        for _ in range(6):
            check(names, agents, run("install-warm", "install"), 0)
            config["agents"] = agents + ["cursor"]
            conf.write_text(json.dumps(config))
            check(names, config["agents"], run("sync-extra", "sync"), len(names))
            config["agents"] = agents
            conf.write_text(json.dumps(config))
            check(names, agents, run(None, "sync"), len(names))
        print({k: round(v[-1], 3) for k, v in samples.items()}, flush=True)

for _ in range(30):
    with tempfile.TemporaryDirectory() as tmp:
        home = Path(tmp)
        env = dict(os.environ, HOME=tmp)
        local = (dotfiles / "skills").resolve()
        names = {d.name for d in local.iterdir() if (d / "SKILL.md").is_file()}
        check(names, agents, run("add-local", "add", local), len(names) * 3)

for case, values in samples.items():
    print(case, "ms", "n", len(values), "median", statistics.median(values),
          "min", min(values), "max", max(values))
print(json.dumps(samples))
