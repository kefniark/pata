// Command pata encodes and decodes game video assets.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/kefniark/pata"
)

const usage = `Usage: pata encode <video | directory | -> [--size WxH] [--fps N[/D]] [--rgba] [--audio | --no-audio] [-o path] [--force]
       pata decode <file.pata | directory | -> [--workers N] [--rgba | --audio] [-o path] [--force]

With ffmpeg on PATH, encode MP4, MOV, WebM, MKV, AVI, M4V, MPG, MPEG and MXF
files directly. The first audio track is included automatically.
Read .y4m, .y4m.gz and raw .yuv or .rgba (--size) without FFmpeg.
Decode trusted .pata assets to 8-bit planar YUV420 by default.
Use --rgba to retain transparency when decoding.
Every .pata file includes a frame rate and seek index.

  -o, --output PATH   Write to a file, directory or - for stdout
      --no-audio      Omit the soundtrack when encoding
      --audio         Decode 48 kHz stereo PCM16LE (.s16le), or require an
                      audio track when encoding a media file
      --fps N[/D]     Frame rate for raw input with --size (default 30)
      --force         Replace existing output files
      --size WxH      Set raw frame dimensions (e.g. 320x180)
      --rgba          Read straight RGBA with --size or decode to straight .rgba
                      Raw .rgba input files select this automatically
      --workers N     Decode with 1 to 4 workers (default 1)
  -h, --help          Show this help

Width must be a multiple of 16 and height even, up to 1920x1088.
Supply one or more complete progressive frames.

Files go beside their sources by default. Directories are scanned
recursively and keep their folder structure. End a new directory path
with a slash. Use - for stdin (Y4M, raw with --size, or Pata). Without
-o, stdin produces binary stdout. Options can go before or after the
input. Use -- before a name starting with a dash.

Examples:
  pata encode intro.mp4
  pata encode background.mp4 --no-audio
  pata decode intro.pata --audio -o music.s16le
  pata encode loop.y4m
  pata encode videos/ -o assets/
  pata encode --size 320x180 --fps 60000/1001 loop.yuv
  pata encode spark.rgba --size 320x180
  pata decode spark.pata --rgba -o preview.rgba
  ffmpeg -i scene.mov -pix_fmt yuv420p -f yuv4mpegpipe - | pata encode - -o scene.pata
  pata decode intro.pata --workers 4 -o preview.yuv
`

var errUsage = errors.New("try 'pata --help' for examples")

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "pata:", err)
		if errors.Is(err, errUsage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

type options struct {
	input, output                     string
	help, force, rgba, audio, noAudio bool
	rate                              pata.Rate
	width, height                     int
	workers                           int // zero for encoding
}

func parse(args []string) (options, error) {
	var o options
	if len(args) == 0 {
		return o, errors.New("expected encode or decode")
	}
	switch args[0] {
	case "help", "-h", "--help":
		o.help = true
		return o, nil
	case "encode":
	case "decode":
		o.workers = 1
	default:
		return o, fmt.Errorf("unknown command %q", args[0])
	}

	positional := false
	seen := make(map[string]bool)
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if arg == "" {
			return o, errors.New("empty path")
		}
		if positional || arg == "-" || arg[0] != '-' {
			if o.input != "" {
				return o, fmt.Errorf("unexpected argument %q, use a directory for multiple files", arg)
			}
			o.input = arg
			continue
		}
		if arg == "--" {
			positional = true
			continue
		}
		key, value, hasValue := strings.Cut(arg, "=")
		if key == "-o" {
			key = "--output"
		}
		if seen[key] {
			return o, fmt.Errorf("specify %s only once", key)
		}
		seen[key] = true
		switch key {
		case "--output", "--size", "--workers", "--fps":
			if !hasValue && i+1 < len(args) {
				i++
				value = args[i]
				if strings.HasPrefix(value, "-") && value != "-" {
					value = ""
				}
			}
			if value == "" {
				return o, fmt.Errorf("%s needs a value", key)
			}
		default:
			if hasValue {
				return o, fmt.Errorf("%s does not take a value", key)
			}
		}
		switch key {
		case "-h", "--help":
			o.help = true
			return o, nil
		case "--no-audio":
			o.noAudio = true
		case "--fps":
			n, d, frac := strings.Cut(value, "/")
			if !frac {
				d = "1"
			}
			o.rate.Num, _ = strconv.Atoi(n)
			o.rate.Den, _ = strconv.Atoi(d)
			if !o.rate.Valid() {
				return o, errors.New("--fps expects a rate from 1 to 240, such as 30 or 60000/1001")
			}
		case "--audio":
			o.audio = true
		case "--rgba":
			o.rgba = true
		case "--force":
			o.force = true
		case "--output":
			o.output = value
		case "--size":
			if o.workers != 0 {
				return o, fmt.Errorf("%s is only for encode", key)
			}
			w, h, _ := strings.Cut(strings.ToLower(value), "x")
			o.width, _ = strconv.Atoi(w)
			o.height, _ = strconv.Atoi(h)
			if err := checkSize(o.width, o.height); err != nil {
				return o, fmt.Errorf("--size expects WxH (e.g. 320x180): %w", err)
			}
		case "--workers":
			if o.workers == 0 {
				return o, errors.New("--workers is only for decode")
			}
			o.workers, _ = strconv.Atoi(value)
			if o.workers < 1 || o.workers > 4 {
				return o, errors.New("--workers expects 1 to 4")
			}
		default:
			return o, fmt.Errorf("unknown option %q", arg)
		}
	}
	if o.noAudio && (o.audio || o.workers != 0) {
		return o, errors.New("--no-audio is only for encode and conflicts with --audio")
	}
	if o.rate.Valid() && o.width == 0 {
		return o, errors.New("--fps requires raw input with --size")
	}
	if o.audio && (o.rgba || o.width != 0 || o.workers == 0 && o.input == "-") {
		return o, errors.New("--audio needs a media file to encode or a movie to decode and cannot be combined with --size or --rgba")
	}
	if o.rgba && o.workers == 0 && o.width == 0 {
		return o, errors.New("encoding raw --rgba requires --size WxH")
	}
	if o.input == "" {
		return o, errors.New("missing input, specify a file, directory or - for stdin")
	}
	if o.input == "-" && o.output == "" {
		o.output = "-"
	}
	if o.output == "-" && o.force {
		return o, errors.New("--force requires a file destination")
	}
	return o, nil
}

func run(args []string, in io.Reader, out io.Writer) error {
	o, err := parse(args)
	if err != nil {
		return fmt.Errorf("%v\n%w", err, errUsage)
	}
	if o.help {
		_, err := io.WriteString(out, usage)
		return err
	}
	dir, jobs, err := o.plan()
	if err != nil {
		return err
	}
	if o.output == "-" {
		if f, ok := out.(*os.File); ok && isDevice(f) {
			return errors.New("refusing to send binary video to a device, use -o or redirect stdout")
		}
		_, err := o.convert(o.input, in, out)
		if err != nil {
			return fmt.Errorf("%s -> stdout: %w", o.input, err)
		}
		return nil
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	for _, j := range jobs {
		if err := checkOutput(root, j.dst, o.force); err != nil {
			return err
		}
	}
	for _, j := range jobs {
		dst := filepath.Join(dir, j.dst)
		s, err := o.save(root, j, in)
		if err != nil {
			return fmt.Errorf("%s -> %s: %w", j.src, dst, err)
		}
		file, err := root.Stat(j.dst)
		if err != nil {
			return err
		}
		description := s.String()
		if o.audio && o.workers != 0 {
			description = fmt.Sprintf("48 kHz stereo, %d sample pairs", file.Size()/4)
		}
		if _, err := fmt.Fprintf(out, "%s -> %s (%s, %d bytes)\n", j.src, dst, description, file.Size()); err != nil {
			return fmt.Errorf("reporting completed output %s: %w", dst, err)
		}
	}
	return nil
}

func isDevice(f *os.File) bool {
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(info, null)
}
