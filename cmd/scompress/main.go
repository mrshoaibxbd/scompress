package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"io"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	version           = "2.5.0"
	minQuality        = 20
	maxQuality        = 95
	maxResizeAttempts = 32
	maxImagePixels    = int64(100_000_000)
)

type options struct {
	preset        string
	percent, jobs int
	shallow, flat bool
	monitor       string
	cancelled     func() bool

	targetBytes  int64
	inputs       []string
	sourceRoots  map[string]string
	showVersion  bool
	dryRun       bool
	noResize     bool
	recursive    bool
	firstFrame   bool
	jsonOutput   bool
	quality      int
	maxWidth     int
	maxHeight    int
	outputDir    string
	outputFormat string
	metadata     metadataMode
}

type metadataMode int

const (
	metadataPrivacy metadataMode = iota // keep color-management metadata, remove identifying metadata
	metadataNone
	metadataKeep
)

type source struct {
	format string
	image  image.Image
	gif    *gif.GIF
}

type result struct {
	data   []byte
	width  int
	height int
	method string
}

type fileStats struct {
	inputBytes  int64
	outputBytes int64
	outputPath  string
	skipped     bool
	dryRun      bool
	format      string
	width       int
	height      int
	method      string
}

type jsonFileResult struct {
	Input       string  `json:"input"`
	Status      string  `json:"status"`
	Output      string  `json:"output,omitempty"`
	Format      string  `json:"format,omitempty"`
	InputBytes  int64   `json:"input_bytes"`
	OutputBytes int64   `json:"output_bytes"`
	SizeDelta   int64   `json:"size_delta_bytes"`
	SizeChange  float64 `json:"size_change_percent"`
	Width       int     `json:"width,omitempty"`
	Height      int     `json:"height,omitempty"`
	Method      string  `json:"method,omitempty"`
	Error       string  `json:"error,omitempty"`
}

type jsonSummary struct {
	Cancelled   int     `json:"cancelled"`
	Duration    int64   `json:"duration_ms"`
	Total       int     `json:"total"`
	Compressed  int     `json:"compressed"`
	Skipped     int     `json:"skipped"`
	DryRun      int     `json:"dry_run"`
	Failed      int     `json:"failed"`
	InputBytes  int64   `json:"input_bytes"`
	OutputBytes int64   `json:"output_bytes"`
	SizeDelta   int64   `json:"size_delta_bytes"`
	SizeChange  float64 `json:"size_change_percent"`
}

type jsonReport struct {
	Version string           `json:"version"`
	Files   []jsonFileResult `json:"files"`
	Summary jsonSummary      `json:"summary"`
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "--thumbnail" {
		if err := thumbnail(os.Args[2], os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	opts, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "scompress:", err)
		printUsage(os.Stderr)
		os.Exit(2)
	}
	if opts.showVersion {
		fmt.Printf("scompress %s\n", version)
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	report := runBatch(ctx, opts)
	stop()
	summary := report.Summary
	if opts.monitor != "" {
		fmt.Printf("summary\t%d\t%d\t%d\t%d\t%d\t%d\t%d\n", summary.Compressed, summary.Skipped, summary.Failed, summary.Cancelled, summary.InputBytes, summary.OutputBytes, summary.Duration)
	} else if opts.jsonOutput {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintln(os.Stderr, "scompress: encode JSON report:", err)
			os.Exit(2)
		}
	} else if summary.Total > 1 {
		printBatchSummary(summary)
	}
	if summary.Cancelled > 0 {
		os.Exit(130)
	}
	if summary.Failed > 0 {
		os.Exit(1)
	}
}

func makeJSONFileResult(input string, stats fileStats, status, message string) jsonFileResult {
	outputBytes := stats.outputBytes
	if status == "skipped" {
		outputBytes = stats.inputBytes
	}
	if status == "failed" || status == "cancelled" {
		stats.outputPath = ""
		outputBytes = stats.inputBytes // Failed files remain unchanged in the aggregate.
	}
	delta := stats.inputBytes - outputBytes
	return jsonFileResult{
		Input: input, Status: status, Output: stats.outputPath, Format: stats.format,
		InputBytes: stats.inputBytes, OutputBytes: outputBytes, SizeDelta: delta,
		SizeChange: percentSaved(stats.inputBytes, outputBytes),
		Width:      stats.width, Height: stats.height, Method: stats.method, Error: message,
	}
}

func processFile(path string, opts options) (fileStats, error) {
	var stats fileStats
	stats.format = strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	if stats.format == "jpg" {
		stats.format = "jpeg"
	}
	info, err := os.Lstat(path)
	if err != nil {
		return stats, err
	}
	stats.inputBytes = info.Size()
	if !info.Mode().IsRegular() {
		return stats, errors.New("not a regular file")
	}
	needsExplicitTransform := opts.percent > 0 || opts.preset != "" || opts.maxWidth > 0 || opts.maxHeight > 0 || opts.quality < maxQuality || opts.metadata != metadataPrivacy || opts.outputFormat != ""
	if info.Size() <= opts.targetBytes && !needsExplicitTransform {
		stats.skipped = true
		if !opts.jsonOutput {
			fmt.Printf("• %s: already under target (%s)\n", filepath.Base(path), humanSize(info.Size()))
		}
		return stats, nil
	}

	src, err := loadImage(path)
	if err != nil {
		return stats, err
	}
	outputFormat := src.format
	if opts.outputFormat != "" {
		outputFormat = opts.outputFormat
	}
	stats.format = outputFormat

	if src.gif != nil && outputFormat != "gif" {
		if len(src.gif.Image) > 1 && !opts.firstFrame {
			return stats, errors.New("animated GIF cannot be converted to a still format without --first-frame")
		}
		src.image = firstGIFFrame(src.gif)
	}

	if opts.percent > 0 {
		var width, height int
		if src.image != nil {
			width, height = src.image.Bounds().Dx(), src.image.Bounds().Dy()
		} else {
			width, height = src.gif.Config.Width, src.gif.Config.Height
		}
		opts.maxWidth = minPositive(opts.maxWidth, maxInt(1, int(math.Round(float64(width)*float64(opts.percent)/100))))
		opts.maxHeight = minPositive(opts.maxHeight, maxInt(1, int(math.Round(float64(height)*float64(opts.percent)/100))))
	}
	if opts.metadata >= keepICC && outputFormat == "png" && opts.metadata & ^(keepICC|keepEXIF) != 0 {
		return stats, errors.New("PNG selective retention supports icc and exif only")
	}
	var metadata []byte
	if outputFormat != src.format && opts.metadata >= metadataKeep {
		return stats, errors.New("--keep-metadata is not supported during cross-format conversion; use the default privacy mode")
	}
	if outputFormat == src.format {
		metadata, err = imageMetadata(path, src.format, opts.metadata)
		if err != nil {
			return stats, err
		}
	}
	encodeTarget := opts.targetBytes - int64(len(metadata))
	if encodeTarget <= 0 {
		return stats, errors.New("preserved metadata alone exceeds the requested target size")
	}

	var res result
	if opts.preset == "lossless" && outputFormat != "png" && outputFormat != "webp" {
		return stats, errors.New("lossless requires PNG or WebP output")
	}
	if opts.cancelled != nil && opts.cancelled() {
		return stats, errCancelled
	}
	switch outputFormat {
	case "jpeg":
		res, err = compressJPEG(flattenForJPEG(src.image), encodeTarget, opts)
	case "png":
		res, err = compressPNG(src.image, encodeTarget, opts)
	case "gif":
		res, err = compressGIF(src.gif, src.image, encodeTarget, opts)
	case "webp":
		if opts.preset == "lossless" {
			switch src.image.(type) {
			case *image.NRGBA64, *image.RGBA64, *image.Gray16:
				return stats, errors.New("16-bit input requires PNG for lossless output")
			}
			res.data, err = encodeWebP(src.image, 0)
			res.width = src.image.Bounds().Dx()
			res.height = src.image.Bounds().Dy()
			res.method = "WebP lossless"
		} else {
			res, err = compressWebP(src.image, encodeTarget, opts)
		}
	default:
		err = fmt.Errorf("unsupported image format %q", src.format)
	}
	if err != nil {
		return stats, err
	}
	if len(metadata) > 0 {
		switch outputFormat {
		case "jpeg":
			res.data, err = insertJPEGMetadata(res.data, metadata)
		case "png":
			res.data, err = insertPNGMetadata(res.data, metadata)
		}
		if err != nil {
			return stats, err
		}
	}
	if int64(len(res.data)) > opts.targetBytes {
		return stats, fmt.Errorf("could not reach target size (%s) after metadata; no output was written", humanSize(opts.targetBytes))
	}

	if opts.cancelled != nil && opts.cancelled() {
		return stats, errCancelled
	}
	outDir := outputDirForInput(path, opts)
	outPath := uniqueOutputPath(path, outputFormat, outDir)
	stats.outputBytes = int64(len(res.data))
	stats.outputPath = outPath
	stats.dryRun = opts.dryRun
	stats.width, stats.height, stats.method = res.width, res.height, res.method
	if opts.dryRun {
		if !opts.jsonOutput {
			fmt.Printf("◦ %s: %s → %s (%s; dry run)\n", filepath.Base(path), humanSize(info.Size()), humanSize(stats.outputBytes), sizeChangeText(info.Size(), stats.outputBytes))
			fmt.Printf("  Would save: %s\n", outPath)
			fmt.Printf("  Method: %s; output dimensions %d×%d\n", res.method, res.width, res.height)
		}
		return stats, nil
	}
	now, err := os.Lstat(path)
	if err != nil || !os.SameFile(info, now) || info.Size() != now.Size() || !info.ModTime().Equal(now.ModTime()) {
		return stats, errors.New("input changed during processing")
	}
	dir, err := outputDirectory(filepath.Dir(outPath))
	if err != nil {
		return stats, fmt.Errorf("open output folder: %w", err)
	}
	defer dir.Close()
	pinned := fmt.Sprintf("/proc/self/fd/%d", dir.Fd())
	dest := uniqueOutputPath(path, outputFormat, pinned)
	outPath = filepath.Join(filepath.Dir(outPath), filepath.Base(dest))
	stats.outputPath = outPath
	if err := writeAtomic(dest, res.data); err != nil {
		return stats, err
	}
	if !opts.jsonOutput {
		fmt.Printf("✓ %s: %s → %s (%s)\n", filepath.Base(path), humanSize(info.Size()), humanSize(stats.outputBytes), sizeChangeText(info.Size(), stats.outputBytes))
		fmt.Printf("  Saved: %s\n", outPath)
		fmt.Printf("  Method: %s; output dimensions %d×%d\n", res.method, res.width, res.height)
	}
	return stats, nil
}

func sizeChangeText(original, output int64) string {
	if original <= 0 || output == original {
		return "same size"
	}
	if output < original {
		return fmt.Sprintf("%.1f%% smaller", percentSaved(original, output))
	}
	return fmt.Sprintf("%.1f%% larger", 100*(float64(output)/float64(original)-1))
}

func outputDirForInput(path string, opts options) string {
	if opts.outputDir == "" {
		return ""
	}
	if root, ok := opts.sourceRoots[path]; ok && !opts.flat {
		rel, err := filepath.Rel(root, filepath.Dir(path))
		if err == nil && rel != "." && filepath.IsLocal(rel) {
			return filepath.Join(opts.outputDir, rel)
		}
	}
	return opts.outputDir
}

func firstGIFFrame(src *gif.GIF) image.Image {
	if src == nil || len(src.Image) == 0 {
		return nil
	}
	w, h := src.Config.Width, src.Config.Height
	if w <= 0 || h <= 0 {
		b := src.Image[0].Bounds()
		w, h = b.Max.X, b.Max.Y
	}
	canvas := image.NewNRGBA(image.Rect(0, 0, w, h))
	frame := src.Image[0]
	draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
	return canvas
}

func flattenForJPEG(img image.Image) image.Image {
	if img == nil {
		return nil
	}
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Over)
	return out
}

func loadImage(path string) (*source, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".webp" {
		img, animated, err := decodeWebPFile(path)
		if err != nil {
			return nil, fmt.Errorf("cannot decode WebP: %w", err)
		}
		if animated {
			return nil, errors.New("animated WebP is not supported yet; this file was left unchanged")
		}
		if img == nil {
			return nil, errors.New("WebP decoder returned no image")
		}
		if int64(img.Bounds().Dx())*int64(img.Bounds().Dy()) > maxImagePixels {
			return nil, errors.New("image exceeds the 100-megapixel safety limit")
		}
		return &source{format: "webp", image: img}, nil
	}

	f, err := openInput(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	config, format, err := image.DecodeConfig(f)
	if err != nil {
		return nil, fmt.Errorf("cannot read image header: %w", err)
	}
	if config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > maxImagePixels {
		return nil, errors.New("image dimensions are invalid or exceed the 100-megapixel safety limit")
	}
	if format != "jpeg" && format != "png" && format != "gif" {
		return nil, fmt.Errorf("unsupported format %q (supported: JPEG, PNG, GIF, WebP)", format)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	if format == "gif" {
		g, err := decodeBoundedGIF(f)
		if err != nil {
			return nil, fmt.Errorf("cannot decode GIF: %w", err)
		}
		if len(g.Image) == 0 {
			return nil, errors.New("GIF contains no frames")
		}
		return &source{format: "gif", gif: g}, nil
	}
	img, decodedFormat, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("cannot decode image: %w", err)
	}
	if decodedFormat == "jpeg" {
		if orientation := readJPEGOrientation(path); orientation >= 2 && orientation <= 8 {
			img = applyOrientation(img, orientation)
		}
	}
	return &source{format: decodedFormat, image: img}, nil
}

func printBatchSummary(s jsonSummary) {
	fmt.Println("\nBatch summary")
	fmt.Printf("  Files processed:       %d\n", s.Total)
	fmt.Printf("  Compressed:            %d\n", s.Compressed)
	fmt.Printf("  Already under target:  %d\n", s.Skipped)
	if s.DryRun > 0 {
		fmt.Printf("  Dry-run previews:      %d\n", s.DryRun)
	}
	fmt.Printf("  Failed:                %d\n", s.Failed)
	fmt.Printf("  Cancelled: %d · Duration: %d ms\n", s.Cancelled, s.Duration)
	if s.Compressed > 0 {
		saved := s.InputBytes - s.OutputBytes
		fmt.Printf("  Original total:        %s\n", humanSize(s.InputBytes))
		fmt.Printf("  Result total:          %s\n", humanSize(s.OutputBytes))
		fmt.Printf("  Size reduction:       %s (%.1f%% of input total)\n", humanSize(saved), percentSaved(s.InputBytes, s.OutputBytes))
		fmt.Println("  Note: originals are retained; this is not disk space reclaimed.")
	}
}

func percentSaved(original, compressed int64) float64 {
	if original <= 0 {
		return 0
	}
	return 100 * (1 - float64(compressed)/float64(original))
}

func humanSize(n int64) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%.2f MB", float64(n)/1_000_000)
	}
	if n >= 1_000 {
		return fmt.Sprintf("%.1f KB", float64(n)/1_000)
	}
	return fmt.Sprintf("%d B", n)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
