"""Check the current parser in a disposable package with a test-only verify dependency."""
from pathlib import Path
import shutil
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent


def check():
    with tempfile.TemporaryDirectory(prefix="blood-model-") as folder:
        tmp = Path(folder)
        for name in ("package.blood", "package.lock", "scanner_model_tests.blood"):
            shutil.copyfile(HERE / name, tmp / name)
        shutil.copyfile(HERE.parent / "common.blood", tmp / "common.blood")
        shutil.copytree(HERE.parent / "custom", tmp / "custom",
                        ignore=shutil.ignore_patterns("*_tests.blood"))
        subprocess.run(["blood", "test", "--release"], cwd=tmp, check=True)


if __name__ == "__main__":
    check()
