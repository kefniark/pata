"""Count decisions in selected preprocessed FFmpeg decoder functions."""
from collections import Counter
import csv
import hashlib
from pathlib import Path
import re
import subprocess
import sys

from tree_sitter import Language, Parser
import tree_sitter_c

PARSER = Parser(Language(tree_sitter_c.language()))
COMMON = "h2645_parse h2645_sei h2645_vui"
FILES = {
    "mpeg12": "mpeg12dec mpeg12",
    "h264": ("h264dec h264_cabac h264_cavlc h264_direct h264_loopfilter h264_mb "
             "h264_picture h264_refs h264_slice h264_ps h264_parse h264_sei " + COMMON),
    "vp9": "vp9 vp9block vp9lpf vp9mvs vp9prob vp9recon vpx_rac",
    "hevc": ("hevc/cabac hevc/filter hevc/hevcdec hevc/mvs hevc/parse hevc/ps "
             "hevc/refs hevc/sei " + COMMON),
}
KINDS = ("if", "loop", "case", "logical", "ternary")


def preprocess(root, file):
    output = subprocess.check_output([
        "gcc", "-E", "-I.", "-Ilibavcodec", "-DHAVE_AV_CONFIG_H", "-D_ISOC99_SOURCE",
        "-D_POSIX_C_SOURCE=200112", "-D_XOPEN_SOURCE=600", "-D_DEFAULT_SOURCE",
        "-DNDEBUG", file,
    ], cwd=root, text=True)
    # Use GCC line markers to leave out headers and included templates.
    keep = False
    lines = []
    for line in output.splitlines():
        if line.startswith("# "):
            keep = line.split('"')[1] == file
        elif keep:
            lines.append(line)
    # Tree-sitter needs a plain type for GCC's atomic temporaries.
    return re.sub(r"__typeof__ \(\(void\)0, \*__atomic_\w+\)", "int", "\n".join(lines))


def walk(node):
    yield node
    for child in node.children:
        yield from walk(child)


def measure(root, file):
    tree = PARSER.parse(preprocess(root, file).encode())
    if tree.root_node.has_error:
        error = next(n for n in walk(tree.root_node) if n.is_missing or n.is_error)
        raise ValueError((file, error.start_point, error.text[:120]))
    counts = Counter()
    peak = -1
    for fn in walk(tree.root_node):
        if fn.type != "function_definition":
            continue
        counts["functions"] += 1
        before = sum(counts[k] for k in KINDS)
        for node in walk(fn.child_by_field_name("body")):
            kind = node.type
            if kind == "if_statement":
                counts["if"] += 1
            elif kind in ("for_statement", "while_statement", "do_statement"):
                counts["loop"] += 1
            elif kind == "case_statement" and node.child_by_field_name("value"):
                counts["case"] += 1
            elif kind == "conditional_expression":
                counts["ternary"] += 1
            elif kind == "binary_expression" and node.child_by_field_name("operator").text in (b"&&", b"||"):
                counts["logical"] += 1
            if not node.child_count and kind != "comment" and node.end_byte > node.start_byte:
                counts["tokens"] += 1
        decisions = sum(counts[k] for k in KINDS) - before
        if decisions > peak:
            peak = decisions
            name = fn.child_by_field_name("declarator")
            while name.child_by_field_name("declarator"):
                name = name.child_by_field_name("declarator")
            heaviest = name.text.decode()
    if peak < 0:
        raise ValueError(f"No decoder functions in {file}")
    return [file, hashlib.sha256((root / file).read_bytes()).hexdigest(),
            counts["functions"], sum(counts[k] for k in KINDS),
            *(counts[k] for k in KINDS), counts["tokens"], 0, peak, heaviest]


if __name__ == "__main__":
    root = Path(sys.argv[1])
    hevc = "#define CONFIG_HEVC_DECODER 1" in (root / "config_components.h").read_text()
    h264 = "#define CONFIG_H264_DECODER 1" in (root / "config_components.h").read_text()
    if hevc == h264:
        raise ValueError("Configure H.264 and HEVC separately to isolate shared SEI code")
    out = csv.writer(sys.stdout, lineterminator="\n")
    out.writerow(["group", "file", "sha256", "functions", "decisions", *KINDS,
                  "tokens", "require_calls", "peak", "heaviest"])
    for group, names in FILES.items():
        if (group == "hevc") != hevc:
            continue
        for name in names.split():
            out.writerow([group, *measure(root, f"libavcodec/{name}.c")])
