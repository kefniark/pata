using System;
using System.Buffers.Binary;
using System.IO;
using System.Security.Cryptography;
using Pata;

static class Program
{
    // Three silent frames from the Go encoder, 16x2 at 30000/1001 fps.
    const string Tiny =
        "UEFUTTB1AADpAwAAAwAAACAAAAAAAAAAAAAAANQAAABQQVRBAQAaAxAAAgDUAAAAKQEG2GMA1ApYfaCDA4LRANh5" +
        "AQAAGAYAAAAwABAAAAAAAAAAAGAwMABcBgwGQB8AwikA3AkAAIYBAAAA4AEANABAAAAAAHoAAAA2LGkAvCAAIC3S" +
        "g9lZbdw97aXKl8E0wqVpD1UR6xwcSH8kHumJAP2lPVJJOWc1BruFUKyvGMlEa4dj57S4563JPXqlAtdeMfYOSNtx" +
        "cWxalCK8pOBgKLM+2o3Qtqx5NJyJ1FgZB60Pl1kMrs1NiXBZr0Wu1KExOhZzaw==";

    static void Check(bool valid, [System.Runtime.CompilerServices.CallerLineNumber] int line = 0)
    {
        if (!valid) throw new Exception($"Conformance failure at line {line}");
    }

    static void Throws<T>(Action action) where T : Exception
    {
        try { action(); }
        catch (T) { return; }
        throw new Exception($"Expected {typeof(T).Name}");
    }

    static void Video(Clip clip, string expected)
    {
        using var decoder = clip.At(0);
        var rgba = new byte[clip.Width * clip.Height * 4];
        Throws<ArgumentException>(() => decoder.Read(rgba.AsSpan(1)));
        Throws<ArgumentOutOfRangeException>(() => decoder.Seek(-1));
        Throws<ArgumentOutOfRangeException>(() => decoder.Seek(clip.Frames + 1));
        Check(decoder.Position == 0);
        using var hash = IncrementalHash.CreateHash(HashAlgorithmName.SHA256);
        var probes = new System.Collections.Generic.Dictionary<int, byte[]>();
        for (int i = 0; i < clip.Frames; i++)
        {
            Check(clip.FrameAt(clip.SampleAt(i)) == i);
            Check(clip.FrameAt(clip.SampleAt(i + 1) - 1) == i);
            Check(decoder.Read(rgba));
            // Zig retains the input and pixel addresses across calls.
            if (i == 0) GC.Collect(2, GCCollectionMode.Forced, blocking: true, compacting: true);
            Check(decoder.Position == i + 1);
            hash.AppendData(rgba);
            if (i == 0 || i == 1 || i == 29 || i == 30 || i == 31 || i == clip.Frames - 1)
                probes[i] = (byte[])rgba.Clone();
        }
        Check(!decoder.Read(rgba));
        string actual = Convert.ToHexString(hash.GetHashAndReset());
        if (!actual.Equals(expected, StringComparison.OrdinalIgnoreCase))
            throw new Exception($"RGBA differs from Go, got {actual}");
        Check(clip.FrameAt(clip.Samples) == clip.Frames);
        decoder.Seek(clip.Frames);
        Check(!decoder.Read(out _));
        foreach (var pair in probes)
        {
            decoder.Seek(pair.Key);
            Check(decoder.Read(out Frame frame));
            Check(frame.Y.Length == clip.Width * clip.Height);
            Check(frame.U.Length == frame.Y.Length / 4 && frame.V.Length == frame.U.Length);
            Check(frame.A.IsEmpty || frame.A.Length == frame.Y.Length);
            frame.CopyRgba(rgba);
            Check(rgba.AsSpan().SequenceEqual(pair.Value));
        }
        long before = GC.GetAllocatedBytesForCurrentThread();
        decoder.Seek(1);
        decoder.Seek(0);
        while (decoder.Read(rgba)) { }
        Check(GC.GetAllocatedBytesForCurrentThread() == before);
        decoder.Dispose();
        Throws<ObjectDisposedException>(() => decoder.Seek(0));
        Throws<ObjectDisposedException>(() => decoder.Read(rgba));
    }

    static void Audio(Clip clip)
    {
        var voice = clip.AudioAt(0);
        var pcm = new short[clip.Samples * 2];
        int pos = 0;
        while (pos < pcm.Length)
        {
            int n = voice.Read(pcm.AsSpan(pos, Math.Min(137, pcm.Length - pos)));
            Check(n > 0 && n % 2 == 0);
            pos += n;
            Check(voice.Position == pos / 2);
        }
        Check(voice.Read(pcm) == 0 && clip.AudioAt(clip.Samples).Read(pcm) == 0);
        var bytes = new byte[pcm.Length * 2];
        for (int i = 0; i < pcm.Length; i++)
            BinaryPrimitives.WriteInt16LittleEndian(bytes.AsSpan(2 * i), pcm[i]);
        Check(Convert.ToHexString(SHA256.HashData(bytes)) == "5FBE13DE730795EC0105A5FD9C06F95D12F34844DB4C5B656DF6EE4BDD640228");
        Span<short> buffer = stackalloc short[257];
        long before = GC.GetAllocatedBytesForCurrentThread();
        for (int group = 1; group <= clip.Groups; group++)
        {
            long at = clip.SampleAt(group * Clip.GroupFrames) - 51;
            voice.Seek(at);
            int n = voice.Read(buffer);
            Check(n == (group == clip.Groups ? 102 : 256));
            Check(buffer.Slice(0, n).SequenceEqual(pcm.AsSpan((int)at * 2, n)));
        }
        Check(GC.GetAllocatedBytesForCurrentThread() == before);
        Console.WriteLine("Paku PCM and audio seeking passed");
    }

    static void Main()
    {
        var bytes = Convert.FromBase64String(Tiny);
        var tiny = Clip.Open(bytes);
        Check(tiny.Width == 16 && tiny.Height == 2 && tiny.Frames == 3 && tiny.Samples == 4805);
        Check(!tiny.HasAudio && !tiny.HasAlpha);
        Throws<InvalidOperationException>(() => tiny.AudioAt(0));
        Video(tiny, "8f63427a7adf06af71ae5209a8d4097616ef3a9fd6493f4cb7b5240c0cf03793");

        for (int n = 0; n < bytes.Length; n++)
            Throws<InvalidDataException>(() => Clip.Open(bytes[..n]));
        foreach (int index in new[] { 0, 11, 16, 24, 28, 32, 36, 39, 41, 43, 44, 121 })
        {
            var corrupt = (byte[])bytes.Clone();
            corrupt[index] ^= 128;
            Throws<InvalidDataException>(() => { using var d = Clip.Open(corrupt).At(0); d.Read(out _); });
        }

        var movie = File.ReadAllBytes("site/assets/flight.pata");
        var clip = Clip.Open(movie);
        Check(clip.HasAudio && clip.HasAlpha && clip.Frames == 240 && clip.Samples == 480000);
        Video(clip, "c9eb8b32699f4bf3552b3ad0f86a8baab3c8bb3c56f6c99327d5b022fc99d7c4");
        Audio(clip);
        Console.WriteLine("C# video, seeking and allocation checks passed");
    }
}
