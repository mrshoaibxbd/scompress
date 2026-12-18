package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func sample(t *testing.T, dir, name string) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 128, 96))
	for y := 0; y < 96; y++ {
		for x := 0; x < 128; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x * 3), uint8(y * 5), uint8(x * y), uint8(x * 2)})
		}
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, encodeTestPNG(t, img), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func parsed(t *testing.T, args ...string) options {
	t.Helper()
	o, err := parseArgs(args)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestPresetValidation(t *testing.T) {
	for _, args := range [][]string{{"--percent=0"}, {"--percent=101"}, {"--jobs=5"}, {"--jobs=0"}, {"--preset=other"}, {"--preset=lossless", "--percent=75"}, {"--percent=50", "--no-resize"}, {"--retain=bad"}, {"--retain=icc", "--keep-metadata"}, {"--keep-metadata", "--retain=icc"}, {"--max-width=-5"}, {"--max-height=0"}, {"--target=bad"}, {"--format=avif"}, {"--quality=200"}, {"--output="}, {"--first-frame", "--format=gif"}, {"--jobs"}} {
		if _, err := parseArgs(append([]string{"file.png", "--500"}, args...)); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	for name, q := range map[string]int{"balanced": 85, "maximum": 95, "smallest": 60, "custom": 78} {
		o := parsed(t, "--preset", name, "--quality=78", "--jobs", "2", "--target=250", "--", "-file [1].png")
		if o.quality != q || o.jobs != 2 || o.inputs[0] != "-file [1].png" {
			t.Fatal(o)
		}
	}
	var b bytes.Buffer
	printUsage(&b)
	for _, name := range []string{"--percent", "--preset", "--retain", "--literal", "--jobs", "--flat", "--folder"} {
		if !strings.Contains(b.String(), name) {
			t.Error(name)
		}
	}
}

func TestLosslessAndTransparency(t *testing.T) {
	path := sample(t, t.TempDir(), "α [a]*.png")
	orig, err := loadImage(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"png", "webp", "jpeg", "gif"} {
		o := parsed(t, path, "--500", "--format="+format, "--preset=lossless", "--json")
		st, err := processFile(path, o)
		if format == "gif" || format == "jpeg" {
			if err == nil {
				t.Error("lossy format accepted")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		dst, err := loadImage(st.outputPath)
		if err != nil {
			t.Fatal(err)
		}
		for y := 0; y < 96; y++ {
			for x := 0; x < 128; x++ {
				r, g, b, a := orig.image.At(x, y).RGBA()
				rr, gg, bb, aa := dst.image.At(x, y).RGBA()
				if r != rr || g != gg || b != bb || a != aa {
					t.Fatalf("%s pixel changed at %d,%d", format, x, y)
				}
			}
		}
		var preview bytes.Buffer
		if err = thumbnail(st.outputPath, &preview); err != nil {
			t.Fatal(err)
		}
		preview.ReadString('\n')
		if _, err = png.Decode(&preview); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = processFile(path, parsed(t, path, "--1", "--preset=lossless")); err == nil {
		t.Fatal("silently degraded lossless output")
	}
}

func TestAllConversionsAndResize(t *testing.T) {
	dir := t.TempDir()
	path := sample(t, dir, "source.png")
	formats := []string{"png", "jpeg", "gif", "webp"}
	for _, format := range formats {
		o := parsed(t, path, "-t", "500", "-f", format, "--percent", "50", "--max-width", "80", "--max-height", "70", "--json")
		st, err := processFile(path, o)
		if err != nil || st.width != 64 || st.height != 48 {
			t.Fatalf("%s: %+v %v", format, st, err)
		}
		for _, dest := range formats {
			opt := parsed(t, st.outputPath, "--500", "--max-width=40", "--max-height=120", "--format="+dest, "--json")
			r := runBatch(context.Background(), opt)
			if r.Summary.Compressed != 1 || r.Files[0].Width != 40 || r.Files[0].Height != 30 {
				t.Fatalf("%s to %s: %+v", format, dest, r)
			}
			decoded, err := loadImage(r.Files[0].Output)
			if err != nil || decoded.format != dest {
				t.Fatalf("decode %s: %v", dest, err)
			}
		}
	}
}

func TestPaletteBudgetAndErrors(t *testing.T) {
	path := sample(t, t.TempDir(), "sample.png")
	src, err := loadImage(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []int64{1000, 5000} {
		res, e := compressPNG(src.image, target, options{quality: 95})
		if e != nil || int64(len(res.data)) > target {
			t.Fatal(e)
		}
		if _, e = png.Decode(bytes.NewReader(res.data)); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := compressPNG(src.image, 1, options{quality: 95, noResize: true}); e == nil {
		t.Fatal("impossible PNG")
	}
	failure := errors.New("encoder failure")
	for _, limit := range []int64{10, 100000} {
		_, _, e := bestQualityLimit(limit, 95, func(int) ([]byte, error) { return nil, failure })
		if !errors.Is(e, failure) {
			t.Fatal(e)
		}
	}
	calls := 0
	_, q, e := bestQualityLimit(100000, 95, func(int) ([]byte, error) { calls++; return []byte{1}, nil })
	if calls != 1 || q != 95 || e != nil {
		t.Fatal(calls, q, e)
	}
}

func TestFolderCollisionAndCancellation(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(root, "export")
	for _, d := range []string{"one", "two", ".scompress-stage-test", "export"} {
		dir := filepath.Join(root, d)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		sample(t, dir, "same.png")
	}
	src := sample(t, root, "α\t[1].png")
	link := filepath.Join(root, "link.png")
	if err := os.Symlink(src, link); err != nil {
		t.Fatal(err)
	}
	if _, err := parseArgs([]string{link, "--500"}); err == nil {
		t.Fatal("followed symlink")
	}
	shallow := parsed(t, root, "--folder", "--500")
	if len(shallow.inputs) != 1 {
		t.Fatal(shallow.inputs)
	}
	opts := parsed(t, root, "--recursive", "--500", "--format=webp", "--output="+out, "--jobs=4", "--json")
	r := runBatch(context.Background(), opts)
	if r.Summary.Compressed != 3 || !strings.Contains(r.Files[0].Output, "one/") {
		t.Fatal(r)
	}
	opts.flat = true
	r = runBatch(context.Background(), opts)
	if r.Summary.Compressed != 3 || !strings.HasSuffix(r.Files[1].Output, "same_compressed_1.webp") {
		t.Fatal(r)
	}
	opts.monitor = t.TempDir()
	if err := os.WriteFile(filepath.Join(opts.monitor, "1"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	r = runBatch(context.Background(), opts)
	if r.Summary.Cancelled != 1 || r.Files[1].Status != "cancelled" || r.Summary.Compressed != 2 {
		t.Fatal(r)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r = runBatch(ctx, opts)
	if r.Summary.Cancelled != 3 || r.Summary.SizeDelta != 0 {
		t.Fatal(r)
	}
	if err := os.Symlink(out, filepath.Join(root, "redirect")); err != nil {
		t.Fatal(err)
	}
	if _, err := outputDirectory(filepath.Join(root, "redirect", "unsafe")); err == nil {
		t.Fatal("followed directory symlink")
	}
	if _, err := os.Stat(filepath.Join(out, "unsafe")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestMalformedAndPartialBatch(t *testing.T) {
	dir := t.TempDir()
	good := sample(t, dir, "original.png")
	paths := []string{good}
	for _, name := range []string{"bad.webp", "bad.gif", "bad.png", "bad.jpg"} {
		p := filepath.Join(dir, name)
		paths = append(paths, p)
		if err := os.WriteFile(p, []byte("bad"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	opts := parsed(t, append(paths, "--500", "--dry-run", "--format=jpeg", "--json")...)
	r := runBatch(context.Background(), opts)
	if r.Summary.Failed != 4 || r.Summary.DryRun != 1 || r.Summary.Total != 5 {
		t.Fatal(r)
	}
	if _, err := os.Stat(r.Files[4].Output); !os.IsNotExist(err) {
		t.Error("dry run wrote output")
	}
	r = runBatch(context.Background(), parsed(t, good, "--500", "--json"))
	if r.Summary.Skipped != 1 || r.Summary.SizeDelta != 0 {
		t.Fatal(r)
	}
}

func TestStreamingPrivacyAndOrientation(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "tagged.jpg")
	var data bytes.Buffer
	if err := jpeg.Encode(&data, image.NewRGBA(image.Rect(0, 0, 20, 10)), nil); err != nil {
		t.Fatal(err)
	}
	var meta []byte
	tags := []string{"Exif\x00\x00II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00\x00\x00\x00\x00", "ICC_PROFILE\x00profile", "http://ns.adobe.com/xap/1.0/\x00location", "iptc", "comment"}
	for i, tag := range tags {
		meta = append(meta, 255, []byte{225, 226, 225, 237, 254}[i], 0, byte(len(tag)+2))
		meta = append(meta, tag...)
	}
	encoded, err := insertJPEGMetadata(data.Bytes(), meta)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(p, encoded, 0600); err != nil {
		t.Fatal(err)
	}
	for i, kind := range []string{"exif", "icc", "xmp", "iptc", "comments"} {
		opt := parsed(t, p, "--500", "--retain="+kind, "--json")
		st, e := processFile(p, opt)
		if e != nil || st.width != 10 || st.height != 20 {
			t.Fatalf("%v %+v", e, st)
		}
		got, e := readJPEGMetadata(st.outputPath, metadataKeep)
		if e != nil || len(got) != len(tags[i])+4 || readJPEGOrientation(st.outputPath) != 1 {
			t.Fatalf("%s: %x %v", kind, got, e)
		}
	}
	m, e := readJPEGMetadata(p, metadataPrivacy)
	if e != nil || !bytes.Contains(m, []byte("ICC_PROFILE")) || bytes.Contains(m, []byte("location")) {
		t.Fatal(m, e)
	}
	raw := encodeTestPNG(t, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	tagged, e := insertPNGMetadata(raw, append(makePNGChunk("tEXt", []byte("GPS\x00here")), makePNGChunk("gAMA", []byte{0, 0, 177, 143})...))
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(dir, "tags.png")
	if err = os.WriteFile(path, tagged, 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []metadataMode{metadataPrivacy, metadataKeep, metadataNone, keepICC} {
		got, e := imageMetadata(path, "png", mode)
		if e != nil || bytes.Contains(got, []byte("GPS")) != (mode == metadataKeep) {
			t.Fatal(got, e)
		}
	}
}

func TestAnimatedResize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "motion.gif")
	g := gif.GIF{LoopCount: 3, Delay: []int{1, 2}, Disposal: []byte{1, 2}}
	for i := 0; i < 2; i++ {
		frame := image.NewPaletted(image.Rect(0, 0, 20, 20), color.Palette{color.Transparent, color.White})
		frame.SetColorIndex(1+i, 1, 1)
		g.Image = append(g.Image, frame)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &g); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	o := parsed(t, path, "--100", "--percent=50", "--json")
	r := runBatch(context.Background(), o)
	if r.Summary.Compressed != 1 {
		t.Fatal(r)
	}
	out, err := loadImage(r.Files[0].Output)
	if err != nil || out.gif.Config.Width != 10 || len(out.gif.Image) != 2 || out.gif.LoopCount != 3 || fmt.Sprint(out.gif.Delay) != "[1 2]" {
		t.Fatal(out, err)
	}
}

func TestResourceAdmissionAndOutputSafety(t *testing.T) {
	dir := t.TempDir()
	input := sample(t, dir, "photo.png")
	o := parsed(t, input, "--500", "--format=webp", "--json")
	r := runOne(context.Background(), o, 0, input, 100, 99)
	if r.Status != "failed" || r.InputBytes == 0 || r.SizeDelta != 0 || !strings.Contains(r.Error, "memory") {
		t.Fatal(r)
	}
	dest := filepath.Join(dir, "photo_compressed.webp")
	if err := os.Symlink(input, dest); err != nil {
		t.Fatal(err)
	}
	result, err := processFile(input, o)
	if err != nil || result.outputPath != filepath.Join(dir, "photo_compressed_1.webp") {
		t.Fatal(result, err)
	}
	if _, err = os.Readlink(dest); err != nil {
		t.Fatal(err)
	}
	if _, err = loadImage(input); err != nil {
		t.Fatal(err)
	}
}

func TestSubframeAtCanvasEdge(t *testing.T) {
	img := image.NewPaletted(image.Rect(19, 19, 20, 20), color.Palette{color.Black, color.White})
	g := &gif.GIF{Image: []*image.Paletted{img}, Config: image.Config{Width: 20, Height: 20}, Delay: []int{5}}
	result, err := compressGIF(g, nil, 10000, options{maxWidth: 5, quality: 95})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := gif.DecodeAll(bytes.NewReader(result.data))
	if err != nil || decoded.Image[0].Bounds() != image.Rect(4, 4, 5, 5) {
		t.Fatal(decoded, err)
	}
}

func TestLosslessBitDepth(t *testing.T) {
	path := filepath.Join(t.TempDir(), "16.png")
	if err := os.WriteFile(path, encodeTestPNG(t, image.NewGray16(image.Rect(0, 0, 20, 20))), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := processFile(path, parsed(t, path, "--500", "--preset=lossless", "--format=webp"))
	if err == nil || !strings.Contains(err.Error(), "16-bit") {
		t.Fatal(err)
	}
}

func TestRefuseSpecialFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pipe.png")
	if err := syscall.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := openInput(path); err == nil {
		t.Fatal("opened FIFO")
	}
	link := filepath.Join(dir, "photo.png")
	if err := os.Symlink(sample(t, dir, "file.png"), link); err != nil {
		t.Fatal(err)
	}
	if _, err := loadImage(link); err == nil {
		t.Fatal("followed symlink")
	}
}

func TestConcurrentPublication(t *testing.T) {
	path := filepath.Join(t.TempDir(), "final")
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		go func() { results <- writeAtomic(path, []byte("complete")) }()
	}
	success := 0
	for range 8 {
		if <-results == nil {
			success++
		}
	}
	data, err := os.ReadFile(path)
	entries, e := os.ReadDir(filepath.Dir(path))
	if success != 1 || err != nil || string(data) != "complete" || e != nil || len(entries) != 1 {
		t.Fatal(success, err, e, entries)
	}
}
