package main

import (
	"fmt"
	"image/color"
	"math"
	"os"
	"testing"
)

// TestMetric is an opt-in helper for scripts/benchmark.py.
func TestMetric(t *testing.T) {
	input, output := os.Getenv("SC_INPUT"), os.Getenv("SC_OUTPUT")
	if input == "" || output == "" {
		t.Skip("benchmark only")
	}
	a, e := loadImage(input)
	if e != nil {
		t.Fatal(e)
	}
	b, e := loadImage(output)
	if e != nil {
		t.Fatal(e)
	}
	if a.gif != nil {
		a.image = firstGIFFrame(a.gif)
	}
	if b.gif != nil {
		b.image = firstGIFFrame(b.gif)
	}
	r := a.image.Bounds()
	if r != b.image.Bounds() {
		t.Fatal("dimensions changed")
	}
	var sum float64
	for y := 0; y < r.Dy(); y++ {
		for x := 0; x < r.Dx(); x++ {
			c := color.RGBAModel.Convert(a.image.At(x, y)).(color.RGBA)
			d := color.RGBAModel.Convert(b.image.At(x, y)).(color.RGBA)
			for _, v := range []int{int(c.R) - int(d.R), int(c.G) - int(d.G), int(c.B) - int(d.B)} {
				sum += float64(v * v)
			}
		}
	}
	info, _ := os.Stat(output)
	fmt.Printf("%d bytes, RGB PSNR %.2f dB\n", info.Size(), 10*math.Log10(255*255*float64(3*r.Dx()*r.Dy())/sum))
}
