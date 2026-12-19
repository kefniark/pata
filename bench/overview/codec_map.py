"""Regenerate the README bitrate / decoder decisions chart from saved results."""
from collections import defaultdict
import math

from report import BENCH, interpolate_sizes, load, read

OUTPUT = BENCH.parent / "branding/codec-map.svg"


def points():
    # One second of source per ID. A worker configuration or replay is not
    # another clip. Only compare codecs with a match for every Pata target.
    rows = [r for r in load() if r["workers"] == 1]
    hd = {r["id"]: r for r in rows if r["codec"] == "pata"}
    assert len(hd) == 24
    seconds = sum(r["frames"] for r in hd.values()) / 30
    scale = 8 / seconds / 1e6
    result = {}
    for codec, name in [("pata", "Pata"), ("mpeg1", "MPEG-1"),
                        ("h264", "H.264"), ("vp9", "VP9")]:
        group = [r for r in rows if r["codec"] == codec]
        assert len(group) == len(hd) and {r["id"] for r in group} == hd.keys()
        field = "size" if codec == "pata" else "matched"
        assert all(r[field] > 0 for r in group)
        result[name] = (sum(r[field] for r in group) * scale, group[0]["decisions"])

    # HEVC has rate measurements only. Keep it out of the timing tables.
    curves = defaultdict(list)
    for row in read("hevc-search.csv"):
        key = row["id"]
        assert row["variant"] == "hevc"
        psnr = 10 * math.log10(255**2 * hd[key]["raw"] / int(row["yuv_sse"]))
        assert abs(psnr - float(row["psnr_db"])) < 1e-6
        curves[key].append(row)
    assert curves.keys() == hd.keys()
    errors = {r["id"]: int(r["sse"]) for r in read("../hd/rdc/clips.csv")
              if r["variant"] == "motion"}
    total = 0
    for key, group in curves.items():
        target = 10 * math.log10(255**2 * hd[key]["raw"] / errors[key])
        matches = interpolate_sizes(sorted(group, key=lambda r: int(r["q"])), target)
        if not matches:
            raise ValueError(f"Missing HEVC match for {key}")
        total += min(matches)
    count = sum(int(r["decisions"]) for r in read("reference-complexity.csv")
                if r["group"] == "hevc")
    result["H.265"] = (total * scale, count)
    return result


def chart(data):
    # Place the labels away from the cluster near 4 Mb/s. Coordinates of
    # the actual points use a linear bitrate axis and a log10 decision axis.
    labels = {
        "H.265": (314, 95), "H.264": (511, 94), "VP9": (311, 267),
        "MPEG-1": (761, 296), "Pata": (592, 353),
    }
    desc = ". ".join(f"{name} {rate:.2f} Mb/s, {count:,} decisions"
                     for name, (rate, count) in data.items())
    svg = [f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 960 540" width="960" height="540"
     role="img" aria-labelledby="title desc" font-family="Arial, Liberation Sans, sans-serif" fill="#191931">
  <title id="title">Decoder decisions versus bitrate at matched YUV PSNR on 24 HD clips</title>
  <desc id="desc">{desc}.</desc>
  <rect width="960" height="540" rx="18" fill="#fffcf5"/>
  <g font-size="23" text-anchor="end">"""]
    for power in (2, 3, 4):
        y = 44 + 180 * (4 - power)
        svg.append(f'    <path d="M150 {y}H910" stroke="#d4d1cf" stroke-width="2"/>')
        svg.append(f'    <text x="134" y="{y+8}">{10**power:,}</text>')
    svg.append('  </g>\n  <g text-anchor="middle" font-size="23">')
    for tick in range(5):
        x = 150 + 190 * tick
        svg.append(f'    <path d="M{x} 453v10" stroke="#191931" stroke-width="3"/>')
        svg.append(f'    <text x="{x}" y="488">{3+tick}</text>')
    svg.append("""    <g font-size="26" font-weight="bold">
      <text x="530" y="525">Bitrate (Mb/s)</text>
      <text transform="translate(35 248) rotate(-90)">Decoder decisions (log scale)</text>
    </g>
  </g>
  <path d="M150 30V453H920" fill="none" stroke="#191931" stroke-width="3"/>""")
    for name, (rate, count) in data.items():
        x = 150 + 190 * (rate - 3)
        y = 44 + 180 * math.log10(10000 / count)
        tx, ty = labels[name]
        side = 1 if tx < x else -1
        anchor = "end" if tx < x else "start"
        fill = "#ffd355" if name == "Pata" else "#70e8d1"
        radius = 14 if name == "Pata" else 10
        svg.append(f"""  <g text-anchor="{anchor}">
    <path d="M{x:.2f} {y:.2f}L{tx + side*32} {ty+4}H{tx + side*10}" fill="none" stroke="#595870" stroke-width="2.5"/>
    <circle cx="{x:.2f}" cy="{y:.2f}" r="{radius}" fill="{fill}" stroke="#191931" stroke-width="3"/>
    <text x="{tx}" y="{ty}" font-size="25" font-weight="bold">{name} ({count:,})</text>
    <text x="{tx}" y="{ty+29}" font-size="22" fill="#48485e">{rate:.2f} Mb/s</text>
  </g>""")
    return "\n".join(svg) + "\n</svg>\n"


if __name__ == "__main__":
    OUTPUT.write_text(chart(points()), encoding="utf8")
