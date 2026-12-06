package gamerelease

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/png"
	"math"
)

type Icons struct {
	ICO  []byte
	ICNS []byte
}

// BuildIcons uses only the stored, validated PNG. No external tools or original
// paths are needed when another computer opens and exports the project.
func BuildIcons(icon *Icon) (Icons, error) {
	if icon == nil {
		return Icons{}, nil
	}
	info, err := InspectIcon(icon.PNG)
	if err != nil {
		return Icons{}, err
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(icon.PNG)
	if err != nil {
		return Icons{}, err
	}
	source, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return Icons{}, err
	}
	encoded := make(map[int][]byte)
	for _, size := range []int{16, 32, 48, 64, 128, 256, 512, 1024} {
		if size > info.Width {
			continue
		}
		var output bytes.Buffer
		if err := png.Encode(&output, resizeIcon(source, size)); err != nil {
			return Icons{}, err
		}
		encoded[size] = output.Bytes()
	}
	var result Icons
	sizes := []int{16, 32, 48, 64, 128, 256}
	result.ICO = make([]byte, 6+16*len(sizes))
	binary.LittleEndian.PutUint16(result.ICO[2:], 1)
	binary.LittleEndian.PutUint16(result.ICO[4:], uint16(len(sizes)))
	for index, size := range sizes {
		entry := result.ICO[6+16*index : 6+16*(index+1)]
		entry[0], entry[1] = byte(size), byte(size) // 0 encodes 256.
		binary.LittleEndian.PutUint16(entry[4:], 1)
		binary.LittleEndian.PutUint16(entry[6:], 32)
		binary.LittleEndian.PutUint32(entry[8:], uint32(len(encoded[size])))
		binary.LittleEndian.PutUint32(entry[12:], uint32(len(result.ICO)))
		result.ICO = append(result.ICO, encoded[size]...)
	}
	result.ICNS = []byte{'i', 'c', 'n', 's', 0, 0, 0, 0}
	for _, item := range []struct {
		kind string
		size int
	}{{"icp4", 16}, {"icp5", 32}, {"icp6", 64}, {"ic07", 128}, {"ic08", 256}, {"ic09", 512}, {"ic10", 1024}, {"ic11", 32}, {"ic12", 64}, {"ic13", 256}, {"ic14", 512}} {
		data := encoded[item.size]
		if data == nil {
			continue
		}
		header := make([]byte, 8)
		copy(header, item.kind)
		binary.BigEndian.PutUint32(header[4:], uint32(8+len(data)))
		result.ICNS = append(result.ICNS, header...)
		result.ICNS = append(result.ICNS, data...)
	}
	binary.BigEndian.PutUint32(result.ICNS[4:], uint32(len(result.ICNS)))
	return result, nil
}

// Interpolate premultiplied channels, preventing hidden RGB at transparent edges
// from producing colored fringes. Keep all outputs in standard 8-bit PNG.
func resizeIcon(source image.Image, size int) *image.RGBA {
	output := image.NewRGBA(image.Rect(0, 0, size, size))
	bounds := source.Bounds()
	for y := 0; y < size; y++ {
		sy := math.Max(0, math.Min(float64(bounds.Dy()-1), (float64(y)+0.5)*float64(bounds.Dy())/float64(size)-0.5))
		y0 := int(sy)
		y1 := min(y0+1, bounds.Dy()-1)
		fy := sy - float64(y0)
		for x := 0; x < size; x++ {
			sx := math.Max(0, math.Min(float64(bounds.Dx()-1), (float64(x)+0.5)*float64(bounds.Dx())/float64(size)-0.5))
			x0 := int(sx)
			x1 := min(x0+1, bounds.Dx()-1)
			fx := sx - float64(x0)
			var values [4][4]uint32
			for index, point := range []image.Point{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}} {
				values[index][0], values[index][1], values[index][2], values[index][3] = source.At(bounds.Min.X+point.X, bounds.Min.Y+point.Y).RGBA()
			}
			pixel := output.Pix[output.PixOffset(x, y):]
			for channel := 0; channel < 4; channel++ {
				top := float64(values[0][channel])*(1-fx) + float64(values[1][channel])*fx
				bottom := float64(values[2][channel])*(1-fx) + float64(values[3][channel])*fx
				pixel[channel] = byte(math.Floor((top*(1-fy)+bottom*fy)/257 + 0.5))
			}
		}
	}
	return output
}
