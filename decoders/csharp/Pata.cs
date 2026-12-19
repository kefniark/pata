// .NET Standard 2.1 bindings to the Zig decoder. Ship the matching pata_native library.
#nullable enable
using System;
using System.Buffers.Binary;
using System.IO;
using System.Runtime.InteropServices;
using Microsoft.Win32.SafeHandles;
using static System.Math;

namespace Pata
{
    // decoders/zig/pata.h and movie.h. size_t is pointer-sized and C bool is one byte.
    internal static class Native
    {
        private const string Lib = "pata_native";
        private const CallingConvention C = CallingConvention.Cdecl;

        [DllImport(Lib, CallingConvention = C)] internal static extern ulong patm_size(byte[] data, nuint size);
        [DllImport(Lib, CallingConvention = C)] internal static extern byte patm_has_audio(byte[] data);
        [DllImport(Lib, CallingConvention = C)] internal static extern ulong patm_sample(byte[] data, uint frame);
        [DllImport(Lib, CallingConvention = C)] internal static extern uint patm_frame(byte[] data, ulong sample);
        [DllImport(Lib, CallingConvention = C)] internal static extern nuint patm_audio(byte[] data, uint group,
            ref byte packet, nuint size, [Out] short[] pcm, nuint capacity);
        [DllImport(Lib, CallingConvention = C)] internal static extern nuint pata_context_size();
        [DllImport(Lib, CallingConvention = C)] internal static extern nuint pata_pixels(ref byte group, nuint size);
        [DllImport(Lib, CallingConvention = C)] internal static extern nuint pata_open(Context ctx, IntPtr group,
            nuint size, IntPtr pixels, nuint capacity);
        [DllImport(Lib, CallingConvention = C)] internal static extern byte pata_next(Context ctx);
        [DllImport(Lib, CallingConvention = C)] internal static extern IntPtr pata_plane(Context ctx, nuint plane);
    }

    /// <summary>Indexed .pata movie. Keep the input bytes unchanged for the lifetime of all cursors.</summary>
    public sealed class Clip
    {
        public const int GroupFrames = 30, AudioHz = 48000;
        internal readonly byte[] Data;
        internal readonly int PixelBytes;
        public int Width { get; }
        public int Height { get; }
        public int Frames { get; }
        public int Numerator { get; }
        public int Denominator { get; }
        public int Groups => (Frames + GroupFrames - 1) / GroupFrames;
        public bool HasAudio { get; }
        public bool HasAlpha { get; }
        public long Samples { get; }

        internal static InvalidDataException Invalid() => new InvalidDataException("Invalid Pata movie");
        private int I32(int offset) => BinaryPrimitives.ReadInt32LittleEndian(Data.AsSpan(offset));

        /// <summary>Validate the index and video headers. Payloads are decoded on demand.</summary>
        public static Clip Open(byte[] data) => new Clip(data);

        private Clip(byte[] data)
        {
            Data = data ?? throw new ArgumentNullException(nameof(data));
            if (data.Length < 32 || Native.patm_size(data, (nuint)data.Length) != (ulong)data.Length) throw Invalid();
            Numerator = I32(4);
            Denominator = I32(8);
            Frames = I32(12);
            Samples = SampleAt(Frames);
            HasAudio = Native.patm_has_audio(data) != 0;
            for (int i = 0; i < Groups; i++)
            {
                int pos = Packet(i, false, out int size);
                int pixels = checked((int)Native.pata_pixels(ref data[pos], (nuint)size));
                if (pixels == 0 || data[pos + 7] != Min(GroupFrames, Frames - i * GroupFrames)) throw Invalid();
                int w = BinaryPrimitives.ReadUInt16LittleEndian(data.AsSpan(pos + 8));
                int h = BinaryPrimitives.ReadUInt16LittleEndian(data.AsSpan(pos + 10));
                if (i != 0 && (w != Width || h != Height)) throw Invalid();
                Width = w;
                Height = h;
                HasAlpha |= data[pos + 6] >= 128;
                PixelBytes = Max(PixelBytes, pixels);
            }
        }

        // patm_size validated contiguous segments and the complete file length.
        internal int Packet(int group, bool audio, out int length)
        {
            int entry = 16 + 16 * group;
            int offset = I32(entry), sound = I32(entry + 8);
            length = audio ? sound : I32(entry + 12);
            int pos = audio ? offset : offset + sound;
            if (pos < 0 || length <= 0 || length > Data.Length - pos) throw Invalid();
            return pos;
        }

        public long SampleAt(int frame)
        {
            if (frame < 0 || frame > Frames) throw new ArgumentOutOfRangeException(nameof(frame));
            return (long)Native.patm_sample(Data, (uint)frame);
        }

        public int FrameAt(long sample)
        {
            if (sample < 0 || sample > Samples) throw new ArgumentOutOfRangeException(nameof(sample));
            return (int)Native.patm_frame(Data, (ulong)sample);
        }

        /// <summary>Create a video cursor. Dispose it when playback ends.</summary>
        public Decoder At(int frame) => new Decoder(this, frame);
        public Audio AudioAt(long sample) => new Audio(this, sample);
    }

    // Zig holds input and picture pointers between calls. Pin both arrays until
    // the last native call completes, even if the caller forgets to dispose.
    internal sealed class Context : SafeHandleZeroOrMinusOneIsInvalid
    {
        private GCHandle input, output;
        private readonly byte[] pixels;

        internal Context(Clip clip) : base(true)
        {
            pixels = new byte[clip.PixelBytes];
            SetHandle(Marshal.AllocHGlobal(checked((int)Native.pata_context_size())));
            try
            {
                input = GCHandle.Alloc(clip.Data, GCHandleType.Pinned);
                output = GCHandle.Alloc(pixels, GCHandleType.Pinned);
            }
            catch { Dispose(); throw; }
        }

        internal void Open(int pos, int length)
        {
            if (Native.pata_open(this, input.AddrOfPinnedObject() + pos, (nuint)length,
                output.AddrOfPinnedObject(), (nuint)pixels.Length) == 0) throw Clip.Invalid();
        }

        internal ReadOnlySpan<byte> Plane(nuint index, int size)
        {
            IntPtr p = Native.pata_plane(this, index);
            if (p == IntPtr.Zero) return default;
            int offset = checked((int)(p.ToInt64() - output.AddrOfPinnedObject().ToInt64()));
            return pixels.AsSpan(offset, size);
        }

        protected override bool ReleaseHandle()
        {
            Marshal.FreeHGlobal(handle);
            if (input.IsAllocated) input.Free();
            if (output.IsAllocated) output.Free();
            return true;
        }
    }

    /// <summary>Single-owner display cursor. Seek and read reuse the same native context.</summary>
    public sealed class Decoder : IDisposable
    {
        private readonly Clip clip;
        private readonly Context context;
        public int Position { get; private set; }

        internal Decoder(Clip movie, int frame)
        {
            clip = movie;
            context = new Context(clip);
            try { Seek(frame); }
            catch { Dispose(); throw; }
        }

        public void Dispose() => context.Dispose();

        public void Seek(int frame)
        {
            if (context.IsClosed) throw new ObjectDisposedException(nameof(Decoder));
            if (frame < 0 || frame > clip.Frames) throw new ArgumentOutOfRangeException(nameof(frame));
            Position = frame == clip.Frames ? frame : frame - frame % Clip.GroupFrames;
            while (Position < frame) Advance();
        }

        private void Advance()
        {
            if (Position % Clip.GroupFrames == 0)
            {
                int pos = clip.Packet(Position / Clip.GroupFrames, false, out int size);
                context.Open(pos, size);
            }
            if (Native.pata_next(context) == 0)
            {
                // The native decoder cannot resume a partially decoded frame.
                Dispose();
                throw Clip.Invalid();
            }
            Position++;
        }

        public bool Read(out Frame frame)
        {
            if (context.IsClosed) throw new ObjectDisposedException(nameof(Decoder));
            frame = default;
            if (Position == clip.Frames) return false;
            Advance();
            frame = new Frame(context, clip.Width, clip.Height);
            return true;
        }

        public bool Read(Span<byte> rgba)
        {
            if (rgba.Length < clip.Width * clip.Height * 4) throw new ArgumentException("RGBA buffer too short", nameof(rgba));
            if (!Read(out Frame frame)) return false;
            frame.CopyRgba(rgba);
            return true;
        }
    }

    /// <summary>48 kHz stereo cursor. Decode ahead of the mixer, one Paku packet at a time.</summary>
    public sealed class Audio
    {
        private readonly Clip clip;
        private readonly short[] pcm;
        private int offset, end;
        public long Position { get; private set; }

        internal Audio(Clip movie, long sample)
        {
            if (!movie.HasAudio) throw new InvalidOperationException("Movie has no soundtrack");
            clip = movie;
            // Absolute sample boundaries can differ by one pair at fractional rates.
            pcm = new short[2 * (clip.SampleAt(Min(clip.Frames, Clip.GroupFrames)) + 1)];
            Seek(sample);
        }

        public void Seek(long sample)
        {
            if (sample < 0 || sample > clip.Samples) throw new ArgumentOutOfRangeException(nameof(sample));
            Position = sample;
            offset = end = 0;
        }

        /// <summary>Write complete stereo pairs. Returns the number of PCM16 values written.</summary>
        public int Read(Span<short> dst)
        {
            int written = 0;
            while (dst.Length - written >= 2 && Position < clip.Samples)
            {
                if (offset == end)
                {
                    int group = clip.FrameAt(Position) / Clip.GroupFrames;
                    int pos = clip.Packet(group, true, out int size);
                    end = (int)Native.patm_audio(clip.Data, (uint)group, ref clip.Data[pos],
                        (nuint)size, pcm, (nuint)pcm.Length);
                    if (end == 0) throw Clip.Invalid();
                    offset = (int)(Position - clip.SampleAt(group * Clip.GroupFrames)) * 2;
                }
                int n = Min(end - offset, (dst.Length - written) & ~1);
                pcm.AsSpan(offset, n).CopyTo(dst.Slice(written));
                offset += n;
                written += n;
                Position += n / 2;
            }
            return written;
        }
    }

    /// <summary>Borrowed YUV420 planes, valid until the next read or seek. Empty alpha means opaque.</summary>
    public readonly ref struct Frame
    {
        public readonly int Width, Height;
        public readonly ReadOnlySpan<byte> Y, U, V, A;

        internal Frame(Context context, int w, int h)
        {
            Width = w;
            Height = h;
            Y = context.Plane(0, w * h);
            U = context.Plane(1, w * h / 4);
            V = context.Plane(2, w * h / 4);
            A = context.Plane(3, w * h);
        }

        /// <summary>Write straight RGBA32.</summary>
        public void CopyRgba(Span<byte> dst)
        {
            if (dst.Length < Width * Height * 4) throw new ArgumentException("RGBA buffer too short", nameof(dst));
            for (int y = 0; y < Height; y++)
            {
                int output = y * Width * 4;
                for (int x = 0; x < Width; x += 2)
                {
                    int chroma = (y / 2) * (Width / 2) + x / 2;
                    int u = U[chroma] - 128, v = V[chroma] - 128;
                    int r = 409 * v, g = -100 * u - 208 * v, b = 516 * u;
                    for (int i = y * Width + x, end = i + 2; i < end; i++)
                    {
                        byte a = A.IsEmpty ? (byte)255 : A[i];
                        int l = 298 * (Y[i] - 16) + 128;
                        dst[output++] = (byte)(a == 0 ? 0 : Clamp((l + r) >> 8, 0, 255));
                        dst[output++] = (byte)(a == 0 ? 0 : Clamp((l + g) >> 8, 0, 255));
                        dst[output++] = (byte)(a == 0 ? 0 : Clamp((l + b) >> 8, 0, 255));
                        dst[output++] = a;
                    }
                }
            }
        }
    }
}
