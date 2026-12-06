package studioapp

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"
	"testing"
)

func gameUITestPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewNRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func gameUITestChunk(kind string, body []byte) []byte {
	chunk := make([]byte, len(body)+12)
	binary.BigEndian.PutUint32(chunk, uint32(len(body)))
	copy(chunk[4:], kind)
	copy(chunk[8:], body)
	binary.BigEndian.PutUint32(chunk[len(chunk)-4:], crc32.ChecksumIEEE(chunk[4:len(chunk)-4]))
	return chunk
}

func gameUITestInsertChunk(data []byte, kind string, body []byte) []byte {
	copy := append([]byte{}, data[:len(data)-12]...)
	copy = append(copy, gameUITestChunk(kind, body)...)
	return append(copy, data[len(data)-12:]...)
}

func gameUITestChangeChunk(data []byte, kind string, change func([]byte)) []byte {
	copy := bytes.Clone(data)
	for at := 8; at < len(copy); {
		n := int(binary.BigEndian.Uint32(copy[at : at+4]))
		if string(copy[at+4:at+8]) == kind {
			change(copy[at+8 : at+8+n])
			binary.BigEndian.PutUint32(copy[at+8+n:at+12+n], crc32.ChecksumIEEE(copy[at+4:at+8+n]))
			break
		}
		at += n + 12
	}
	return copy
}

func TestGameUIPNGRejectsMalformedStructureCRCAnimationAndPixelData(t *testing.T) {
	valid := gameUITestPNG(t, 2, 1)
	encode := base64.StdEncoding.EncodeToString
	if info, err := inspectGameUIPNG(encode(valid)); err != nil || info.Width != 2 || info.Height != 1 || info.RGBABytes != 8 || info.FileBytes != len(valid) {
		t.Fatal("valid PNG rejected", info, err)
	}
	badCRC := gameUITestInsertChunk(valid, "tEXt", []byte("label\x00hello"))
	badCRC[len(badCRC)-13] ^= 1 // last ancillary CRC, not the IEND CRC
	badLength := bytes.Clone(valid)
	binary.BigEndian.PutUint32(badLength[8:12], ^uint32(0))
	badIEND := append(bytes.Clone(valid[:len(valid)-12]), gameUITestChunk("IEND", []byte{1})...)
	duplicateHeader := append(bytes.Clone(valid[:33]), valid[8:]...)
	for name, data := range map[string][]byte{
		"signature":             []byte("not PNG"),
		"truncated signature":   valid[:7],
		"missing IEND":          valid[:len(valid)-12],
		"trailing data":         append(bytes.Clone(valid), 0),
		"nonempty IEND":         badIEND,
		"ancillary bad CRC":     badCRC,
		"chunk length overflow": badLength,
		"duplicate IHDR":        duplicateHeader,
		"unsupported critical":  gameUITestInsertChunk(valid, "ABCD", nil),
		"reserved lowercase":    gameUITestInsertChunk(valid, "abca", nil),
		"nonletter chunk":       gameUITestInsertChunk(valid, "a1CA", nil),
		"APNG control":          gameUITestInsertChunk(valid, "acTL", make([]byte, 8)),
		"APNG frame control":    gameUITestInsertChunk(valid, "fcTL", make([]byte, 26)),
		"APNG frame data":       gameUITestInsertChunk(valid, "fdAT", make([]byte, 4)),
		"late palette":          gameUITestInsertChunk(valid, "PLTE", []byte{1, 2, 3}),
		"noncontiguous IDAT":    gameUITestInsertChunk(gameUITestInsertChunk(valid, "tEXt", []byte("x\x00y")), "IDAT", nil),
		"width too large":       gameUITestChangeChunk(valid, "IHDR", func(raw []byte) { binary.BigEndian.PutUint32(raw, 2049) }),
		"height zero":           gameUITestChangeChunk(valid, "IHDR", func(raw []byte) { binary.BigEndian.PutUint32(raw[4:], 0) }),
		"invalid pixels valid CRC": gameUITestChangeChunk(valid, "IDAT", func(raw []byte) {
			for i := range raw {
				raw[i] = 0
			}
		}),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := inspectGameUIPNG(encode(data)); err == nil {
				t.Fatal("invalid PNG accepted")
			}
		})
	}
	canonical := encode(valid)
	for name, value := range map[string]string{
		"newline":       canonical[:4] + "\n" + canonical[4:],
		"leading space": " " + canonical,
		"unpadded":      string(bytes.TrimRight([]byte(canonical), "=")),
		"empty":         "",
	} {
		t.Run(name, func(t *testing.T) {
			// Some valid fixture lengths are divisible by three. Exercise missing
			// padding using a separately valid ancillary payload in that case.
			if name == "unpadded" && value == canonical {
				value = string(bytes.TrimRight([]byte(encode(gameUITestInsertChunk(valid, "tEXt", []byte("x\x00")))), "="))
			}
			if _, err := inspectGameUIPNG(value); err == nil {
				t.Fatal("noncanonical base64 accepted")
			}
		})
	}
}

func TestGameUIPNGFileAndDecodedAggregateBudgets(t *testing.T) {
	valid := gameUITestPNG(t, 1, 1)
	// Ancillary bytes count toward the source-file budget even when the pixel
	// dimensions and compressed image data are tiny.
	exact := gameUITestInsertChunk(valid, "vpAg", bytes.Repeat([]byte{'x'}, gameUIMaxImageBytes-len(valid)-12))
	if len(exact) != gameUIMaxImageBytes {
		t.Fatal("bad budget fixture")
	}
	if _, err := inspectGameUIPNG(base64.StdEncoding.EncodeToString(exact)); err != nil {
		t.Fatal("4 MiB PNG rejected", err)
	}
	tooLarge := gameUITestInsertChunk(valid, "vpAg", bytes.Repeat([]byte{'x'}, gameUIMaxImageBytes-len(valid)-11))
	if _, err := inspectGameUIPNG(base64.StdEncoding.EncodeToString(tooLarge)); err == nil {
		t.Fatal("PNG over 4 MiB accepted")
	}
	ui := &GameUI{Images: []GameUIImage{{ID: "large", Name: "large", PNG: base64.StdEncoding.EncodeToString(exact)}, {ID: "tiny", Name: "tiny", PNG: base64.StdEncoding.EncodeToString(valid)}}}
	if _, err := gameUIImageMetadata(ui); err == nil {
		t.Fatal("aggregate source-file budget exceeded without rejection")
	}
	largePixels := base64.StdEncoding.EncodeToString(gameUITestPNG(t, 2048, 2048))
	ui.Images = []GameUIImage{}
	for i := 0; i < 2; i++ {
		ui.Images = append(ui.Images, GameUIImage{ID: fmt.Sprintf("p%d", i), Name: "Large pixels", PNG: largePixels})
	}
	if _, err := gameUIImageMetadata(ui); err != nil {
		t.Fatal("exact 32 MiB decoded RGBA budget rejected", err)
	}
	ui.Images = append(ui.Images, GameUIImage{ID: "p2", Name: "Over decoded budget", PNG: base64.StdEncoding.EncodeToString(valid)})
	if _, err := gameUIImageMetadata(ui); err == nil {
		t.Fatal("small PNG file bypassed aggregate decoded RGBA budget")
	}
}
