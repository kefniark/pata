"""Keep interrupted batches reproducible without mixing builds or sources."""

import hashlib
import json
import pathlib
import shutil

from fetch import ROOT


class Batch:
    def __init__(self, args, script, archive):
        self.out = args.output
        self.out.mkdir(exist_ok=True, parents=True)
        self.resume = args.resume
        self.frozen = json.loads((ROOT / archive).read_text())
        stamp = self.out / "run.sha256"
        h = hashlib.sha256()
        for path in (
            args.exe,
            pathlib.Path(shutil.which("ffmpeg")),
            pathlib.Path(script),
            ROOT / "manifest.csv",
            ROOT / "windows.csv",
            ROOT / "raw-headers.csv",
            ROOT / archive,
        ):
            h.update(hashlib.sha256(path.read_bytes()).digest())
        if self.resume:
            if not stamp.exists() or stamp.read_text() != h.hexdigest():
                raise ValueError(
                    "different executable, runner or inputs. Use a fresh output directory"
                )
        else:
            if stamp.exists() or any(self.out.glob("*.json")):
                raise ValueError("use a fresh directory or --resume")
            stamp.write_text(h.hexdigest())

    def pending(self, key):
        file = self.out / (key + ".json")
        if not file.exists():
            return True
        if not self.resume:
            raise ValueError("existing result " + key)
        self.verify(key, json.loads(file.read_text()))
        return False

    def verify(self, key, result):
        expected = self.frozen[key]
        for field in ("Width", "Height", "Frames", "SHA256"):
            if result[field] != expected[field]:
                raise ValueError("changed source pixels or geometry for " + key)

    def save(self, key, result):
        self.verify(key, result)
        file = self.out / (key + ".json")
        tmp = file.with_suffix(".part")
        tmp.write_text(json.dumps(result) + "\n")
        tmp.replace(file)
