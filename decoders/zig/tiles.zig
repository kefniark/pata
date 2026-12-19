const px = @import("pixels.zig");
const Reader = @import("entropy.zig").Reader;
const tables = @import("tables.zig");
const Motion = struct {
    x: i32 = 0,
    y: i32 = 0,
    fn moving(m: Motion) u32 {
        return flag(m.x != 0 or m.y != 0);
    }
};
const Info = struct { dc: i32 = 0, count: u32 = 0 };
const Tile = struct {
    mv: Motion = .{},
    mode: u32 = 0,
    coded: u32 = 0,
    blocks: [6]Info = @splat(.{}),
};
fn flag(v: bool) u32 {
    return @intFromBool(v);
}
fn band(v: u32) u32 {
    return tables.scanBand[@min(v, tables.scanBand.len - 1)];
}
fn axis(r: *Reader, x: i32, y: i32, z: i32, ch: u32, bi: u32) !i32 {
    const id = 200 + 16 * (band(@abs(x - y) + @abs(z - y)) + 7 * ch + 14 * bi);
    const median = @min(@max(z, @min(x, y)), @max(x, y));
    return @as(i8, @truncate(median + try r.delta(id)));
}

pub const Picture = [3][*]u8;
pub const Job = struct {
    dest: *const Picture,
    past: ?*const Picture,
    future: ?*const Picture,
    w: usize,
    h: usize,
    q: u32,
    scale: i32,
    // Chroma halves motion with odd offsets rounded away from zero.
    // Coordinates are half-pixel units until the final pointer calculation.
    fn ref(j: *const Job, p: *const Picture, comptime c: usize, tx: usize, ty: usize, m: Motion) px.Ref {
        const s = if (c == 0) 0 else 1;
        const mx = if (c == 0) m.x else (m.x + @as(i32, @intFromBool(m.x > 0))) >> 1;
        const my = if (c == 0) m.y else (m.y + @as(i32, @intFromBool(m.y > 0))) >> 1;
        const x: usize = @min(@as(usize, @intCast(@max(0, @as(i32, @intCast(2 * (tx >> s))) + mx))), 2 * ((j.w - 16) >> s));
        const y: usize = @min(@as(usize, @intCast(@max(0, @as(i32, @intCast(2 * (ty >> s))) + my))), 2 * ((j.h - 16) >> s));
        const w = j.w >> s;
        return .{ .p = p[c] + (y / 2) * w + x / 2, .dx = x & 1, .dy = (y & 1) * w };
    }
    fn predict(j: *const Job, r: *Reader, x: usize, y: usize, cur: *Tile, left: *const Tile, top: *const Tile, diag: Motion) !bool {
        const bi = flag(j.future != null);
        const h = 16 * bi + 8 * flag(left.coded != 0) + 4 * flag(top.coded != 0) + 2 * left.mv.moving() + top.mv.moving();
        if (try r.bit(h) != 0) return false;
        const active = try r.bit(32 + h);
        const f = left.mode + 3 * top.mode + 9 * active;
        if (bi != 0 and try r.bit(64 + f) != 0) cur.mode = 1 + try r.bit(84 + f);
        if (try r.bit(104 + h + 32 * active) != 0) {
            cur.mv.x = try axis(r, left.mv.x, top.mv.x, diag.x, 0, bi);
            cur.mv.y = try axis(r, left.mv.y, top.mv.y, diag.y, 1, bi);
        }
        inline for (0..3) |c| {
            const s = if (c == 0) 0 else 1;
            const w = j.w >> s;
            const dst = j.dest[c] + (y >> s) * w + (x >> s);
            var b: px.Ref = undefined;
            if (cur.mode != 0) b = j.ref(j.future.?, c, x, y, .{ .x = -cur.mv.x * j.scale, .y = -cur.mv.y * j.scale });
            const a = if (cur.mode == 2) b else j.ref(j.past.?, c, x, y, cur.mv);
            px.predict(16 >> s, dst, w, a, b, cur.mode == 1);
        }
        return active != 0;
    }
    // Four luma quadrants followed by U and V. XOR selects the adjacent
    // luma quadrant in the current tile or its left or upper neighbor.
    fn residual(j: *const Job, r: *Reader, x: usize, y: usize, cur: *Tile, left: *const Tile, top: *const Tile) !void {
        const key = flag(j.past == null);
        for (0..6) |idx| {
            const k: u32 = @intCast(idx);
            const c = flag(k >= 4);
            const dx = if (k < 4) k & 1 else 0;
            const dy = if (k < 4) k >> 1 else 0;
            const l = (if (dx != 0) cur else left).blocks[if (k < 4) k ^ 1 else k];
            const t = (if (dy != 0) cur else top).blocks[if (k < 4) k ^ 2 else k];
            const info = &cur.blocks[k];
            const q = if (c == 0) j.q else (6 * j.q + 2) / 5;
            var b: px.Block = @splat(@splat(0));
            if (key != 0) {
                const model = 700 + 16 * (band(@abs(l.dc - t.dc)) + 7 * c);
                info.dc = ((l.dc + t.dc + 1) >> 1) + try r.delta(model);
                if (info.dc < -32768 or info.dc > 32767) return error.Invalid;
                b[0][0] = @floatFromInt(@as(i32, @intCast(q)) * info.dc);
            }
            const ctx = 1000 + ((key * 6 + k) * 4 + flag(l.count != 0) + 2 * flag(t.count != 0)) * 4 + @min(3, cur.coded);
            var dc = true;
            if (try r.bit(ctx) != 0) {
                cur.coded += 1;
                dc = try coefficients(r, &b, info, q, key, c, band(l.count + t.count));
            } else if (info.dc == 0) continue;
            const shift: u5 = @intCast(c);
            const w = j.w >> shift;
            const pos = ((y + 8 * dy) >> shift) * w + ((x + 8 * dx) >> shift);
            px.add(j.dest[if (k < 4) 0 else k - 3] + pos, w, &b, dc);
        }
    }
    pub fn decode(j: *const Job, r: *Reader, first: usize, end: usize) !void {
        var above: [120]Tile = @splat(.{});
        const cols = j.w / 16;
        var y = first;
        while (y < end) : (y += 16) {
            inline for (0..3) |c| {
                const shift = if (c == 0) 0 else 2;
                const start = (y * j.w) >> shift;
                const stop = ((y + 16) * j.w) >> shift;
                const dst = j.dest[c][start..stop];
                if (j.past) |past| @memcpy(dst, past[c][start..stop]) else @memset(dst, 128);
            }
            const edge: Tile = .{};
            var left: *const Tile = &edge;
            for (0..cols) |col| {
                var cur: Tile = .{};
                const top = &above[col];
                const diag = if (y == first) left.mv else above[@min(col + 1, cols - 1)].mv;
                if (j.past == null or try j.predict(r, col * 16, y, &cur, left, top, diag)) {
                    try j.residual(r, col * 16, y, &cur, left, top);
                }
                top.* = cur;
                left = top;
            }
        }
    }
};

fn coefficients(r: *Reader, b: *px.Block, info: *Info, q: u32, key: u32, chroma: u32, density: u32) !bool {
    var j = key;
    var prev: u32 = 0;
    const kind = (key * 2 + chroma) * 7;
    var dense: u32 = @min(3, density);
    while (j < 64) {
        const ctx = (kind + band(j)) * 4 + dense;
        const sym = try r.symbol(ctx);
        const gap = if (sym & 4 != 0) try r.nonzero(1300 + ctx * 16) else 0;
        j += gap;
        if (j >= 64) return error.Invalid;
        var level: u32 = 0;
        if (sym & 2 != 0) {
            const f = (kind + band(j)) * 4 + flag(gap == 0) * (1 + @as(u32, @min(2, prev)));
            level = try r.nonzero(3200 + f * 16);
        }
        const idx = tables.zigzag[j];
        const val: f32 = @floatFromInt(q * (level + 1));
        b[idx / 8][idx % 8] = if (sym & 8 != 0) -val else val;
        info.count += 1;
        if (sym & 1 != 0) return j == 0;
        j += 1;
        prev = level;
        const n = info.count * 5;
        const d = j + 1;
        dense = flag(n >= d) + flag(n >= 2 * d) + flag(n >= 3 * d);
    }
    return error.Invalid;
}
