package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"math"
)

func compressJPEG(img image.Image, target int64, opts options) (result, error) {
	return compressWithQuality(img, target, opts, func(candidate image.Image, quality int) ([]byte, error) {
		var buf bytes.Buffer
		err := encodeJPEG(&buf, candidate, quality)
		return buf.Bytes(), err
	}, "JPEG")
}

func compressWebP(img image.Image, target int64, opts options) (result, error) {
	return compressWithQuality(img, target, opts, func(candidate image.Image, quality int) ([]byte, error) {
		return encodeWebP(candidate, quality)
	}, "WebP")
}

func compressWithQuality(img image.Image, target int64, opts options, encode func(image.Image, int) ([]byte, error), label string) (result, error) {
	baseScale := dimensionScale(img.Bounds().Dx(), img.Bounds().Dy(), opts.maxWidth, opts.maxHeight)
	if opts.noResize {
		baseScale = 1
	}
	for attempt, relativeScale := 0, 1.0; attempt < maxResizeAttempts; attempt, relativeScale = attempt+1, relativeScale*0.92 {
		if opts.cancelled != nil && opts.cancelled() {
			return result{}, errCancelled
		}
		if opts.noResize && attempt > 0 {
			break
		}
		scale := baseScale * relativeScale
		candidate := img
		if scale < 0.999999 {
			candidate = resize(img, scale)
		}
		if label == "WebP" {
			candidate = asNRGBA(candidate)
		}
		data, quality, err := bestQualityLimit(target, opts.quality, func(q int) ([]byte, error) {
			return encode(candidate, q)
		})
		if err != nil {
			return result{}, fmt.Errorf("%s encoder: %w", label, err)
		}
		if data != nil {
			b := candidate.Bounds()
			return result{data: data, width: b.Dx(), height: b.Dy(), method: fmt.Sprintf("%s quality %d", label, quality)}, nil
		}
		if opts.noResize {
			return result{}, fmt.Errorf("cannot reach %s without resizing; try a larger target or allow resizing", humanSize(target))
		}
	}
	return result{}, fmt.Errorf("could not reach %s without reducing the image below a practical size", humanSize(target))
}

func bestQualityLimit(target int64, maxQ int, encode func(int) ([]byte, error)) ([]byte, int, error) {
	// Try the upper bound first when the requested target is generous.
	var best []byte
	bestQ := 0
	low, high := minQuality, maxQ
	if target >= 100000 {
		data, err := encode(maxQ)
		if err != nil || int64(len(data)) <= target {
			return data, maxQ, err
		}
		high--
	}
	for low <= high {
		q := (low + high) / 2
		data, err := encode(q)
		if err != nil {
			return nil, 0, err
		}
		if int64(len(data)) <= target {
			best, bestQ = data, q
			low = q + 1
		} else {
			high = q - 1
		}
	}
	return best, bestQ, nil
}

func encodeJPEG(w io.Writer, img image.Image, quality int) error {
	return jpeg.Encode(w, img, &jpeg.Options{Quality: quality})
}

func compressPNG(img image.Image, target int64, opts options) (result, error) {
	baseScale := dimensionScale(img.Bounds().Dx(), img.Bounds().Dy(), opts.maxWidth, opts.maxHeight)
	if opts.noResize {
		baseScale = 1
	}
	paletteLimit := maxInt(2, int(math.Round(256*float64(opts.quality)/float64(maxQuality))))
	// Centroid matching retains finer detail at a smaller palette budget.
	// Leave all 256 entries available to the maximum-quality preset.
	if opts.preset != "maximum" {
		paletteLimit = min(paletteLimit, 224)
	}
	highPaletteSteps := pngHighPaletteCandidates(paletteLimit)
	lowPaletteSteps := []int{16, 8, 4, 2}

	currentScale := baseScale
	for attempt := 0; attempt < maxResizeAttempts; attempt++ {
		if opts.cancelled != nil && opts.cancelled() {
			return result{}, errCancelled
		}
		candidate := img
		if currentScale < 0.999999 {
			candidate = resize(img, currentScale)
		}
		var lossless bytes.Buffer
		pngEncoder := png.Encoder{CompressionLevel: png.BestCompression}
		if err := pngEncoder.Encode(&lossless, candidate); err != nil {
			return result{}, err
		}
		if int64(lossless.Len()) <= target {
			b := candidate.Bounds()
			return result{data: lossless.Bytes(), width: b.Dx(), height: b.Dy(), method: "PNG lossless"}, nil
		}

		if opts.preset == "lossless" {
			return result{}, errors.New("lossless PNG exceeds target; raise the target")
		}
		palette := paletteBuilder(candidate)
		coarsestSize := 0
		for _, colors := range highPaletteSteps {
			paletted := palette(colors)
			var buf bytes.Buffer
			enc := png.Encoder{CompressionLevel: png.BestCompression}
			if err := enc.Encode(&buf, paletted); err != nil {
				return result{}, err
			}
			if int64(buf.Len()) <= target {
				b := candidate.Bounds()
				return result{data: buf.Bytes(), width: b.Dx(), height: b.Dy(), method: fmt.Sprintf("PNG adaptive palette (%d colors)", len(paletted.Palette))}, nil
			}
			coarsestSize = buf.Len()
		}

		if opts.noResize {
			for _, colors := range lowPaletteSteps {
				paletted := palette(colors)
				var buf bytes.Buffer
				enc := png.Encoder{CompressionLevel: png.BestCompression}
				if err := enc.Encode(&buf, paletted); err != nil {
					return result{}, err
				}
				if int64(buf.Len()) <= target {
					b := candidate.Bounds()
					return result{data: buf.Bytes(), width: b.Dx(), height: b.Dy(), method: fmt.Sprintf("PNG adaptive palette (%d colors)", len(paletted.Palette))}, nil
				}
			}
			return result{}, fmt.Errorf("cannot reach %s without resizing; try a larger target or allow resizing", humanSize(target))
		}

		if coarsestSize <= 0 {
			return result{}, errors.New("PNG encoder produced no candidate output")
		}
		// Estimate the next scale from the coarsest acceptable palette tier.
		// This avoids aggressively reducing colors on a full-resolution photo
		// when a modest dimension reduction can retain more color detail.
		factor := 0.90 * math.Sqrt(float64(target)/float64(coarsestSize))
		if factor > 0.90 {
			factor = 0.90
		}
		if factor < 0.45 {
			factor = 0.45
		}
		currentScale *= factor
		if currentScale < 0.04 {
			break
		}
	}

	// Last-resort palette reduction is used only after dimensional compression
	// has reached its practical floor.
	candidate := resize(img, currentScale)
	palette := paletteBuilder(candidate)
	for _, colors := range lowPaletteSteps {
		paletted := palette(colors)
		var buf bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(&buf, paletted); err != nil {
			return result{}, err
		}
		if int64(buf.Len()) <= target {
			b := candidate.Bounds()
			return result{data: buf.Bytes(), width: b.Dx(), height: b.Dy(), method: fmt.Sprintf("PNG adaptive palette (%d colors)", len(paletted.Palette))}, nil
		}
	}
	return result{}, fmt.Errorf("could not reach %s; try a larger target size", humanSize(target))
}

func pngHighPaletteCandidates(limit int) []int {
	out := []int{limit}
	for _, n := range []int{128, 64, 32} {
		if n < limit {
			out = append(out, n)
		}
	}
	return out
}

func compressGIF(src *gif.GIF, still image.Image, target int64, opts options) (result, error) {
	var originals []image.Image
	if src == nil && still != nil {
		b := still.Bounds()
		src = &gif.GIF{Delay: []int{0}, LoopCount: -1, Disposal: []byte{gif.DisposalNone}, Config: image.Config{Width: b.Dx(), Height: b.Dy()}}
		originals = []image.Image{still}
	} else if src != nil && len(src.Image) > 0 {
		for _, frame := range src.Image {
			originals = append(originals, frame)
		}
	} else {
		return result{}, errors.New("GIF contains no frames")
	}
	currentScale := dimensionScale(src.Config.Width, src.Config.Height, opts.maxWidth, opts.maxHeight)
	if opts.noResize {
		currentScale = 1
	}
	paletteLimit := maxInt(2, int(math.Round(256*float64(opts.quality)/float64(maxQuality))))

	for attempt := 0; attempt < maxResizeAttempts; attempt++ {
		if opts.cancelled != nil && opts.cancelled() {
			return result{}, errCancelled
		}
		cfgW := maxInt(1, int(math.Round(float64(src.Config.Width)*currentScale)))
		cfgH := maxInt(1, int(math.Round(float64(src.Config.Height)*currentScale)))
		resizedFrames := make([]image.Image, len(originals))
		for i, frame := range originals {
			resizedFrames[i] = frame
			if currentScale < 0.999999 {
				resizedFrames[i] = resizeWithOrigin(frame, currentScale, cfgW, cfgH)
			}
		}
		frames := toPalettedFrames(resizedFrames, paletteLimit, still != nil && opts.preset != "maximum")
		backgroundIndex := byte(0)
		if originalPalette, ok := src.Config.ColorModel.(color.Palette); ok && int(src.BackgroundIndex) < len(originalPalette) {
			backgroundIndex = byte(frames[0].Palette.Index(originalPalette[src.BackgroundIndex]))
		}
		g := &gif.GIF{
			Image:           frames,
			Delay:           append([]int(nil), src.Delay...),
			LoopCount:       src.LoopCount,
			Disposal:        append([]byte(nil), src.Disposal...),
			BackgroundIndex: backgroundIndex,
			Config:          image.Config{ColorModel: frames[0].Palette, Width: cfgW, Height: cfgH},
		}
		var buf bytes.Buffer
		if err := gif.EncodeAll(&buf, g); err != nil {
			return result{}, err
		}
		if int64(buf.Len()) <= target {
			return result{data: buf.Bytes(), width: cfgW, height: cfgH, method: fmt.Sprintf("GIF shared palette (%d colors), %d frames", len(frames[0].Palette), len(frames))}, nil
		}
		if opts.noResize {
			return result{}, fmt.Errorf("cannot reach %s without resizing; try a larger target or allow resizing", humanSize(target))
		}

		// Pixel count is approximately proportional to encoded GIF size. Use
		// that estimate to jump toward a useful scale, then refine on the next
		// pass. The palette is held constant so dimensions are reduced before
		// color fidelity is sacrificed.
		factor := 0.90 * math.Sqrt(float64(target)/float64(buf.Len()))
		if factor > 0.90 {
			factor = 0.90
		}
		if factor < 0.45 {
			factor = 0.45
		}
		currentScale *= factor
		if currentScale < 0.04 {
			break
		}
	}
	return result{}, fmt.Errorf("could not reach %s without reducing the GIF below a practical size", humanSize(target))
}

func dimensionScale(width, height, maxWidth, maxHeight int) float64 {
	scale := 1.0
	if maxWidth > 0 && width > maxWidth {
		scale = math.Min(scale, float64(maxWidth)/float64(width))
	}
	if maxHeight > 0 && height > maxHeight {
		scale = math.Min(scale, float64(maxHeight)/float64(height))
	}
	return scale
}

func resize(src image.Image, scale float64) *image.NRGBA {
	b := src.Bounds()
	w := maxInt(1, int(math.Round(float64(b.Dx())*scale)))
	h := maxInt(1, int(math.Round(float64(b.Dy())*scale)))
	return resizeToRect(src, image.Rect(0, 0, w, h))
}

func resizeWithOrigin(src image.Image, scale float64, w, h int) *image.NRGBA {
	b := src.Bounds()
	minX := min(w-1, int(math.Round(float64(b.Min.X)*scale)))
	minY := min(h-1, int(math.Round(float64(b.Min.Y)*scale)))
	maxX := maxInt(minX+1, int(math.Round(float64(b.Max.X)*scale)))
	maxY := maxInt(minY+1, int(math.Round(float64(b.Max.Y)*scale)))
	return resizeToRect(src, image.Rect(minX, minY, maxX, maxY))
}

// resizeToRect uses bilinear interpolation and has no external image-library dependency.
func resizeToRect(src image.Image, dstRect image.Rectangle) *image.NRGBA {
	sb := src.Bounds()
	dst := image.NewNRGBA(dstRect)
	sw, sh := sb.Dx(), sb.Dy()
	dw, dh := dstRect.Dx(), dstRect.Dy()
	if sw <= 0 || sh <= 0 || dw <= 0 || dh <= 0 {
		return dst
	}
	for y := 0; y < dh; y++ {
		sy := (float64(y)+0.5)*float64(sh)/float64(dh) - 0.5
		y0 := int(math.Floor(sy))
		fy := sy - float64(y0)
		if y0 < 0 {
			y0, fy = 0, 0
		}
		y1 := minInt(y0+1, sh-1)
		for x := 0; x < dw; x++ {
			sx := (float64(x)+0.5)*float64(sw)/float64(dw) - 0.5
			x0 := int(math.Floor(sx))
			fx := sx - float64(x0)
			if x0 < 0 {
				x0, fx = 0, 0
			}
			x1 := minInt(x0+1, sw-1)
			c00 := color.RGBAModel.Convert(src.At(sb.Min.X+x0, sb.Min.Y+y0)).(color.RGBA)
			c10 := color.RGBAModel.Convert(src.At(sb.Min.X+x1, sb.Min.Y+y0)).(color.RGBA)
			c01 := color.RGBAModel.Convert(src.At(sb.Min.X+x0, sb.Min.Y+y1)).(color.RGBA)
			c11 := color.RGBAModel.Convert(src.At(sb.Min.X+x1, sb.Min.Y+y1)).(color.RGBA)
			lerp := func(a, b, c, d uint8) uint8 {
				top := float64(a)*(1-fx) + float64(b)*fx
				bot := float64(c)*(1-fx) + float64(d)*fx
				v := top*(1-fy) + bot*fy
				if v < 0 {
					v = 0
				}
				if v > 255 {
					v = 255
				}
				return uint8(math.Round(v))
			}
			dst.Set(dstRect.Min.X+x, dstRect.Min.Y+y, color.RGBA{
				R: lerp(c00.R, c10.R, c01.R, c11.R),
				G: lerp(c00.G, c10.G, c01.G, c11.G),
				B: lerp(c00.B, c10.B, c01.B, c11.B),
				A: lerp(c00.A, c10.A, c01.A, c11.A),
			})
		}
	}
	return dst
}
