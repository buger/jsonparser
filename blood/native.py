"""Train Blood's LLVM optimizer on synthetic data and evaluate on held-out fixtures."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

import compare


def training_cases():
    # Exercise the same API calls without using benchmark files for training.
    small = {"st": 201, "time": 42, "path": "/home", "ua": "sample agent",
             "meta": None, "tz": -4, "uuid": "training-request-123"}
    avatars = [{"url": f"/static/avatar/{i}.png"} for i in range(3)]
    medium = {"origin": "training", "person": {
        "name": {"fullName": "Ada Lee"}, "items": list(range(12)),
        "gravatar": {"avatars": avatars}, "github": {"followers": 127}},
        "company": None}
    large = {"users": [{"id": i, "username": f"member-{i}", "active": True}
                       for i in range(20)],
             "topics": {"topics": [{"title": f'Reply to "hello" {i}', "id": i,
                                    "slug": f"message-{i}", "tags": ["a", "b"]}
                                   for i in range(24)]}}
    for mode, doc, n in (("small", small, 6000), ("each", small, 6000),
                         ("medium", medium, 2000), ("large", large, 500),
                         ("document", large, 500)):
        yield mode, json.dumps(doc, indent=2 if mode in ("medium", "small") else None), n


def optimize(src, tmp):
    tool = shutil.which("llvm-profdata")
    if not tool:
        tool = subprocess.check_output(["xcrun", "-f", "llvm-profdata"], text=True).strip()
    flags = ["blood", "build", "--release", "--opt", "3", "--lto", "full"]
    profiles = tmp / "profiles"
    profiles.mkdir()
    train = tmp / "instrumented"
    subprocess.run([*flags, "--pgo", f"generate={profiles}", "-o", train],
                   cwd=src, check=True)
    for mode, data, count in training_cases():
        file = tmp / f"train-{mode}.json"
        file.write_text(data)
        env = dict(os.environ, LLVM_PROFILE_FILE=str(profiles / f"{mode}.profraw"))
        subprocess.check_output([train, file, mode, str(count)], env=env)
    merged = tmp / "merged.profdata"
    subprocess.run([tool, "merge", "-o", merged, *sorted(profiles.glob("*.profraw"))],
                   check=True)
    exe = tmp / "pgo"
    subprocess.run([*flags, "--pgo", f"use={merged}", "-o", exe], cwd=src, check=True)
    return exe


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as directory:
        tmp = Path(directory)
        runners = compare.build(tmp, ("unhinted", "swar"))
        runners.append(optimize(tmp / "swar-src", tmp))
        for exe in runners:
            print(exe.name, exe.stat().st_size, "bytes", flush=True)
        compare.compare(tmp, runners)
