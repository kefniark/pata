"""Build a fractional-rate flash/click fixture with 200 ms of audio offset."""
from pathlib import Path
import struct
import subprocess

flashes = [10, 29, 30, 61, 90]
clicks = [round(f * 48000 * 1001 / 30000) for f in flashes]
video = Path("cue.yuv")
with video.open("wb") as out:
    for frame in range(95):
        out.write(bytes([235 if frame in flashes else 16]) * (160 * 96))
        out.write(bytes([128]) * (160 * 96 // 2))

# End the track early to exercise silence padding in the final group.
pcm = bytearray(4 * (149000 - 9600))
for pos in clicks:
    for j in range(40):
        struct.pack_into("<hh", pcm, 4 * (pos - 9600 + j), 16000, -16000)
subprocess.run([
    "ffmpeg", "-nostdin", "-y", "-v", "error", "-f", "rawvideo", "-s", "160x96",
    "-pix_fmt", "yuv420p", "-framerate", "30000/1001", "-i", str(video),
    "-itsoffset", "0.2", "-f", "s16le", "-ar", "48000", "-ac", "2", "-i", "-",
    "-c:v", "libx264", "-crf", "0", "-c:a", "pcm_s16le", "cue.mov"
], input=pcm, check=True)
subprocess.run(["./pata", "encode", "cue.mov", "--force"], check=True)
raw = subprocess.check_output(["./pata", "encode", "cue.mov", "--no-audio", "-o", "-"])
Path("silent.pata").write_bytes(raw)
audio = subprocess.check_output(["./pata", "decode", "cue.pata", "--audio", "-o", "-"])
assert len(audio) == 152152 * 4
assert subprocess.check_output(["./check-movie"]) == audio
actual = []
for i, (left, right) in enumerate(struct.iter_unpack("<hh", audio)):
    if left > 4000 and (not actual or i - actual[-1] > 500):
        assert right < -4000
        actual.append(i)
assert clicks == actual, (clicks, actual)
# Silence is padded before lossy audio encoding.
assert max(abs(v) for v, in struct.iter_unpack("<h", audio[-4000:])) <= 8
reference = subprocess.check_output(["./pata", "decode", "-"], input=raw)
assert reference == subprocess.check_output(["./pata", "decode", "cue.pata", "-o", "-"])
print("Go and Zig PCM agree, click positions", clicks)
