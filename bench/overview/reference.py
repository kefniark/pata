"""Time resident reference packets one output at a time on Linux."""
import ctypes as C
import os
from pathlib import Path
from time import perf_counter_ns, process_time_ns

import av
import numpy as np

if not __debug__:
    raise SystemExit("Validation requires Python assertions")


def function(lib, name, result, *args):
    f = getattr(lib, name)
    f.argtypes = args
    f.restype = result
    return f


def check(code):
    if code != 0:
        raise RuntimeError(f"FFmpeg error {code}")


ptr, integer = C.c_void_p, C.c_int


class Frame(C.Structure):
    # Stable leading fields of AVFrame in libavutil 60.
    _fields_ = [("data", ptr * 8), ("linesize", integer * 8)]


class FFmpeg:
    def __init__(self, path, workers, resident=None):
        assert av.library_versions["libavcodec"][0] == 62
        libs = Path(av.__file__).resolve().parents[1] / "av.libs"
        lib = C.CDLL(str(next(libs.glob("libavcodec-*.so.*"))))
        with av.open(str(path)) as container:
            video = container.streams.video[0]
            name = video.codec_context.name
            bsf = av.bitstream.BitStreamFilterContext("h264_mp4toannexb", video) if name == "h264" else None
            data = [bytes(p) for packet in container.demux(video) if packet.size
                    for p in (bsf.filter(packet) if bsf else [packet])]
        alloc = function(lib, "av_mallocz", ptr, C.c_size_t)
        packet = function(lib, "av_packet_alloc", ptr)
        init = function(lib, "av_packet_from_data", integer, ptr, ptr, integer)
        self.packets = []
        for payload in data:
            buf, p = alloc(len(payload) + 64), ptr(packet())
            C.memmove(buf, payload, len(payload))
            check(init(p, buf, len(payload)))
            self.packets.append(p)
        del data, payload
        if resident is not None:
            resident()
        codec = function(lib, "avcodec_find_decoder_by_name", ptr, C.c_char_p)(name.encode())
        ctx = function(lib, "avcodec_alloc_context3", ptr, ptr)(codec)
        assert codec and ctx
        set_int = function(lib, "av_opt_set_int", integer, ptr, C.c_char_p, C.c_int64, integer)
        check(set_int(ctx, b"threads", workers, 0))
        check(function(lib, "avcodec_open2", integer, ptr, ptr, ptr)(ctx, codec, None))
        self.ctx = ptr(ctx)
        self.frame = ptr(function(lib, "av_frame_alloc", ptr)())
        self.view = Frame.from_address(self.frame.value)
        self.flush = function(lib, "avcodec_flush_buffers", None, ptr)
        self.send = function(lib, "avcodec_send_packet", integer, ptr, ptr)
        self.receive = function(lib, "avcodec_receive_frame", integer, ptr, ptr)
        self.free_frame = function(lib, "av_frame_free", None, C.POINTER(ptr))
        self.free_packet = function(lib, "av_packet_free", None, C.POINTER(ptr))
        self.free_ctx = function(lib, "avcodec_free_context", None, C.POINTER(ptr))

    def close(self):
        self.free_frame(C.byref(self.frame))
        self.free_ctx(C.byref(self.ctx))
        for packet in self.packets:
            self.free_packet(C.byref(packet))

    def pictures(self):
        self.flush(self.ctx)
        for packet in self.packets + [None]:
            status = self.send(self.ctx, packet)
            assert status == 0
            while True:
                code = self.receive(self.ctx, self.frame)
                if code:
                    assert code == (-11 if packet else -541478725)  # EAGAIN or EOF
                    break
                yield

    def planes(self, width):
        return self.view.data, self.view.linesize


class PFV:
    def __init__(self, path, workers, resident=None):
        assert workers == 1
        libc = C.CDLL(None)
        lib = C.CDLL(os.environ["PFV_LIB"])
        self.data = path.read_bytes()
        f = function(libc, "fmemopen", ptr, C.c_char_p, C.c_size_t, C.c_char_p)(
            self.data, len(self.data), b"rb")
        self.stream = (ptr * 5)(f, *(C.cast(fn, ptr) for fn in
                                     (libc.fread, libc.ftell, libc.fseek, libc.fclose)))
        if resident is not None:
            resident()
        self.ctx = function(lib, "pfv_decoder_new", ptr, ptr, integer)(self.stream, 1)
        assert self.ctx
        self.reset = function(lib, "pfv_decoder_reset", None, ptr)
        self.advance = function(lib, "pfv_decoder_next_frame", C.c_uint8, ptr)
        self.buffers = function(lib, "pfv_decoder_get_framebuffer", None, ptr, *([C.POINTER(ptr)] * 3))
        self.destroy = function(lib, "pfv_decoder_destroy", None, ptr)

    def close(self):
        self.destroy(self.ctx)

    def pictures(self):
        self.reset(self.ctx)
        while self.advance(self.ctx):
            yield

    def planes(self, width):
        planes = [ptr() for _ in range(3)]
        self.buffers(self.ctx, *[C.byref(p) for p in planes])
        return [p.value for p in planes], [width, width // 2, width // 2]


def measure(path, workers, raw, width, height, sse):
    decoder = (PFV if path.suffix == ".pfv" else FFmpeg)(path, workers)
    try:
        offset = error = 0
        for _ in decoder.pictures():
            planes, strides = decoder.planes(width)
            for c in range(3):
                w, h = (width, height) if c == 0 else (width // 2, height // 2)
                assert strides[c] >= w
                pixels = (C.c_ubyte * ((h - 1) * strides[c] + w)).from_address(planes[c])
                plane = np.ndarray((h, w), np.uint8, pixels, strides=(strides[c], 1))
                diff = plane.astype(np.int32) - raw[offset:offset + w*h].reshape(h, w)
                error += int((diff * diff).sum())
                offset += w * h
        assert offset == raw.size and error == sse, (path, offset, error, sse)
        result = []
        for _ in range(3):
            cpu = process_time_ns()
            stamps = [perf_counter_ns()]
            for _ in decoder.pictures():
                stamps.append(perf_counter_ns())
            stamps[-1] = perf_counter_ns()  # include drain
            cpu = process_time_ns() - cpu
            assert len(stamps) == 31
            result.append((cpu, [b - a for a, b in zip(stamps, stamps[1:])]))
        return result
    finally:
        decoder.close()
