// One complete PATA v1 group, caller-owned storage, no runtime or allocator.
const std = @import("std");
const entropy = @import("entropy.zig");
const tiles = @import("tiles.zig");
const le16 = entropy.le16;
const le32 = entropy.le32;
const Invalid = error{Invalid};
const band_offset = 16 + entropy.selector_bytes;
const Header = struct {
    w: usize,
    h: usize,
    padded: usize,
    count: usize,
    alpha: bool,
    q: u32,
    length: usize,

    fn parse(b: []const u8) Invalid!Header {
        const h = try read(b);
        if (h.length != b.len) return error.Invalid;
        return h;
    }

    // Validate the fixed header before reserving memory for a streamed group.
    fn read(b: []const u8) Invalid!Header {
        if (b.len < 16 or !std.mem.eql(u8, b[0..6], "PATA\x01\x00")) return error.Invalid;
        const w = le16(b[8..]);
        const h = le16(b[10..]);
        const q = b[6] & 127;
        if (w < 16 or w > 1920 or w % 16 != 0 or h < 2 or h > 1088 or h % 2 != 0 or b[7] == 0 or b[7] > 31 or q == 0 or q > 63) return error.Invalid;
        const length = le32(b[12..]);
        if (length < band_offset + 12 or length > (128 << 20) + @as(usize, b[6] >> 7) * 1920 * 1088 / 32 * 33 * 31) return error.Invalid;
        return .{ .length = length, .w = w, .h = h, .padded = (h + 15) & ~@as(u32, 15), .count = b[7], .alpha = b[6] >= 128, .q = q };
    }
    fn size(h: Header) usize {
        return @min(4, h.count) * h.w * h.padded * 3 / 2 + if (h.alpha) h.w * h.h else 0;
    }
};
pub const Decoder = struct {
    selectors: entropy.Selectors,
    pool: [4]tiles.Picture,
    readers: [4]entropy.Reader,
    bands: usize,
    jobs: [31]tiles.Job,
    ready: [31]*const tiles.Picture,
    mask: []u8,
    tail: []const u8,
    count: usize,
    index: usize,
    coded: usize,

    fn open(d: *Decoder, bytes: []const u8, storage: []u8) Invalid!void {
        const h = try Header.parse(bytes);
        if (storage.len < h.size()) return error.Invalid;
        d.count = h.count;
        d.index = 0;
        d.coded = 0;
        d.bands = @min(4, h.padded / 16);
        entropy.unpack(&d.selectors, bytes[16..]);
        var src = bytes[band_offset..];
        for (d.readers[0..d.bands]) |*r| {
            if (src.len < 4) return error.Invalid;
            const len = le32(src);
            src = src[4..];
            if (len < 8 or len > src.len) return error.Invalid;
            r.init(&d.selectors, src[0..len]);
            src = src[len..];
        }
        if (h.alpha != (src.len != 0)) return error.Invalid;
        d.tail = src;
        const area = h.w * h.padded;
        for (0..@min(h.count, 4)) |i| {
            const p = storage.ptr + i * (area * 3 / 2);
            d.pool[i] = .{ p, p + area, p + area + area / 4 };
        }
        d.mask = storage[@min(h.count, 4) * (area * 3 / 2) .. h.size()];
        @memset(d.mask, 0);
        d.plan(h);
    }
    fn job(d: *Decoder, h: Header, i: usize, show: usize, dest: *const tiles.Picture, past: ?*const tiles.Picture, future: ?*const tiles.Picture, q: u32, scale: i32) void {
        d.jobs[i] = .{ .w = h.w, .h = h.padded, .q = q, .scale = scale, .dest = dest, .past = past, .future = future };
        d.ready[show] = dest;
    }
    fn plan(d: *Decoder, h: Header) void {
        const p = &d.pool;
        // Left and right anchors alternate. Midpoints and leaves have their own slots.
        d.job(h, 0, 0, &p[0], null, null, (7 * h.q + 5) / 10, 0);
        var a: usize = 0;
        while (a + 1 < h.count) : (a += 4) {
            const b = @min(h.count - 1, a + 4);
            const m = (a + b) / 2;
            const prev = &p[(a / 4) % 2];
            const next = &p[1 - (a / 4) % 2];
            d.job(h, a + 1, b, next, prev, null, (8 * h.q + 5) / 10, 0);
            if (m > a) d.job(h, a + 2, m, &p[2], prev, next, h.q, @intCast((b - m) / (m - a)));
            const fine = (11 * h.q + 5) / 10;
            if (m > a + 1) d.job(h, a + 3, a + 1, &p[3], prev, &p[2], fine, 1);
            if (b > m + 1) d.job(h, b, b - 1, &p[3], &p[2], next, fine, 1);
        }
    }
    // Return the key picture immediately. Then keep two pictures ahead
    // in coding order, draining pending display frames at the group tail.
    fn limit(d: *const Decoder) usize {
        return @min(d.count, if (d.index == 0) 1 else d.index + 3);
    }
    fn finish(d: *Decoder) Invalid!void {
        if (d.index >= d.count or d.coded != d.limit()) return error.Invalid;
        if (d.mask.len > 0) d.tail = try readAlpha(d.tail, d.mask);
        d.index += 1;
        if (d.index == d.count) {
            if (d.tail.len != 0) return error.Invalid;
            for (d.readers[0..d.bands]) |*r| {
                if (r.coded != 65536 or r.literal != 65536 or r.data.len != 0) return error.Invalid;
            }
        }
    }
};

fn readAlpha(bytes: []const u8, mask: []u8) Invalid![]const u8 {
    var src = bytes;
    var dest = mask;
    while (dest.len != 0) {
        if (src.len == 0) return error.Invalid;
        var op = src[0];
        src = src[1..];
        var n: usize = 32;
        if (op <= 1) {
            if (src.len < 2) return error.Invalid;
            n *= le16(src);
            src = src[2..];
        } else if (op >= 32) {
            if (op >= 64) return error.Invalid;
            n = op - 31;
            op = 1;
        }
        if (n == 0 or n > dest.len) return error.Invalid;
        const out = dest[0..n];
        dest = dest[n..];
        switch (op) {
            0 => {},
            1 => {
                if (src.len < 1) return error.Invalid;
                @memset(out, src[0]);
                src = src[1..];
            },
            2 => {
                if (src.len < 4) return error.Invalid;
                const bits = le32(src);
                for (out, 0..) |*v, i| v.* = 0 -% @as(u8, @intCast((bits >> @intCast(i)) & 1));
                src = src[4..];
            },
            3 => {
                if (src.len < 32) return error.Invalid;
                @memcpy(out, src[0..32]);
                src = src[32..];
            },
            4...10 => {
                const k: u4 = @intCast(op - 3);
                const len = 1 + 4 * @as(usize, k);
                if (src.len < len) return error.Invalid;
                var prev = src[0];
                var have: u4 = 0;
                var acc: u16 = 0;
                var pos: usize = 1;
                for (out) |*v| {
                    if (have < k) {
                        acc |= @as(u16, src[pos]) << have;
                        pos += 1;
                        have += 8;
                    }
                    const diff: u8 = @intCast(acc & ((@as(u16, 1) << k) - 1));
                    acc >>= k;
                    have -= k;
                    prev +%= (diff >> 1) ^ (0 -% (diff & 1));
                    v.* = prev;
                }
                src = src[len..];
            },
            else => return error.Invalid,
        }
    }
    return src;
}

export fn pata_context_size() usize {
    return @sizeOf(Decoder);
}
export fn pata_group_size(b: [*]const u8, n: usize) usize {
    const h = Header.read(b[0..n]) catch return 0;
    return h.length;
}
export fn pata_pixels(b: [*]const u8, n: usize) usize {
    const h = Header.parse(b[0..n]) catch return 0;
    return h.size();
}
export fn pata_open(d: *Decoder, b: [*]const u8, n: usize, p: [*]u8, cap: usize) usize {
    d.open(b[0..n], p[0..cap]) catch return 0;
    return d.bands;
}
export fn pata_pending(d: *const Decoder) bool {
    return d.coded < d.limit();
}
export fn pata_band(d: *Decoder, lane: usize) bool {
    if (lane >= d.bands or d.coded >= d.limit()) return false;
    const job = &d.jobs[d.coded];
    const rows = job.h / 16;
    job.decode(&d.readers[lane], 16 * (rows * lane / d.bands), 16 * (rows * (lane + 1) / d.bands)) catch return false;
    return true;
}
// Advance once after joining all bands. Return 2 for another coded
// picture, 1 for a display frame, or 0 for a corrupt group.
export fn pata_join(d: *Decoder) u32 {
    if (d.coded < d.limit()) d.coded += 1;
    if (d.coded < d.limit()) return 2;
    d.finish() catch return 0;
    return 1;
}
export fn pata_next(d: *Decoder) bool {
    while (d.coded < d.limit()) {
        for (0..d.bands) |i| if (!pata_band(d, i)) return false;
        d.coded += 1;
    }
    d.finish() catch return false;
    return true;
}
export fn pata_plane(d: *const Decoder, i: usize) ?[*]const u8 {
    if (d.index == 0) return null;
    if (i < 3) return d.ready[d.index - 1][i];
    if (i == 3 and d.mask.len != 0) return d.mask.ptr;
    return null;
}
