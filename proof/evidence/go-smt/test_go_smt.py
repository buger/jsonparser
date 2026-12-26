"""Check a committed Go snapshot and falsify four deliberate control edits."""
import argparse
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import unittest

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
SOLVERS = ("z3", "cvc5")
EXPECTED = {
    "wrong-width": ("utf8_len", "key", {'"é"'}),
    "missing-cr": ("space_consistent", "b", {"13"}),
    "reversed": ("exact_hex", "c", {str(i) for i in range(65, 71)}),
    "accept-plus": ("no_signed", "s", None),
}


def source(name):
    return (HERE / (name + ".go.txt")).read_text(encoding="utf-8")


def function(src, name):
    # Only used for these four small, top-level declarations. Refuse drift.
    start = src.index("func " + name + "(")
    return src[start:src.index("\n}", start) + 2]


def change(text, before, after):
    if text.count(before) != 1:
        raise ValueError("control no longer matches exactly once: " + before)
    return text.replace(before, after)


def verify(binary, folder, reports, label, names):
    for solver in SOLVERS:
        proc = subprocess.run(
            [binary, "verify-lemma", ".", "--solver", solver, "--show-query",
             "--timeout", "5s", "--no-download", "--format", "json"],
            cwd=folder, capture_output=True, timeout=300)
        prefix = reports / (label + "-" + solver)
        prefix.with_suffix(".json").write_bytes(proc.stdout)
        prefix.with_suffix(".log").write_bytes(proc.stderr)
        if proc.returncode and label not in EXPECTED:
            raise RuntimeError(f"{prefix}: proof exited {proc.returncode}")
        rows = json.loads(proc.stdout)["results"]
        if len(rows) != len(names) or {r["lemma"] for r in rows} != names:
            raise ValueError(f"{prefix}: missing, duplicate or unexpected lemma")
        refute, key, values = EXPECTED.get(label, (None, None, None))
        for row in rows:
            name = row["lemma"]
            query = row.get("smtlib_query", "")
            verdict = "COUNTEREXAMPLE" if name == refute else "PROVED"
            if (row.get("solver") != solver or row["verdict"] != verdict
                    or not query or "_unsupported" in query or "_bf_" in query
                    or row.get("counterexample_may_be_spurious")):
                raise ValueError(f"{prefix}: {name} expected exact {verdict}")
            if name == refute:
                witness = row["counterexample"][key]
                if name == "no_signed":
                    valid = re.fullmatch(r'"\[\+[0-9+]*\]"', witness)
                else:
                    valid = witness in values
                if not valid:
                    raise ValueError(f"{prefix}: unexpected witness {witness}")
        print(label, solver, len(rows), "checked", flush=True)


def controls(pkg):
    src = (pkg / "parser.go").read_text() + "\n" + (pkg / "reader_parser.go").read_text()
    selector = source("selector")
    for name in ("isJSONWhitespace", "isContainerWhitespace", "isReaderValueDelimiter", "isIndexComponent"):
        fixture = function(selector, name)
        body = "\n".join(line for line in fixture.splitlines() if "// reqproof:invariant" not in line)
        if body != function(src, name):
            raise ValueError("review changed implementation of " + name)
    for label, code in (
        ("baseline", selector),
        ("missing-cr", change(selector, r" || c == '\r' || c == '\t'", r" || c == '\t'")),
        ("accept-plus", change(selector, "if inner[i] <", "if inner[i] != 43 && inner[i] <")),
    ):
        test = change(source("trial_test"), "EXPECT_PLUS", str(label == "accept-plus").lower())
        yield label, code, change(test, "EXPECT_MISSING_CR", str(label == "missing-cr").lower())
    width = source("width")
    yield "wrong-width", width, source("width_test")
    yield "right-width", change(width, "== 1", "== 2"), source("width_test")
    esc = (pkg / "escape.go").read_text()
    body = function(esc, "h2I")
    original = "package jsonsmt\n" + esc[esc.index("const badHex ="):esc.index(body)] + body + "\n\n" + source("hex_ref")
    for label, code in (("original", original), ("reversed", change(original, "int(c-65) + 10", "15 - int(c-65)"))):
        yield label, code, source("hex_test").replace("EXPECT_CORRUPT", str(label == "reversed").lower())


# Verifies: SYS-REQ-022, SYS-REQ-038, SYS-REQ-116
class GoLemmaTests(unittest.TestCase):
    """Run reference comparisons and negative controls on one committed snapshot."""

    revision = "HEAD"
    proof = os.environ.get("PROOF", "proof")

    def test_go_helpers(self):
        binary = Path(shutil.which(self.proof) or self.proof).resolve(strict=True)
        revision = subprocess.check_output(
            ["git", "rev-parse", "--verify", "--end-of-options", self.revision + "^{commit}"],
            cwd=ROOT, text=True).strip()
        reports = Path(tempfile.mkdtemp(prefix="jsonparser-go-smt-"))
        print(revision, "reports in", reports, flush=True)
        subprocess.run([binary, "version"], check=True)
        with tempfile.TemporaryDirectory() as td:
            pkg = Path(td) / "full"
            pkg.mkdir()
            archive = subprocess.check_output(["git", "archive", revision], cwd=ROOT)
            subprocess.run(["tar", "-xf", "-"], input=archive, cwd=pkg, check=True)
            lemmas = lambda text: re.findall(r"reqproof:lemma\s+(\w+)", text)
            full = [n for f in pkg.glob("*.go") for n in lemmas(f.read_text())]
            if len(full) < 25 or len(full) != len(set(full)):
                raise ValueError("missing or duplicate package lemma")
            verify(binary, pkg, reports, "full", set(full))
            for label, code, test in controls(pkg):
                folder = Path(td) / label
                folder.mkdir()
                (folder / "go.mod").write_text("module example.com/jsonsmt\n\ngo 1.25\n")
                (folder / "probe.go").write_text(code)
                (folder / "probe_test.go").write_text(test)
                subprocess.run(["go", "test", "."], cwd=folder, check=True)
                verify(binary, folder, reports, label, set(lemmas(code)))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--revision", default=GoLemmaTests.revision)
    parser.add_argument("--proof", default=GoLemmaTests.proof)
    args = parser.parse_args()
    GoLemmaTests.proof = args.proof
    GoLemmaTests.revision = args.revision
    unittest.main(argv=[__file__])
