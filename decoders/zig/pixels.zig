// The float32 operation order and ties-to-even rounding are part of PATA v1.
const F = @Vector(8, f32);
const I = @Vector(8, i32);
const B = @Vector(8, u8);
pub const Block = [8][8]f32;
fn weight(comptime x: f32) F {
    return @splat(x);
}
fn inverse(src: Block) Block {
    const r = weight(0.4903926402);
    const s = weight(0.415734806);
    const t = weight(0.2777851165);
    const u = weight(0.097545161);
    const c2 = weight(0.461939766);
    const c6 = weight(0.191341716);
    const c0 = weight(0.353553390593);
    const x0: F = src[0];
    const x1: F = src[1];
    const x2: F = src[2];
    const x3: F = src[3];
    const x4: F = src[4];
    const x5: F = src[5];
    const x6: F = src[6];
    const x7: F = src[7];
    const a = x1 * r + x3 * s + (x5 * t + x7 * u);
    const b = x1 * s - x3 * u - (x5 * r + x7 * t);
    const d = x1 * t - x3 * r + (x5 * u + x7 * s);
    const e = x1 * u - x3 * t + (x5 * s - x7 * r);
    const z = (x0 + x4) * c0;
    const y = (x0 - x4) * c0;
    const j = x2 * c2 + x6 * c6;
    const k = x2 * c6 - x6 * c2;
    return .{ z + j + a, y + k + b, y - k + d, z - j + e, z - j - e, y - k - d, y + k - b, z + j - a };
}
inline fn transpose(src: Block) Block {
    var out: Block = undefined;
    inline for (0..8) |y| {
        inline for (0..8) |x| out[y][x] = src[x][y];
    }
    return out;
}
pub fn add(dst: [*]u8, w: usize, block: *const Block, dc: bool) void {
    if (dc) {
        const bias: i16 = @truncate((@as(i32, @intFromFloat(block[0][0])) + 4) >> 3);
        const S = @Vector(8, i16);
        for (0..8) |i| {
            const p = dst[i * w ..][0..8];
            const v: S = @intCast(@as(B, p.*));
            const sum = v +% @as(S, @splat(bias));
            p.* = @as(B, @intCast(@max(@as(S, @splat(0)), @min(@as(S, @splat(255)), sum))));
        }
        return;
    }
    // After two column transforms, return to row order. Biasing clipped
    // values by 2^23 leaves the rounded pixel in the low byte.
    const residual = transpose(inverse(transpose(inverse(block.*))));
    inline for (0..8) |i| {
        const p = dst[i * w ..][0..8];
        const v: F = @floatFromInt(@as(I, @intCast(@as(B, p.*))));
        const sum = v + @as(F, residual[i]);
        const bits: @Vector(8, u32) = @bitCast(@min(@max(sum, weight(0)), weight(255)) + weight(8388608));
        p.* = @as(B, @truncate(bits));
    }
}
pub const Ref = struct {
    p: [*]const u8,
    dx: usize,
    dy: usize,
    inline fn row(a: Ref, comptime n: usize, i: usize) @Vector(n, u8) {
        const p = a.p + i;
        const v: @Vector(n, u8) = p[0..n].*;
        if (a.dx | a.dy == 0) return v;
        return avg(n, avg(n, v, p[a.dx..][0..n].*), avg(n, p[a.dy..][0..n].*, p[a.dx + a.dy ..][0..n].*));
    }
};
inline fn avg(comptime n: usize, a: @Vector(n, u8), b: @Vector(n, u8)) @Vector(n, u8) {
    const U = @Vector(n, u16);
    return @truncate((@as(U, a) + @as(U, b) + @as(U, @splat(1))) >> @splat(1));
}
pub fn predict(comptime n: usize, dst: [*]u8, w: usize, a: Ref, b: Ref, blend: bool) void {
    for (0..n) |y| {
        const i = y * w;
        const v = a.row(n, i);
        dst[i..][0..n].* = if (blend) avg(n, v, b.row(n, i)) else v;
    }
}
