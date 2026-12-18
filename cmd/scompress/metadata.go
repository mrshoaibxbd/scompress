package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"strings"
)

type pngMetadataChunk struct {
	typ string
	raw []byte
}

func imageMetadata(path, format string, mode metadataMode) ([]byte, error) {
	if mode == metadataNone {
		return nil, nil
	}
	switch format {
	case "jpeg":
		return readJPEGMetadata(path, mode)
	case "png":
		return readPNGMetadata(path, mode)
	case "gif", "webp":
		if mode >= metadataKeep {
			return nil, fmt.Errorf("--keep-metadata is not available for %s yet; use the default privacy mode or --no-metadata", format)
		}
		return nil, nil
	default:
		return nil, nil
	}
}

const (
	keepICC metadataMode = 1 << (iota + 2)
	keepEXIF
	keepIPTC
	keepXMP
	keepComments
	maxMetadata = 8 << 20
)

func retention(value string) (metadataMode, error) {
	var mode metadataMode
	for _, name := range strings.Split(value, ",") {
		switch name {
		case "icc":
			mode |= keepICC
		case "exif":
			mode |= keepEXIF
		case "iptc":
			mode |= keepIPTC
		case "xmp":
			mode |= keepXMP
		case "comments":
			mode |= keepComments
		default:
			return 0, fmt.Errorf("unknown metadata class %q", name)
		}
	}
	return mode, nil
}

// readJPEGMetadata extracts metadata markers before the first scan. The default
// privacy mode keeps only embedded ICC color profiles; --keep-metadata also
// retains EXIF, XMP, IPTC and comments. EXIF orientation is normalized because
// the decoded pixels have already been rotated into their displayed orientation.
func readJPEGMetadata(path string, mode metadataMode) ([]byte, error) {
	f, err := openInput(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	var head [2]byte
	if _, err = io.ReadFull(r, head[:]); err != nil || head != [2]byte{255, 216} {
		return nil, errors.New("invalid JPEG header")
	}
	var out []byte
	for {
		marker, err := r.ReadByte()
		if err != nil {
			return nil, err
		}
		for marker == 255 {
			marker, err = r.ReadByte()
			if err != nil {
				return nil, err
			}
		}
		if marker == 0xda || marker == 0xd9 {
			return out, nil
		}
		if marker == 1 || marker >= 0xd0 && marker <= 0xd7 {
			continue
		}
		if _, err = io.ReadFull(r, head[:]); err != nil {
			return nil, err
		}
		n := int(binary.BigEndian.Uint16(head[:])) - 2
		if n < 0 {
			return nil, errors.New("invalid JPEG marker length")
		}
		if marker != 0xe1 && marker != 0xe2 && marker != 0xed && marker != 0xfe {
			if _, err = io.CopyN(io.Discard, r, int64(n)); err != nil {
				return nil, err
			}
			continue
		}
		payload := make([]byte, n)
		if _, err = io.ReadFull(r, payload); err != nil {
			return nil, err
		}
		var class metadataMode
		switch {
		case marker == 0xe2 && hasPrefix(payload, []byte("ICC_PROFILE\x00")):
			class = keepICC
		case marker == 0xe1 && hasPrefix(payload, []byte("Exif\x00\x00")):
			class = keepEXIF
		case marker == 0xe1 && hasPrefix(payload, []byte("http://ns.adobe.com/x")):
			class = keepXMP
		case marker == 0xed:
			class = keepIPTC
		case marker == 0xfe:
			class = keepComments
		}
		if mode == metadataKeep || mode&class != 0 || mode == metadataPrivacy && class == keepICC {
			if len(out)+4+n > maxMetadata {
				return nil, errors.New("retained metadata exceeds 8 MiB")
			}
			start := len(out)
			out = append(out, 255, marker, head[0], head[1])
			out = append(out, payload...)
			if class == keepEXIF {
				normalizeEXIFOrientationMarker(out[start:])
			}
		}
	}
}

func normalizeEXIFOrientationMarker(segment []byte) {
	// JPEG marker (2 bytes), segment length (2 bytes), then EXIF payload.
	if len(segment) < 18 || segment[0] != 0xff || segment[1] != 0xe1 {
		return
	}
	payload := segment[4:]
	if len(payload) < 14 || string(payload[:6]) != "Exif\x00\x00" {
		return
	}
	tiff := payload[6:]
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return
	}
	if order.Uint16(tiff[2:4]) != 42 {
		return
	}
	offset := int(order.Uint32(tiff[4:8]))
	if offset < 8 || offset+2 > len(tiff) {
		return
	}
	count := int(order.Uint16(tiff[offset : offset+2]))
	entry := offset + 2
	for i := 0; i < count; i++ {
		pos := entry + i*12
		if pos+12 > len(tiff) {
			return
		}
		tag := order.Uint16(tiff[pos : pos+2])
		typeID := order.Uint16(tiff[pos+2 : pos+4])
		valueCount := order.Uint32(tiff[pos+4 : pos+8])
		if tag == 0x0112 && typeID == 3 && valueCount >= 1 {
			order.PutUint16(tiff[pos+8:pos+10], 1)
			return
		}
	}
}

func insertJPEGMetadata(encoded, metadata []byte) ([]byte, error) {
	if len(metadata) == 0 {
		return encoded, nil
	}
	if len(encoded) < 2 || encoded[0] != 0xff || encoded[1] != 0xd8 {
		return nil, errors.New("cannot insert metadata into invalid JPEG output")
	}
	insertAt := 2
	// jpeg.Encode writes a JFIF APP0 marker immediately after SOI. Keep that
	// marker in its conventional position, then add the retained metadata.
	if len(encoded) >= 6 && encoded[2] == 0xff && encoded[3] == 0xe0 {
		segmentLength := int(binary.BigEndian.Uint16(encoded[4:6]))
		end := 4 + segmentLength
		if segmentLength >= 2 && end <= len(encoded) {
			insertAt = end
		}
	}
	out := make([]byte, 0, len(encoded)+len(metadata))
	out = append(out, encoded[:insertAt]...)
	out = append(out, metadata...)
	out = append(out, encoded[insertAt:]...)
	return out, nil
}

func readPNGMetadata(path string, mode metadataMode) ([]byte, error) {
	f, err := openInput(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var head [8]byte
	if _, err = io.ReadFull(f, head[:]); err != nil || string(head[:]) != "\x89PNG\r\n\x1a\n" {
		return nil, errors.New("invalid PNG signature")
	}
	var out []byte
	for {
		if _, err = io.ReadFull(f, head[:]); err != nil {
			return nil, err
		}
		n := int64(binary.BigEndian.Uint32(head[:4])) + 4
		keep := false
		switch string(head[4:]) {
		case "IEND":
			return out, nil
		case "iCCP":
			keep = mode == metadataKeep || mode == metadataPrivacy || mode&keepICC != 0
		case "cHRM", "gAMA", "sBIT", "sRGB", "pHYs":
			keep = mode == metadataPrivacy || mode == metadataKeep
		case "eXIf":
			keep = mode == metadataKeep || mode&keepEXIF != 0
		case "tEXt", "zTXt", "iTXt":
			keep = mode == metadataKeep
		}
		if !keep {
			if _, err = f.Seek(n, io.SeekCurrent); err != nil {
				return nil, err
			}
			continue
		}
		if int64(len(out))+8+n > maxMetadata {
			return nil, errors.New("retained metadata exceeds 8 MiB")
		}
		out = append(out, head[:]...)
		start := len(out)
		out = append(out, make([]byte, n)...)
		if _, err = io.ReadFull(f, out[start:]); err != nil {
			return nil, err
		}
	}
}

func parsePNGChunks(data []byte) ([]pngMetadataChunk, error) {
	return parsePNGChunkSequence(data, true)
}

func parsePNGChunkSequence(data []byte, requireIHDR bool) ([]pngMetadataChunk, error) {
	const signature = "\x89PNG\r\n\x1a\n"
	if len(data) < 8 || string(data[:8]) != signature {
		return nil, errors.New("invalid PNG signature")
	}
	var chunks []pngMetadataChunk
	for pos := 8; pos+12 <= len(data); {
		length64 := uint64(binary.BigEndian.Uint32(data[pos : pos+4]))
		if length64 > uint64(len(data)) || uint64(pos)+12+length64 > uint64(len(data)) {
			return nil, errors.New("invalid PNG chunk length")
		}
		length := int(length64)
		typ := string(data[pos+4 : pos+8])
		end := pos + 12 + length
		raw := data[pos:end]
		chunks = append(chunks, pngMetadataChunk{typ: typ, raw: raw})
		pos = end
		if typ == "IEND" {
			break
		}
	}
	if requireIHDR && (len(chunks) == 0 || chunks[0].typ != "IHDR") {
		return nil, errors.New("PNG is missing IHDR")
	}
	return chunks, nil
}

func insertPNGMetadata(encoded, metadata []byte) ([]byte, error) {
	if len(metadata) == 0 {
		return encoded, nil
	}
	metadataChunks, err := parsePNGChunkSequence(append([]byte("\x89PNG\r\n\x1a\n"), metadata...), false)
	if err != nil {
		return nil, fmt.Errorf("invalid saved PNG metadata: %w", err)
	}
	outputChunks, err := parsePNGChunks(encoded)
	if err != nil {
		return nil, fmt.Errorf("cannot insert metadata into PNG output: %w", err)
	}
	var beforePalette, beforeIDAT [][]byte
	for _, chunk := range metadataChunks {
		switch chunk.typ {
		case "cHRM", "gAMA", "iCCP", "sBIT", "sRGB":
			beforePalette = append(beforePalette, chunk.raw)
		default:
			beforeIDAT = append(beforeIDAT, chunk.raw)
		}
	}

	var out []byte
	out = append(out, []byte("\x89PNG\r\n\x1a\n")...)
	insertedPalette := false
	insertedBeforeIDAT := false
	for _, chunk := range outputChunks {
		if chunk.typ == "IHDR" {
			out = append(out, chunk.raw...)
			if !insertedPalette {
				for _, raw := range beforePalette {
					out = append(out, raw...)
				}
				insertedPalette = true
			}
			continue
		}
		if chunk.typ == "IDAT" && !insertedBeforeIDAT {
			for _, raw := range beforeIDAT {
				out = append(out, raw...)
			}
			insertedBeforeIDAT = true
		}
		out = append(out, chunk.raw...)
	}
	if !insertedBeforeIDAT {
		return nil, errors.New("PNG output has no IDAT chunk")
	}
	return out, nil
}

// makePNGChunk is useful in tests and validates the CRC of preserved chunk data.
func makePNGChunk(typ string, payload []byte) []byte {
	chunk := make([]byte, 12+len(payload))
	binary.BigEndian.PutUint32(chunk[:4], uint32(len(payload)))
	copy(chunk[4:8], typ)
	copy(chunk[8:8+len(payload)], payload)
	binary.BigEndian.PutUint32(chunk[8+len(payload):], crc32.ChecksumIEEE(chunk[4:8+len(payload)]))
	return chunk
}

func hasPrefix(data, prefix []byte) bool {
	if len(data) < len(prefix) {
		return false
	}
	for i := range prefix {
		if data[i] != prefix[i] {
			return false
		}
	}
	return true
}
