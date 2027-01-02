"""Check Go sources and falsify four deliberate control edits."""
import argparse
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import unittest
import xml.etree.ElementTree as xml

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
SOLVERS = ("z3", "cvc5")
EXPECTED = {
    "wrong-width": ("utf8_len", "key", {'"é"'}),
    "missing-cr": ("space_consistent", "b", {"13"}),
    "reversed": ("exact_hex", "c", {str(i) for i in range(65, 71)}),
    "accept-plus": ("no_signed", "s", None),
}


def contracts(pkg):
    """Keep the proof statements reviewable independently of their names."""
    lines = []
    for file in sorted(pkg.glob("*.go")):
        owner = None
        pending = []
        recording = False
        for line in file.read_text(encoding="utf-8").splitlines():
            if line.startswith("func "):
                owner = line
                if pending:
                    lines.extend([file.name + " " + owner, *pending, ""])
                    pending = []
            if "reqproof:lemma" in line:
                recording = True
            if recording:
                if not line.startswith("//\t"):
                    raise ValueError("unexpected lemma format: " + line)
                pending.append(line[3:])
                recording = line[3:] != "}"
            if "reqproof:invariant" in line:
                lines.append(file.name + " " + owner + "  " + line.strip())
        if recording or pending:
            raise ValueError("unattached lemma in " + file.name)
    return "\n".join(lines).rstrip() + "\n"


def function(src, name):
    # Only used for these four small, top-level declarations. Refuse drift.
    declarations = list(re.finditer(r"^func " + re.escape(name) + r"\(", src, re.M))
    if len(declarations) != 1:
        raise ValueError("missing or duplicate declaration of " + name)
    start = declarations[0].start()
    return src[start:src.index("\n}", start) + 2]


def change(text, before, after):
    if text.count(before) != 1:
        raise ValueError("control no longer matches exactly once: " + before)
    return text.replace(before, after)


def verify(binary, folder, reports, label, names):
    for solver in SOLVERS:
        proc = subprocess.run(
            [binary, "verify-lemma", ".", "--solver", solver, "--show-query",
             "--timeout", "5s", "--format", "json"],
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


def controls(pkg, fixtures):
    def source(name):
        return (fixtures / (name + ".go.txt")).read_text(encoding="utf-8")

    src = (pkg / "parser.go").read_text(encoding="utf-8") + "\n" + (pkg / "reader_parser.go").read_text(encoding="utf-8")
    selector = source("selector")
    for name in ("isJSONWhitespace", "isContainerWhitespace", "isReaderValueDelimiter", "isIndexComponent"):
        # Compare the complete lemma, loop invariants and helper body, including
        # the name and parameter list. Go formatting uses tabs in doc comments.
        def annotated(text):
            declaration = function(text, name)
            start = text.index("\n" + declaration) + 1
            annotation = text[:start].splitlines()
            while annotation and annotation[-1].startswith("//"):
                if "reqproof:lemma " in annotation[-1]:
                    break
                annotation.pop()
            if not annotation or "reqproof:lemma " not in annotation[-1]:
                raise ValueError("missing lemma for " + name)
            offset = text.rindex(annotation[-1], 0, start)
            return text[offset:start].replace("//\t", "// ") + declaration
        if annotated(selector) != annotated(src):
            raise ValueError("review changed implementation or contract of " + name)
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
    esc = (pkg / "escape.go").read_text(encoding="utf-8")
    body = function(esc, "h2I")
    constants = re.findall(r"^const badHex = .+$", esc, re.M)
    if len(constants) != 1:
        raise ValueError("expected one badHex constant")
    start = esc.index("//\treqproof:lemma h2I_range ")
    if start >= esc.index(body):
        raise ValueError("missing h2I contract before definition")
    original = ("package jsonsmt\n" + constants[0] + "\n" + esc[start:esc.index(body)]
                + body + "\n\n" + source("hex_ref"))
    for label, code in (("original", original), ("reversed", change(original, "int(c-65) + 10", "15 - int(c-65)"))):
        yield label, code, source("hex_test").replace("EXPECT_CORRUPT", str(label == "reversed").lower())


class GoLemmaTests(unittest.TestCase):
    """Run reference comparisons and negative controls on one snapshot."""

    revision = None
    audit = False
    proof = os.environ.get("PROOF_BIN") or os.environ.get("PROOF", "proof")

    # Verifies: SYS-REQ-022, SYS-REQ-038, SYS-REQ-116
    # MCDC SYS-REQ-022: array_index_segment_is_valid=F, path_segment_is_array_index=T, returns_invalid_array_index_not_found=T => TRUE
    # MCDC SYS-REQ-038: raw_string_literal_is_well_formed=F, returns_parsestring_error=T => TRUE
    # MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
    def test_go_helpers(self):
        binary = Path(shutil.which(self.proof) or self.proof).resolve(strict=True)
        revision = None
        if self.revision:
            revision = subprocess.check_output(
                ["git", "rev-parse", "--verify", "--end-of-options", self.revision + "^{commit}"],
                cwd=ROOT, text=True).strip()
        reports = Path(tempfile.mkdtemp(prefix="jsonparser-go-smt-"))
        print(revision or "working tree", "reports in", reports, flush=True)
        subprocess.run([binary, "version"], check=True)
        with tempfile.TemporaryDirectory() as td:
            pkg = Path(td) / "full"
            pkg.mkdir()
            snapshot = ROOT
            if revision:
                snapshot = Path(td) / "archive"
                snapshot.mkdir()
                archive = subprocess.check_output(["git", "archive", revision], cwd=ROOT)
                subprocess.run(["tar", "-xf", "-"], input=archive, cwd=snapshot, check=True)
            # The default Go build links the architecture-specific scanners.
            for item in [*snapshot.glob("*.go"), *snapshot.glob("*.s"), snapshot / "go.mod", snapshot / "go.sum"]:
                if item.exists():
                    shutil.copyfile(item, pkg / item.name)
            fixtures = snapshot / HERE.relative_to(ROOT)
            if contracts(pkg) != (fixtures / "contracts.txt").read_text(encoding="utf-8"):
                raise ValueError("review changed Go proof statements and loop invariants")
            lemmas = lambda text: re.findall(r"reqproof:lemma\s+(\w+)", text)
            full = [n for f in pkg.glob("*.go") for n in lemmas(f.read_text(encoding="utf-8"))]
            if len(full) != 29 or len(full) != len(set(full)):
                raise ValueError("missing or duplicate package lemma")
            # Check the public operations on this same snapshot. The SMT
            # helper checks alone cannot establish the callers' results.
            witnesses = {
                "TestMCDC_SYS_REQ_022_Row3_InvalidIndexNotFound",
                "TestParseString",
                "TestReaderParserGrowthPreservesCapturedValues",
            }
            pattern = "^(" + "|".join(sorted(witnesses)) + ")$"
            result = subprocess.run(
                ["go", "test", "-count=1", "-json", "-run", pattern, "."],
                cwd=pkg, capture_output=True, text=True,
            )
            self.assertEqual(result.returncode, 0, result.stderr + result.stdout)
            events = (json.loads(line) for line in result.stdout.splitlines())
            passed = {e["Test"] for e in events if e.get("Action") == "pass" and e.get("Test") in witnesses}
            self.assertEqual(witnesses, passed, "missing or skipped public contract check")
            verify(binary, pkg, reports, "full", set(full))
            for label, code, test in controls(pkg, fixtures):
                folder = Path(td) / label
                folder.mkdir()
                (folder / "go.mod").write_text("module example.com/jsonsmt\n\ngo 1.25\n")
                (folder / "probe.go").write_text(code, encoding="utf-8")
                (folder / "probe_test.go").write_text(test, encoding="utf-8")
                subprocess.run(["go", "test", "."], cwd=folder, check=True)
                verify(binary, folder, reports, label, set(lemmas(code)))
        if self.audit:
            shutil.rmtree(reports)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--revision", default=GoLemmaTests.revision)
    parser.add_argument("--proof", default=GoLemmaTests.proof)
    parser.add_argument("--junit", type=Path)
    args = parser.parse_args()
    GoLemmaTests.audit = args.junit is not None
    GoLemmaTests.proof = args.proof
    GoLemmaTests.revision = args.revision
    outcome = unittest.main(argv=[__file__], exit=False).result
    if args.junit:
        # Export unittest's actual outcome. No skipped or empty run can pass.
        suite = xml.Element("testsuite", name="jsonparser", tests=str(outcome.testsRun),
                            failures=str(len(outcome.failures)), errors=str(len(outcome.errors)))
        if outcome.testsRun != 1 or outcome.skipped:
            raise RuntimeError("expected one executed solver test")
        case = xml.SubElement(suite, "testcase", name="test_go_helpers",
                              classname="test_go_smt.GoLemmaTests",
                              file=Path(__file__).resolve().relative_to(ROOT).as_posix())
        for status, problems in (("failure", outcome.failures), ("error", outcome.errors)):
            for _, message in problems:
                xml.SubElement(case, status).text = message
        args.junit.parent.mkdir(parents=True, exist_ok=True)
        xml.ElementTree(suite).write(args.junit, encoding="utf-8", xml_declaration=True)
    raise SystemExit(0 if outcome.wasSuccessful() else 1)
