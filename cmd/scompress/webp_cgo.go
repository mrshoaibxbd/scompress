package main

/*
#cgo LDFLAGS: -static -lwebp -lsharpyuv -lm
#include <stdint.h>
#include <stddef.h>
#include <webp/decode.h>
#include <webp/encode.h>

static int sc_webp_features(const uint8_t* data, size_t size,
                            int* width, int* height, int* animated) {
    WebPBitstreamFeatures features;
    VP8StatusCode status = WebPGetFeatures(data, size, &features);
    if (status != VP8_STATUS_OK) return (int)status;
    *width = features.width;
    *height = features.height;
    *animated = features.has_animation;
    return 0;
}

static size_t sc_webp_encode(const uint8_t* rgba, int width, int height,
                             int stride, float quality, uint8_t** output) {
    return WebPEncodeRGBA(rgba, width, height, stride, quality, output);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"unsafe"
)

func decodeWebPFile(path string) (image.Image, bool, error) {
	f, err := openInput(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	if info.Size() > 128<<20 {
		return nil, false, errors.New("WebP exceeds 128 MiB input limit")
	}
	data := make([]byte, info.Size())
	_, err = io.ReadFull(f, data)
	if err != nil {
		return nil, false, err
	}
	if len(data) == 0 {
		return nil, false, errors.New("empty file")
	}
	width, height, animated, err := webPFeatures(data)
	if err != nil {
		return nil, false, err
	}
	if animated {
		return nil, true, nil
	}
	if width < 1 || height < 1 || int64(width)*int64(height) > 100_000_000 {
		return nil, false, errors.New("invalid or excessively large WebP dimensions")
	}
	// libwebp writes directly to Go memory during this synchronous call.
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	if C.WebPDecodeRGBAInto((*C.uint8_t)(unsafe.Pointer(&data[0])), C.size_t(len(data)), (*C.uint8_t)(unsafe.Pointer(&img.Pix[0])), C.size_t(len(img.Pix)), C.int(img.Stride)) == nil {
		return nil, false, errors.New("WebP decoder could not decode the image")
	}
	return img, false, nil
}

func webPFeatures(data []byte) (int, int, bool, error) {
	if len(data) == 0 {
		return 0, 0, false, errors.New("empty file")
	}
	var width, height, animated C.int
	status := C.sc_webp_features((*C.uint8_t)(unsafe.Pointer(&data[0])), C.size_t(len(data)), &width, &height, &animated)
	if status != 0 {
		return 0, 0, false, fmt.Errorf("invalid WebP header (decoder status %d)", int(status))
	}
	return int(width), int(height), animated != 0, nil
}

func encodeWebP(img image.Image, quality int) ([]byte, error) {
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width < 1 || height < 1 {
		return nil, errors.New("cannot encode an empty image")
	}
	if int64(width)*int64(height) > 100_000_000 {
		return nil, errors.New("image dimensions exceed the 100-megapixel safety limit")
	}
	rgba := asNRGBA(img)
	var output *C.uint8_t
	pixels := (*C.uint8_t)(unsafe.Pointer(&rgba.Pix[0]))
	var size C.size_t
	if quality == 0 {
		size = C.WebPEncodeLosslessRGBA(pixels, C.int(width), C.int(height), C.int(rgba.Stride), &output)
	} else {
		size = C.sc_webp_encode(pixels, C.int(width), C.int(height), C.int(rgba.Stride), C.float(quality), &output)
	}
	if size == 0 || output == nil {
		return nil, errors.New("WebP encoder failed")
	}
	defer C.WebPFree(unsafe.Pointer(output))
	if uint64(size) > uint64(^uint32(0)>>1) {
		return nil, errors.New("WebP output is too large for this build")
	}
	return C.GoBytes(unsafe.Pointer(output), C.int(size)), nil
}

func asNRGBA(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok {
		return n
	}
	dst := image.NewNRGBA(img.Bounds())
	draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Src)
	return dst
}
