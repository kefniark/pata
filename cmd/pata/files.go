package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type job struct{ src, dst string }

func (o options) formats() (inputs []string, output string) {
	switch {
	case o.audio && o.workers == 0:
		return ffmpegExtensions, ".pata"
	case o.audio:
		return []string{".pata"}, ".s16le"
	case o.workers != 0 && o.rgba:
		return []string{".pata"}, ".rgba"
	case o.workers != 0:
		return []string{".pata"}, ".yuv"
	case o.rgba:
		return []string{".rgba"}, ".pata"
	case o.width != 0:
		return []string{".yuv", ".rgba"}, ".pata"
	default:
		return append([]string{".y4m", ".y4m.gz"}, ffmpegExtensions...), ".pata"
	}
}

func replaceSuffix(path string, inputs []string, output string) string {
	for _, ext := range inputs {
		if len(path) >= len(ext) && strings.EqualFold(path[len(path)-len(ext):], ext) {
			return path[:len(path)-len(ext)] + output
		}
	}
	return ""
}

func isDir(path string) bool {
	if os.IsPathSeparator(path[len(path)-1]) {
		return true
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func (o options) plan() (string, []job, error) {
	inputs, ext := o.formats()
	dst := o.output
	if o.input != "-" {
		info, err := os.Stat(o.input)
		if err != nil {
			return "", nil, err
		}
		if info.IsDir() {
			return o.directory(inputs, ext)
		}
		if !info.Mode().IsRegular() {
			return "", nil, fmt.Errorf("%s is not a regular file, use - for stdin", o.input)
		}
		name := replaceSuffix(o.input, inputs, ext)
		if name == "" {
			if ext == ".pata" && o.width == 0 {
				return "", nil, fmt.Errorf("%s: unsupported input, use --size WxH for raw .yuv or .rgba or pipe Y4M from FFmpeg (see pata --help)", o.input)
			}
			return "", nil, fmt.Errorf("%s: expected a %s file", o.input, inputs[0])
		}
		if dst == "" {
			dst = name
		} else if dst != "-" && isDir(dst) {
			dst = filepath.Join(dst, filepath.Base(name))
		}
	}
	if dst == "-" {
		return "", nil, nil
	}
	if !strings.EqualFold(filepath.Ext(dst), ext) || isDir(dst) {
		if o.input == "-" {
			return "", nil, fmt.Errorf("stdin needs a %s filename or - for stdout", ext)
		}
		return "", nil, fmt.Errorf("%q: use a %s filename or end the output directory with a slash", dst, ext)
	}
	return filepath.Dir(dst), []job{{o.input, filepath.Base(dst)}}, nil
}

// Collect every destination before writing. For example, intro.y4m and
// intro.y4m.gz would otherwise overwrite one another with --force.
func (o options) directory(inputs []string, ext string) (string, []job, error) {
	dir := o.output
	if dir == "" {
		dir = o.input
	}
	if dir == "-" || strings.EqualFold(filepath.Ext(dir), ext) && !isDir(dir) {
		return "", nil, errors.New("directory input requires an output directory")
	}
	var jobs []job
	seen := make(map[string]string)
	err := filepath.WalkDir(o.input, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		rel, err := filepath.Rel(o.input, path)
		if err != nil {
			return err
		}
		dst := replaceSuffix(rel, inputs, ext)
		if dst == "" {
			return nil
		}
		key := strings.ToLower(dst)
		if prev, ok := seen[key]; ok {
			return fmt.Errorf("conflicting output names for %s and %s", prev, path)
		}
		seen[key] = path
		jobs = append(jobs, job{path, dst})
		return nil
	})
	if err != nil {
		return "", nil, err
	}
	if len(jobs) == 0 {
		return "", nil, fmt.Errorf("no %s files in %s", strings.Join(inputs, " or "), o.input)
	}
	for _, j := range jobs {
		for parent := filepath.Dir(j.dst); parent != "."; parent = filepath.Dir(parent) {
			if prev, ok := seen[strings.ToLower(parent)]; ok {
				return "", nil, fmt.Errorf("output for %s conflicts with the directory for %s", prev, j.src)
			}
		}
	}
	return dir, jobs, nil
}

func checkOutput(root *os.Root, name string, force bool) error {
	path := filepath.Join(root.Name(), name)
	info, err := root.Lstat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("checking %s: %w", path, err)
	case !info.Mode().IsRegular():
		return fmt.Errorf("%s: refusing to replace a directory, symlink or special file", path)
	case !force:
		return fmt.Errorf("%s already exists (use --force to replace)", path)
	}
	return nil
}

// Stream into a neighboring file so malformed input never replaces a good asset.
func (o options) save(root *os.Root, j job, in io.Reader) (videoInfo, error) {
	dir := filepath.Dir(j.dst)
	if err := root.MkdirAll(dir, 0755); err != nil {
		return videoInfo{}, err
	}
	tmp := filepath.Join(dir, ".pata-"+rand.Text())
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return videoInfo{}, err
	}
	defer func() { _ = root.Remove(tmp) }()
	s, err := o.convert(j.src, in, f)
	if err := errors.Join(err, f.Close()); err != nil {
		return videoInfo{}, err
	}
	if o.force {
		return s, root.Rename(tmp, j.dst)
	}
	// Unlike Rename, Link cannot replace a file created after preflight.
	if err := root.Link(tmp, j.dst); err == nil || errors.Is(err, fs.ErrExist) {
		return s, err
	}
	// Filesystems without hard links still support exclusive creation.
	src, err := root.Open(tmp)
	if err != nil {
		return videoInfo{}, err
	}
	defer func() { _ = src.Close() }()
	dst, err := root.OpenFile(j.dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return videoInfo{}, err
	}
	_, err = io.Copy(dst, src)
	if err := errors.Join(err, dst.Close()); err != nil {
		return videoInfo{}, errors.Join(err, root.Remove(j.dst))
	}
	return s, nil
}
