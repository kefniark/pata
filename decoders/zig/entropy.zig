const tables = @import("tables.zig");
const bank = @embedFile("bank.bin");
const Invalid = error{Invalid};
pub inline fn le16(b: []const u8) u32 {
    return @as(u32, b[0]) | (@as(u32, b[1]) << 8);
}
pub inline fn le32(b: []const u8) u32 {
    return le16(b) | (le16(b[2..]) << 16);
}

pub const Selectors = [112]u8;
pub const selector_bytes = @sizeOf(Selectors) * 5 / 8;

// The first band length supplies the unused high bits of the final load.
pub fn unpack(selectors: *Selectors, book: []const u8) void {
    for (selectors, 0..) |*v, i| {
        const shift: u5 = @intCast((i * 5) % 8);
        v.* = @intCast((le16(book[i * 5 / 8 ..]) >> shift) & 31);
    }
}

pub const Reader = struct {
    prob: @TypeOf(tables.initial),
    coded: u32,
    literal: u32,
    data: []const u8,
    selectors: *const Selectors,
    pub fn init(r: *Reader, selectors: *const Selectors, bytes: []const u8) void {
        r.prob = tables.initial;
        r.coded = le32(bytes);
        r.literal = le32(bytes[4..]);
        r.data = bytes[8..];
        r.selectors = selectors;
    }
    inline fn refill(r: *Reader, x: u32) Invalid!u32 {
        if (x >= 65536) return x;
        if (r.data.len < 2) return error.Invalid;
        const v = le16(r.data);
        r.data = r.data[2..];
        return (x << 16) | v;
    }
    // The low three bits hold the token. Bit 3 carries the sign.
    pub inline fn symbol(r: *Reader, ctx: usize) Invalid!u32 {
        const x = r.coded;
        const i = 3 * (@as(usize, r.selectors[ctx]) * 128 + (x & 127));
        r.coded = try r.refill((x >> 8) * bank[i] + bank[i + 1]);
        return @as(u32, bank[i + 2]) | ((x >> 4) & 8);
    }
    pub inline fn bit(r: *Reader, id: usize) Invalid!u32 {
        const p: u32 = r.prob[id];
        const x = r.coded;
        const slot = x & 16383;
        const cut = (x >> 14) * p;
        const one = slot >= p;
        r.prob[id] = @intCast(if (one) p - p / 32 else p + (16384 - p) / 32);
        r.coded = try r.refill(if (one) x - cut - p else cut + slot);
        return @intFromBool(one);
    }
    pub fn nonzero(r: *Reader, id: usize) Invalid!u32 {
        if (try r.bit(id + 1) == 0) return 1 + try r.bit(id + 10);
        var k: u32 = 2;
        while (try r.bit(id + @min(k, 8)) != 0) {
            k += 1;
            if (k > 15) return error.Invalid;
        }
        const prefix = 2 + try r.bit(id + 9 + @min(k, 3));
        const shift: u5 = @intCast(k - 1);
        const x = r.literal;
        r.literal = try r.refill(x >> shift);
        return ((prefix << shift) | (x & ((@as(u32, 1) << shift) - 1))) - 1;
    }
    pub fn delta(r: *Reader, id: usize) Invalid!i32 {
        if (try r.bit(id) == 0) return 0;
        const v: i32 = @intCast(try r.nonzero(id));
        return if (try r.bit(id + 13) == 0) v else -v;
    }
};
