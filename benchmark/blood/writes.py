"""Benchmark owned edits and the public multi-key iterator."""
import tempfile
from pathlib import Path

import compare

DATA = b'{"user":{"id":7,"name":"Ada"},"items":[1,2,3],"active":true}'


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as directory:
        tmp = Path(directory)
        runners = compare.build(tmp, ("swar",))
        cases = [(mode, mode, 200000, DATA) for mode in ("set", "append", "delete")]
        cases.append(("multi", "multi", 400000, compare.fixtures()[b"small"]))
        compare.compare(tmp, runners, cases)
