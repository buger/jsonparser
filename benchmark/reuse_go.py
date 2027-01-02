"""Run the same Go benchmarks on the prior branch, the two patches, and HEAD."""
import argparse
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parent.parent
BASE = "d0dfa39d25ff5846d8ac50af4abb8f3e69a92bfd"
PRE_REUSE = "905ac6230347f4d3babec010610092afdb43f722"
PATCHES = ("2ddb184dce06a7105c47ae9fb6d7fdaa6c4e6e77", "4873f65e7eb6bc5098cddf7c13362ec0c75d56a1")
TESTS = ("reader_parser_test.go", "internal/apitest/edit_buffer_test.go",
         "internal/apitest/wildcard_test.go")
BENCH = "^(BenchmarkEditBuffers|BenchmarkWildcardEdits|BenchmarkReaderParser(SkippedValue|SplitTokens))$"


REUSE_TESTS = ("eachkey_reuse_test.go", "escape_test.go")
REUSE_BENCH = ("^(BenchmarkEachKey(SiblingArrays|DenseArray128|FlatObject62|IdleArrays62|SharedTerminal128)"
               "|BenchmarkReaderParserEscapedKeys|BenchmarkEscapeSizes|BenchmarkEditBuffers)$")


def prepare(tmp, label, rev, tests):
    folder = tmp / label
    archive = tmp / (label + ".tar")
    subprocess.run(["git", "archive", "-o", archive, rev], cwd=ROOT, check=True)
    shutil.unpack_archive(archive, folder)
    if label == "vanilla":
        for commit in PATCHES:
            diff = subprocess.check_output(["git", "diff", commit + "^", commit], cwd=ROOT)
            subprocess.run(["git", "apply"], cwd=folder, input=diff, check=True)
    # Use the same fixtures and result checks even on revisions without these tests.
    for path in tests:
        shutil.copyfile(ROOT / path, folder / path)
    programs = [tmp / (label + suffix) for suffix in ("-reader", "-edits")]
    for pkg, program in zip((".", "./internal/apitest"), programs):
        subprocess.run(["go", "test", "-c", "-o", program, pkg], cwd=folder, check=True)
    return label, programs


def main(tmp, followup):
    os.environ["GOMAXPROCS"] = "1"
    if followup:
        revisions = (("old", PRE_REUSE), ("new", "HEAD"))
        tests, pattern = TESTS + REUSE_TESTS, REUSE_BENCH
    else:
        revisions = (("old", BASE), ("vanilla", BASE), ("both", "HEAD"))
        tests, pattern = TESTS, BENCH
    runners = [prepare(tmp, label, rev, tests) for label, rev in revisions]
    for i in range(10):
        start = i % len(runners)
        for label, programs in runners[start:] + runners[:start]:
            for program in programs:
                output = subprocess.check_output([
                    program, "-test.run=^$", "-test.bench=" + pattern, "-test.benchmem",
                    "-test.cpu=1", "-test.benchtime=" + ("40ms" if i else "10ms"),
                ], text=True)
                if i:
                    for line in output.splitlines():
                        if line.startswith("Benchmark"):
                            print(i, label, line, flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--followup", action="store_true",
                        help="compare multi-key lookups, escaped reader keys and escaping with 905ac62")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as folder:
        main(Path(folder), args.followup)
