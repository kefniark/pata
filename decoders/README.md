# The Go decoder

A `.pata` file starts with an index. Each entry points to an optional Paku
audio packet and one independent video group. The index lets you seek to a
group without decoding earlier groups. A video group begins with a key
picture and contains the information needed to reconstruct its other frames.

Use trusted game assets. For the byte layout, see the [format specification](../site/specification.md).
For other languages, see the [decoder ports](../site/decoders.md).

## Choose an entry point

| Input and goal | Go API | Who controls presentation? |
| --- | --- | --- |
| In-memory file, seeking or synchronized sound | `Open`, then `Clip.VideoAt` and optionally `Clip.AudioAt` | `Video.Poll` follows the clock you supply |
| In-memory file or raw groups, video only | `NewPlayer` or `NewBufferedPlayer` | Each successful `Player.Poll` gives you the next frame |
| Sequential file, including an HTTP body | `NewReader`, then `Reader.Next` and `Decoder.DecodeGroup` | Your callback runs synchronously |
| In-memory video, every frame needed | `VideoGroups` and `Decoder.DecodeGroup` | Your callback runs synchronously |

For game loop integration, see [polling](../GUIDE.md#polling-on-the-game-thread)
and [audio synchronization](../PLAYBACK.md#go). To try both synchronous
[examples](../example_test.go) from the repository root, use Go 1.27.4 and run

```sh
GOEXPERIMENT=simd CGO_ENABLED=0 go test -run '^Example' -v .
```

## Decode a video track

Create one decoder per stream and reuse it across groups. The following
function accepts an indexed file or concatenated raw groups and numbers
the frames continuously, including a short last group.

```go
func decodeVideo(data []byte, show func(int, pata.Frame) error) error {
    dec, err := pata.New(2)
    if err != nil {
        return err
    }
    defer dec.Close()

    frame := 0
    for group, err := range pata.VideoGroups(data) {
        if err != nil {
            return err
        }
        err = dec.DecodeGroup(group, func(_ int, f pata.Frame) error {
            err := show(frame, f)
            frame++
            return err
        })
        if err != nil {
            return err
        }
    }
    return nil
}
```

`DecodeGroup` takes exactly one raw group. Its callback index starts at zero
in each group. Indexed files have 30 frames per group except for the final
group, which can be shorter. Standalone raw groups allow 1 to 31 frames.

When streaming, `NewReader` reads the header and index first. `Next` returns
video and audio slices that it can overwrite on the next read. Finish
decoding or copy both slices before advancing. Keep reads off the game
thread because they can block, including the last check for end of file.

## Own the right buffers

A `Frame` is a view of read-only, tightly packed 8-bit planes. For a
1280×720 frame, Y has 720 rows of 1280 bytes. U and V each have 360 rows
of 640 bytes. A has the same dimensions as Y when present. A nil alpha
plane means the entire frame is opaque.

| How the frame arrived | Y, U and V stay valid | A stays valid |
| --- | --- | --- |
| `New` or a zero-value `Decoder` | Through this callback | Through this callback |
| `NewBufferedDecoder` | Through the next two callbacks, even across groups | Through this callback |
| `Player.Poll` or `Video.Poll`, including buffered playback | Through this callback | Through this callback |

Copying a `Frame` copies its slice headers. If your renderer reads pixels
later, copy the planes into storage you own or convert inside the callback.
`Frame.PremultipliedRGBA` writes into a reusable `4 * Width * Height` byte
buffer for Ebitengine. `Frame.StraightRGBA` writes unassociated color for
export. Both assume limited-range BT.601.

Keep input bytes immutable throughout decoding. The bytes passed to `Open`
must outlive the clip and all of its cursors and players. Close players even when
stopping early. Calling `Close` from a frame callback returns `ErrBusy`.

## Timing and errors

- `NewPlayer` can present the first frame as soon as it decodes.
  `NewBufferedPlayer` waits for two decoded frames or the end of the stream.
  Both report `(false, nil)` when no frame is ready. Draw the previous texture
  and try again on another tick. A clean end returns `io.EOF`.
- `Video.Poll` takes the audible position in stereo PCM frames at 48 kHz.
  One stereo pair advances the clock by one tick. Use the position the
  device has played, accounting for audio still queued. For silent clips,
  convert elapsed time to the same clock. Late frames may be decoded
  without being shown. Hold the position to pause and reopen the cursors
  to seek backward.
- `DecodeGroup` returns a callback error immediately. A malformed group
  can also fail after delivering frames, including the last one. Always
  check the return value. A standard decoder can resume at another
  independent group. Close and replace a `NewBufferedDecoder` after an
  error because its picture slots may no longer be in reuse order.

## Follow one group through the code

1. **Read the index.** [file.go](../file.go) separates the `PATM` file
   from its raw `PATA` groups. In [decoder.go](../decoder.go), `open`
   checks dimensions, quantization and frame count. It unpacks the shared
   table selectors and gives each horizontal band its own entropy reader.
2. **Plan the references.** `frameStore.plan` records jobs in coding order
   and output slots in display order. For five frames the jobs run in
   order `0, 4, 2, 1, 3`. Frame 2 needs 0 and 4, then frame 1 can use 0
   and 2. The first callback needs only frame 0. The second can require
   three reconstructions, which explains the extra work near group starts.
   Four pictures suffice for ordinary decoding. A fifth lets buffered
   decoding delay reuse while the game still holds earlier frames.
3. **Split the work.** Each picture has up to four bands of complete
   16-pixel tile rows. The caller counts as one worker. It processes the
   first band and can take queued bands while waiting for the others.
   The decoder joins every band before using a picture as a reference.
   Workers never invoke the display callback.
4. **Read symbols.** [entropy.go](../entropy.go) maintains two rANS states
   per band. One decodes adaptive binary decisions and coefficient tokens.
   The other supplies literal bits. They share a stream of 16-bit refill
   words. Probabilities start from [tables.go](../tables.go) and persist
   across pictures within the group. The 112 selectors choose among 32
   fixed token tables in [bank.bin](bank.bin).
5. **Reconstruct pixels.** A tile row starts at 128 for a key picture or
   as a copy of the past reference. Skipped tiles keep that copy.
   [tiles.go](../tiles.go) predicts motion from neighbors, samples
   references at half-pixel positions and adds residuals for four 8×8
   luma blocks and two chroma blocks. DC-only blocks need a uniform
   correction. Other blocks use two SIMD inverse transform passes.
6. **Present and recycle.** The decoder crops padding from the plane views
   and applies lossless alpha in display order. A skipped alpha span keeps
   the previous mask pixels. The mask starts clear in every new group.
   After the last callback all band bytes and alpha bytes must be consumed
   and both rANS states must equal `ansBase` (65,536). Only then
   does the decoder carry the free slots forward to the next group.

[player.go](../player.go) wraps this same path for background playback.
Its two-slot queue copies alpha for each pending frame and borrows the
longer-lived color planes. [rgba.go](../rgba.go) handles optional pixel
conversion outside the group decoder.
