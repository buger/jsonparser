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
REQUIRED = {
    "delim_spec",
    "h2I_decimal_digit",
    "h2I_lowercase_hex",
    "h2I_nondigit_is_badhex",
    "h2I_nonneg_implies_le_15",
    "h2I_range",
    "h2I_uppercase_hex",
    "isUTF16EncodedRune_const_bmp_bound",
    "isUTF16EncodedRune_const_high_bound",
    "isUTF16EncodedRune_low_excluded",
    "lastToken_empty_neg",
    "lastToken_in_range",
    "lastToken_path_indexable_implies_lt_len",
    "lastToken_signed_disjoint",
    "nextToken_empty_neg",
    "nextToken_in_range",
    "nextToken_path_indexable_implies_lt_len",
    "nextToken_signed_disjoint",
    "no_signed",
    "space_consistent",
    "space_spec",
    "tokenEnd_empty_zero",
    "tokenEnd_in_range",
    "tokenEnd_nonneg",
    "tokenEnd_path_indexable_implies_nonneg",
    "tokenStart_empty_zero",
    "tokenStart_in_range",
    "tokenStart_nonneg",
    "tokenStart_path_indexable_when_nonempty",
}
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


def controls(pkg):
    src = (pkg / "parser.go").read_text() + "\n" + (pkg / "reader_parser.go").read_text()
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
    esc = (pkg / "escape.go").read_text()
    body = function(esc, "h2I")
    original = "package jsonsmt\n" + esc[esc.index("const badHex ="):esc.index(body)] + body + "\n\n" + source("hex_ref")
    for label, code in (("original", original), ("reversed", change(original, "int(c-65) + 10", "15 - int(c-65)"))):
        yield label, code, source("hex_test").replace("EXPECT_CORRUPT", str(label == "reversed").lower())


class GoLemmaTests(unittest.TestCase):
    """Run reference comparisons and negative controls on one snapshot."""

    revision = None
    proof = os.environ.get("PROOF_BIN") or os.environ.get("PROOF", "proof")

    # Verifies: SYS-REQ-022, SYS-REQ-038, SYS-REQ-116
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
            if revision:
                archive = subprocess.check_output(["git", "archive", revision], cwd=ROOT)
                subprocess.run(["tar", "-xf", "-"], input=archive, cwd=pkg, check=True)
            else:
                # Isolate the lemma cache and verify the same working sources as the audit.
                for item in [*ROOT.glob("*.go"), ROOT / "go.mod", ROOT / "go.sum"]:
                    if item.exists():
                        shutil.copyfile(item, pkg / item.name)
            lemmas = lambda text: re.findall(r"reqproof:lemma\s+(\w+)", text)
            full = [n for f in pkg.glob("*.go") for n in lemmas(f.read_text())]
            if not REQUIRED.issubset(full) or len(full) != len(set(full)):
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
    parser.add_argument("--junit", type=Path)
    args = parser.parse_args()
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
