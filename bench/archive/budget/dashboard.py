"""Generate the local, dependency-free results page from the offline CSV reports."""

import argparse
import csv
import json
from pathlib import Path

HERE = Path(__file__).resolve().parent


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path, help="directory of CSV reports")
    parser.add_argument("html", type=Path)
    args = parser.parse_args()

    def read(name):
        with (args.folder / (name + ".csv")).open() as f:
            return list(csv.DictReader(f))

    data = {
        "summary": read("summary"),
        "bits": read("attributions"),
        "scores": read("scores"),
    }
    content = json.dumps(data, separators=(",", ":")).replace("<", r"\u003c")
    template = (HERE / "dashboard.html.in").read_text()
    args.html.parent.mkdir(parents=True, exist_ok=True)
    args.html.write_text(template.replace("__DATA__", content))


if __name__ == "__main__":
    main()
