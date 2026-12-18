package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/gif"
	"io"
	"os"
)

const (
	maxGIFBytes  = 64 << 20
	maxGIFFrames = 512
	maxGIFPixels = 32 << 20
)

func decodeBoundedGIF(f *os.File) (*gif.GIF, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > maxGIFBytes {
		return nil, errors.New("GIF exceeds 64 MiB input limit")
	}
	// Inspect and decode the same snapshot, even if the file changes on disk.
	data := make([]byte, info.Size())
	if _, err = io.ReadFull(f, data); err != nil {
		return nil, err
	}
	if err = checkGIFBudget(data); err != nil {
		return nil, err
	}
	return gif.DecodeAll(bytes.NewReader(data))
}

func colorTableBytes(flags byte) int {
	if flags&0x80 == 0 {
		return 0
	}
	return 6 << (flags & 7)
}

// Walk GIF blocks before DecodeAll allocates frame buffers. Only the decoder
// interprets the compressed data. A zero-length sub-block ends each sequence.
func checkGIFBudget(data []byte) error {
	if len(data) < 13 {
		return io.ErrUnexpectedEOF
	}
	le := binary.LittleEndian
	if int64(le.Uint16(data[6:]))*int64(le.Uint16(data[8:])) > maxImagePixels {
		return errors.New("GIF canvas exceeds pixel limit")
	}
	frames := 0
	var pixels int64
	pos := 13 + colorTableBytes(data[10])
	for pos < len(data) {
		block := data[pos]
		pos++
		switch block {
		case 0x3b:
			return nil
		case 0x21:
			if pos+1 >= len(data) {
				return io.ErrUnexpectedEOF
			}
			label := data[pos]
			pos++
			// Require standard plain-text headers and nonempty application IDs
			// so their boundaries agree with image/gif.
			if (label == 0x01 && data[pos] != 12) || (label == 0xff && data[pos] == 0) {
				return errors.New("invalid GIF extension")
			}
		case 0x2c:
			if pos+9 > len(data) {
				return io.ErrUnexpectedEOF
			}
			frames++
			if frames > maxGIFFrames {
				return errors.New("GIF exceeds 512 frame limit")
			}
			pixels += int64(le.Uint16(data[pos+4:])) * int64(le.Uint16(data[pos+6:]))
			if pixels > maxGIFPixels {
				return errors.New("GIF exceeds cumulative frame pixel limit")
			}
			pos += 9 + colorTableBytes(data[pos+8]) + 1 // descriptor, local palette, LZW code size
		default:
			return errors.New("invalid GIF block")
		}
		for {
			if pos >= len(data) {
				return io.ErrUnexpectedEOF
			}
			size := int(data[pos])
			pos++
			if size == 0 {
				break
			}
			pos += size
		}
	}
	return io.ErrUnexpectedEOF
}
