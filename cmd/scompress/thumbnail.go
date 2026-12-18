package main

import (
	"errors"
	"fmt"
	"image/png"
	"io"
	"os"
)

// Previews are generated on demand in a separate, short-lived process.
// No image paths are persisted and no thumbnail files are written.
func thumbnail(path string, out io.Writer) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > 64<<20 || estimate(path) > min(memoryBudget(), 448<<20) {
		return errors.New("preview exceeds memory budget")
	}
	src, err := loadImage(path)
	if err != nil {
		return err
	}
	img := src.image
	if src.gif != nil {
		if int64(src.gif.Config.Width)*int64(src.gif.Config.Height) > 16<<20 {
			return errors.New("preview canvas too large")
		}
		img = firstGIFFrame(src.gif)
	}
	b := img.Bounds()
	if scale := dimensionScale(b.Dx(), b.Dy(), 960, 960); scale < 1 {
		img = resize(img, scale)
	}
	if _, err = fmt.Fprintf(out, "%d × %d · %s\n", b.Dx(), b.Dy(), src.format); err != nil {
		return err
	}
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	return enc.Encode(out, img)
}
