"""Replay private Go test tables in a disposable Blood package."""
import json
import os
from pathlib import Path
import shutil
import subprocess

BLOOD = Path(__file__).resolve().parents[1]

def replay(tmp, name, oracle_source, blood_test):
    oracle = tmp / "export_test.go"
    oracle.write_text(oracle_source)
    overlay = tmp / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {str(BLOOD.parent / oracle.name): str(oracle)}}))
    cases = tmp / "cases.jsonl"
    subprocess.run(["go", "test", "-count=1", "-run", "^TestExportCases$",
                    "-overlay", overlay, "."], cwd=BLOOD.parent, check=True,
                   env=dict(os.environ, PARITY_CASES=str(cases)))
    package = tmp / "blood"
    shutil.copytree(BLOOD, package, ignore=shutil.ignore_patterns("__pycache__"))
    rows = cases.read_text().splitlines()
    if not rows:
        raise ValueError("Go exported no comparison cases")
    tests = [blood_test(i, *json.loads(line)) for i, line in enumerate(rows)]
    (package / "parity_tests.blood").write_text("namespace jsonparser\n" + "\n".join(tests))
    subprocess.run(["blood", "test", "--release", "-k", f"{name} parity"],
                   cwd=package, check=True)
    differences = sum("expected strict difference" in test for test in tests)
    print(f"{len(tests) - differences} comparison cases matched Go.")
    if differences:
        print(f"{differences} expected strict differences verified separately.")
