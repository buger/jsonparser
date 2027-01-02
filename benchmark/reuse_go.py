"""Run the same Go benchmarks on the prior branch, the two patches, and HEAD."""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parent.parent
BASE = "d0dfa39d25ff5846d8ac50af4abb8f3e69a92bfd"
PATCHES = ("2ddb184dce06a7105c47ae9fb6d7fdaa6c4e6e77", "4873f65e7eb6bc5098cddf7c13362ec0c75d56a1")
TESTS = ("reader_parser_test.go", "internal/apitest/edit_buffer_test.go",
         "internal/apitest/wildcard_test.go")
BENCH = "^(BenchmarkEditBuffers|BenchmarkWildcardEdits|BenchmarkReaderParser(SkippedValue|SplitTokens))$"


def prepare(tmp, label, rev):
    folder = tmp / label
    archive = tmp / (label + ".tar")
    subprocess.run(["git", "archive", "-o", archive, rev], cwd=ROOT, check=True)
    shutil.unpack_archive(archive, folder)
    if label == "vanilla":
        for commit in PATCHES:
            diff = subprocess.check_output(["git", "diff", commit + "^", commit], cwd=ROOT)
            subprocess.run(["git", "apply"], cwd=folder, input=diff, check=True)
    # Use the same fixtures and result checks even on revisions without these tests.
    for path in TESTS:
        shutil.copyfile(ROOT / path, folder / path)
    programs = [tmp / (label + suffix) for suffix in ("-reader", "-edits")]
    for pkg, program in zip((".", "./internal/apitest"), programs):
        subprocess.run(["go", "test", "-c", "-o", program, pkg], cwd=folder, check=True)
    return label, programs


def main(tmp):
    os.environ["GOMAXPROCS"] = "1"
    runners = [prepare(tmp, label, rev) for label, rev in
               (("old", BASE), ("vanilla", BASE), ("both", "HEAD"))]
    for i in range(10):
        start = i % len(runners)
        for label, programs in runners[start:] + runners[:start]:
            for program in programs:
                output = subprocess.check_output([
                    program, "-test.run=^$", "-test.bench=" + BENCH, "-test.benchmem",
                    "-test.cpu=1", "-test.benchtime=" + ("40ms" if i else "10ms"),
                ], text=True)
                if i:
                    for line in output.splitlines():
                        if line.startswith("Benchmark"):
                            print(i, label, line, flush=True)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as folder:
        main(Path(folder))
