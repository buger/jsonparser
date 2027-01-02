"""Compare the merged and split SWAR masks with Go on complete root spans."""
import json
from pathlib import Path
import re
import tempfile

import compare


def documents():
    large = compare.fixtures()[b"large"]
    strings = re.findall(rb'"(?:[^"\\]|\\.)*"', large)
    print(f"Fixture: {len(strings)} string tokens, {sum(map(len, strings))} bytes "
          f"including quotes, {sum(92 in s for s in strings)} with escapes", flush=True)
    yield "document", "document", 12000, large
    # Serialize before timing. The synthetic arrays vary string density,
    # escape frequency and the amount of work outside strings.
    for label, obj in (
        ("pretty", json.loads(large)),
        ("short", ["field"] * 3500),
        ("long", ["x" * 256] * 110),
        ("escapes", ['ab"c\\d\n[}]'] * 1850),
        ("numbers", list(range(5600))),
    ):
        data = json.dumps(obj, indent=2 if label == "pretty" else None,
                          separators=(",", ":")).encode()
        yield label, "document", 6000, data
    for case in compare.workloads():
        if case[1] in ("medium", "large"):
            yield case


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as directory:
        tmp = Path(directory)
        compare.compare(tmp, compare.build(tmp, ("merged", "split", "swar")), documents())
