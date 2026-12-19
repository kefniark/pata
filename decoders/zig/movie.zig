// Optional PATM demux and Paku decode. The index stays in caller memory.
const std = @import("std");
const paku = @import("paku.zig");

fn u32le(p: [*]const u8) u32 {
    return std.mem.readInt(u32, p[0..4], .little);
}

export fn patm_index_size(p: [*]const u8, len: usize) usize {
    if (len < 16 or !std.mem.eql(u8, p[0..4], "PATM")) return 0;
    const num = u32le(p + 4);
    const den = u32le(p + 8);
    const frames = u32le(p + 12);
    if (den == 0 or den > 1000000 or num < den or num > 1000000 or num > 240 * den or frames == 0 or frames > 30 << 20) return 0;
    return 16 + 16 * ((frames + 29) / 30);
}

export fn patm_size(p: [*]const u8, len: usize) u64 {
    const head = patm_index_size(p, len);
    if (head == 0 or len < head) return 0;
    var pos: u64 = head;
    var i: usize = 16;
    while (i < head) : (i += 16) {
        const audio = u32le(p + i + 8);
        const video = u32le(p + i + 12);
        if (std.mem.readInt(u64, p[i..][0..8], .little) != pos or (audio != 0) != patm_has_audio(p) or audio > 8 << 20 or video < 16 or video > 192 << 20) return 0;
        pos += audio + video;
    }
    return pos;
}

export fn patm_has_audio(p: [*]const u8) bool {
    return u32le(p + 24) != 0;
}

export fn patm_sample(p: [*]const u8, frame: u32) u64 {
    const num = u32le(p + 4);
    const f: u64 = @min(frame, u32le(p + 12));
    return (f * 48000 * u32le(p + 8) + num / 2) / num;
}

export fn patm_frame(p: [*]const u8, sample: u64) u32 {
    const num = u32le(p + 4);
    const frames = u32le(p + 12);
    if (sample >= patm_sample(p, frames)) return frames;
    return @intCast((sample * num + (num - 1) / 2) / (@as(u64, 48000) * u32le(p + 8)));
}

export fn patm_audio(p: [*]const u8, group: u32, data: [*]const u8, len: usize, dst: [*]i16, capacity: usize) usize {
    const frames = u32le(p + 12);
    if (len == 0 or group >= (frames + 29) / 30 or len != u32le(p + 24 + 16 * group)) return 0;
    const n: usize = @intCast(patm_sample(p, group * 30 + 30) - patm_sample(p, group * 30));
    if (capacity < 2 * n) return 0;
    // 30 frames at the minimum 1 fps, two channels, 960 samples per restart.
    var index: [3000]u32 = undefined;
    const clip = paku.Clip.open(data[0..len], 2, &index) catch return 0;
    if (clip.rate != 48000 or clip.frames != n) return 0;
    var voice = clip.at(0) catch return 0;
    return voice.read(dst[0 .. 2 * n]);
}
