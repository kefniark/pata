// Export the existing video and movie C interfaces from one shared library.
comptime {
    _ = @import("pata.zig");
    _ = @import("movie.zig");
}
