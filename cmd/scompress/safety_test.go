package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLiteralPathsAndPatterns(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"photo1.png", "photo[1].png", "photo?.png", "photo*.png", "[.png"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		opts, err := parseArgs([]string{"--500", path})
		if err != nil || len(opts.inputs) != 1 || opts.inputs[0] != path {
			t.Fatalf("%s: %v %v", path, opts.inputs, err)
		}
	}
	pattern := filepath.Join(dir, "photo[0-9].png")
	opts, err := parseArgs([]string{"--500", pattern})
	if err != nil || len(opts.inputs) != 1 || opts.inputs[0] != filepath.Join(dir, "photo1.png") {
		t.Fatalf("glob: %v %v", opts.inputs, err)
	}
	opts, err = parseArgs([]string{pattern, "--literal", "--500"})
	if err != nil || len(opts.inputs) != 1 || opts.inputs[0] != pattern {
		t.Fatalf("missing literal: %v %v", opts.inputs, err)
	}
}

func TestOutputPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private.png")
	if err := writeAtomic(path, []byte("private")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0077 != 0 {
		t.Fatalf("excess access: %o", info.Mode().Perm())
	}
}

func TestGIFFrameLimit(t *testing.T) {
	frame := image.NewPaletted(image.Rect(0, 0, 1, 1), color.Palette{color.Black, color.White})
	var g gif.GIF
	path := filepath.Join(t.TempDir(), "animated.gif")
	for i := 1; i <= maxGIFFrames+1; i++ {
		g.Image = append(g.Image, frame)
		g.Delay = append(g.Delay, 1)
		if i < maxGIFFrames {
			continue
		}
		var buf bytes.Buffer
		if err := gif.EncodeAll(&buf, &g); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		src, err := loadImage(path)
		if i == maxGIFFrames {
			if err != nil || len(src.gif.Image) != i {
				t.Fatalf("boundary: %v", err)
			}
		} else if err == nil || !strings.Contains(err.Error(), "frame limit") {
			t.Fatalf("over budget: %v", err)
		}
	}
	if err := os.Truncate(path, maxGIFBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err := loadImage(path); err == nil || !strings.Contains(err.Error(), "input limit") {
		t.Fatalf("byte budget: %v", err)
	}
}

func TestGIFBlockBudget(t *testing.T) {
	// Two 4096x4096 descriptors exactly exhaust the pixel budget. The
	// scanner skips sub-block contents even when they contain marker bytes.
	header := []byte("GIF89a\x00\x10\x00\x10\x00\x00\x00")
	header = append(header, 0x21, 0xfe, 2, 0x2c, 0x3b, 0)
	frame := []byte{0x2c, 0, 0, 0, 0, 0, 16, 0, 16, 0, 2, 1, 0, 0}
	data := append(header, bytes.Repeat(frame, 2)...)
	if err := checkGIFBudget(append(data, 0x3b)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i <= len(data); i++ {
		if checkGIFBudget(data[:i]) == nil {
			t.Fatalf("accepted truncated GIF at %d", i)
		}
	}
	if err := checkGIFBudget(append(data, frame...)); err == nil || !strings.Contains(err.Error(), "pixel limit") {
		t.Fatalf("cumulative pixels: %v", err)
	}
}
