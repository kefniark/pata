"""Lock native frame ranges using only source metadata, before encoding."""

import csv
import hashlib

from fetch import ROOT, rows


def plan(r, meta):
    name = r["id"]
    count = int(meta["frames"])
    w, h = int(meta["width"]), int(meta["height"])
    reason = ""
    if not (16 <= w <= 1920 and w % 16 == 0 and 2 <= h <= 1088 and h % 2 == 0):
        reason = "dimensions"
    elif (meta["format"], meta["stable"], meta["scan"], meta["fps"], meta["pts_step_range"]) != (
        "yuv420p",
        "1",
        "P",
        "30/1",
        "0",
    ):
        reason = "input format or cadence"
    elif meta["overlap_candidate"]:
        reason = "possible overlap"
    # Choose 2 to 4 seconds at millisecond precision, then round to
    # complete frames. Neither input to the hash depends on group size.
    seed = hashlib.sha256(("pata-window-v1/" + name).encode()).digest()
    ms = 2000 + int.from_bytes(seed[:8], "big") % 2001
    length = min(count, (ms * 30 + 500) // 1000)
    start = int.from_bytes(seed[8:16], "big") % (count - length + 1)
    return dict(
        id=name, split=r["split"], width=w, height=h, first=start, frames=length, excluded=reason
    )


def plans():
    with (ROOT / "audit.csv").open() as f:
        data = {r["id"]: r for r in csv.DictReader(f)}
    for r in rows():
        m = data.pop(r["id"])
        if m["sha256"] != r["sha256"]:
            raise ValueError("source mismatch")
        yield plan(r, m)
    if data:
        raise ValueError("unknown inputs")


if __name__ == "__main__":
    selected = list(plans())
    with (ROOT / "windows.csv").open("w") as f:
        out = csv.DictWriter(f, selected[0], lineterminator="\n")
        out.writeheader()
        out.writerows(selected)
