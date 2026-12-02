// Copyright 2020 The Go Authors. All rights reserved.
// Code-directory layout adapted from Go's cmd/internal/codesign package.
// The BSD-style license is reproduced in web/licenses.txt.

package gamebundle

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"debug/macho"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// SignMacApp seals the fixed exported app layout with a SHA-256 ad-hoc signature.
// The Mach-O layout follows the Go toolchain's cmd/internal/codesign package.
// No signing identity or platform command is required on the exporting computer.
func SignMacApp(executable, info, helper []byte, files map[string][]byte) ([]byte, []byte, error) {
	hashes, err := macCodeHashes(helper)
	if err != nil {
		return nil, nil, err
	}
	seal := macResources(files, hashes)
	parts, fat, err := macSlices(executable)
	if err != nil {
		return nil, nil, err
	}
	for i := range parts {
		parts[i].data, err = signMacSlice(parts[i].data, info, seal)
		if err != nil {
			return nil, nil, err
		}
	}
	if !fat {
		return parts[0].data, seal, nil
	}
	out := make([]byte, 8+20*len(parts))
	binary.BigEndian.PutUint32(out, macho.MagicFat)
	binary.BigEndian.PutUint32(out[4:], uint32(len(parts)))
	for i, part := range parts {
		alignment := 1 << part.align
		offset := (len(out) + alignment - 1) &^ (alignment - 1)
		out = append(out, make([]byte, offset-len(out))...)
		header := out[8+i*20:]
		for j, value := range []uint32{part.cpu, part.subcpu, uint32(offset), uint32(len(part.data)), part.align} {
			binary.BigEndian.PutUint32(header[j*4:], value)
		}
		out = append(out, part.data...)
	}
	return out, seal, nil
}

type macSlice struct {
	data               []byte
	cpu, subcpu, align uint32
}

func macSlices(data []byte) ([]macSlice, bool, error) {
	if len(data) < 4 {
		return nil, false, errors.New("macOS 게임 실행 파일이 잘못되었습니다.")
	}
	if binary.BigEndian.Uint32(data) != macho.MagicFat {
		return []macSlice{{data: data}}, false, nil
	}
	f, err := macho.NewFatFile(bytes.NewReader(data))
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	parts := make([]macSlice, 0, len(f.Arches))
	for _, arch := range f.Arches {
		end := uint64(arch.Offset) + uint64(arch.Size)
		if end > uint64(len(data)) || arch.Align > 20 {
			return nil, false, errors.New("macOS 게임 아키텍처의 위치를 확인하세요.")
		}
		parts = append(parts, macSlice{data[arch.Offset:end], uint32(arch.Cpu), arch.SubCpu, arch.Align})
	}
	return parts, true, nil
}

type signatureBlob struct {
	slot uint32
	data []byte
}

func macSignature(data []byte) (int, int, int, []signatureBlob, error) {
	f, err := macho.NewFile(bytes.NewReader(data))
	if err != nil {
		return 0, 0, 0, nil, err
	}
	defer f.Close()
	if f.Magic != macho.Magic64 || f.ByteOrder != binary.LittleEndian {
		return 0, 0, 0, nil, errors.New("지원하지 않는 macOS 실행 파일 형식입니다.")
	}
	commandOffset, signatureOffset, signatureSize, linkedit := 32, 0, 0, 0
	for _, load := range f.Loads {
		raw := load.Raw()
		if len(raw) < 8 {
			return 0, 0, 0, nil, errors.New("macOS 실행 명령이 잘못되었습니다.")
		}
		if binary.LittleEndian.Uint32(raw) == 0x1d && len(raw) >= 16 {
			signatureOffset = int(binary.LittleEndian.Uint32(raw[8:]))
			signatureSize = int(binary.LittleEndian.Uint32(raw[12:]))
		}
		if segment, ok := load.(*macho.Segment); ok && segment.Name == "__LINKEDIT" {
			linkedit = commandOffset
		}
		commandOffset += len(raw)
	}
	if signatureOffset <= 0 || signatureSize < 12 || signatureOffset+signatureSize != len(data) || linkedit == 0 {
		return 0, 0, 0, nil, errors.New("macOS 실행 파일의 서명 위치를 확인하세요.")
	}
	sig := data[signatureOffset:]
	if binary.BigEndian.Uint32(sig) != 0xfade0cc0 {
		return 0, 0, 0, nil, errors.New("macOS 실행 파일의 서명 형식이 잘못되었습니다.")
	}
	count := int(binary.BigEndian.Uint32(sig[8:]))
	if count < 1 || count > 16 || 12+count*8 > len(sig) {
		return 0, 0, 0, nil, errors.New("macOS 서명 항목 수를 확인하세요.")
	}
	blobs := make([]signatureBlob, 0, count)
	for i := 0; i < count; i++ {
		entry := sig[12+i*8:]
		slot, offset := binary.BigEndian.Uint32(entry), int(binary.BigEndian.Uint32(entry[4:]))
		if offset < 12+count*8 || offset+8 > len(sig) {
			return 0, 0, 0, nil, errors.New("macOS 서명 항목 위치를 확인하세요.")
		}
		length := int(binary.BigEndian.Uint32(sig[offset+4:]))
		if length < 8 || offset+length > len(sig) {
			return 0, 0, 0, nil, errors.New("macOS 서명 항목 크기를 확인하세요.")
		}
		blobs = append(blobs, signatureBlob{slot, bytes.Clone(sig[offset : offset+length])})
	}
	return signatureOffset, signatureSize, linkedit, blobs, nil
}

func signMacSlice(data, info, resources []byte) ([]byte, error) {
	offset, _, linkedit, blobs, err := macSignature(data)
	if err != nil {
		return nil, err
	}
	var directory []byte
	for i := range blobs {
		if blobs[i].slot != 0 {
			continue
		}
		old := blobs[i].data
		if len(old) < 88 || binary.BigEndian.Uint32(old) != 0xfade0c02 || old[36] != 32 || old[37] != 2 || old[39] > 20 || binary.BigEndian.Uint32(old[44:]) != 0 {
			return nil, errors.New("지원하지 않는 macOS 코드 해시 형식입니다.")
		}
		hashOffset, special := int(binary.BigEndian.Uint32(old[16:])), int(binary.BigEndian.Uint32(old[24:]))
		codeSlots := int(binary.BigEndian.Uint32(old[28:]))
		pageSize := 1 << old[39]
		if special > 16 || hashOffset-special*32 < 88 || hashOffset+codeSlots*32 != len(old) || codeSlots != (offset+pageSize-1)/pageSize {
			return nil, errors.New("macOS 코드 해시 범위를 확인하세요.")
		}
		extra := max(0, 3-special) * 32
		directory = append(bytes.Clone(old[:hashOffset-special*32]), make([]byte, extra)...)
		directory = append(directory, old[hashOffset-special*32:]...)
		hashOffset += extra
		binary.BigEndian.PutUint32(directory[4:], uint32(len(directory)))
		binary.BigEndian.PutUint32(directory[16:], uint32(hashOffset))
		binary.BigEndian.PutUint32(directory[24:], uint32(max(3, special)))
		infoHash, resourcesHash := sha256.Sum256(info), sha256.Sum256(resources)
		copy(directory[hashOffset-32:], infoHash[:])
		copy(directory[hashOffset-96:], resourcesHash[:])
		blobs[i].data = directory
	}
	if directory == nil {
		return nil, errors.New("macOS 코드 서명이 없습니다.")
	}
	size := 12 + 8*len(blobs)
	for _, blob := range blobs {
		size += len(blob.data)
	}
	allocated := (size + 15) &^ 15
	out := append(bytes.Clone(data[:offset]), make([]byte, allocated)...)
	// Header and __LINKEDIT changes are themselves covered by the page hashes.
	for command, i := 0, 32; command < int(binary.LittleEndian.Uint32(out[16:])); command++ {
		kind, length := binary.LittleEndian.Uint32(out[i:]), int(binary.LittleEndian.Uint32(out[i+4:]))
		if kind == 0x1d {
			binary.LittleEndian.PutUint32(out[i+12:], uint32(allocated))
		}
		i += length
	}
	segmentOffset := binary.LittleEndian.Uint64(out[linkedit+40:])
	fileSize := uint64(len(out)) - segmentOffset
	binary.LittleEndian.PutUint64(out[linkedit+48:], fileSize)
	if fileSize > binary.LittleEndian.Uint64(out[linkedit+32:]) {
		binary.LittleEndian.PutUint64(out[linkedit+32:], (fileSize+16383)&^16383)
	}
	hashOffset, pageSize := int(binary.BigEndian.Uint32(directory[16:])), 1<<directory[39]
	for start, slot := 0, 0; start < offset; start, slot = start+pageSize, slot+1 {
		digest := sha256.Sum256(out[start:min(start+pageSize, offset)])
		copy(directory[hashOffset+slot*32:], digest[:])
	}
	sig := out[offset:]
	binary.BigEndian.PutUint32(sig, 0xfade0cc0)
	binary.BigEndian.PutUint32(sig[4:], uint32(size))
	binary.BigEndian.PutUint32(sig[8:], uint32(len(blobs)))
	position := 12 + 8*len(blobs)
	for i, blob := range blobs {
		binary.BigEndian.PutUint32(sig[12+i*8:], blob.slot)
		binary.BigEndian.PutUint32(sig[16+i*8:], uint32(position))
		copy(sig[position:], blob.data)
		position += len(blob.data)
	}
	return out, nil
}

func macCodeHashes(data []byte) ([]string, error) {
	parts, _, err := macSlices(data)
	if err != nil {
		return nil, err
	}
	var hashes []string
	for _, part := range parts {
		_, _, _, blobs, err := macSignature(part.data)
		if err != nil {
			return nil, err
		}
		found := false
		for _, blob := range blobs {
			if blob.slot == 0 {
				if len(blob.data) < 40 || blob.data[36] != 32 || blob.data[37] != 2 {
					return nil, errors.New("macOS 게임 창의 코드 해시 형식을 확인하세요.")
				}
				digest := sha256.Sum256(blob.data)
				hashes = append(hashes, hex.EncodeToString(digest[:20]))
				found = true
			}
		}
		if !found {
			return nil, errors.New("macOS 게임 창의 코드 서명을 확인하세요.")
		}
	}
	return hashes, nil
}

func xmlString(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func macResources(files map[string][]byte, hashes []string) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>files</key><dict>`)
	keys := make([]string, 0, len(files))
	for name := range files {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	for _, name := range keys {
		digest := sha1.Sum(files[name])
		fmt.Fprintf(&b, "<key>%s</key><data>%s</data>", xmlString(name), base64.StdEncoding.EncodeToString(digest[:]))
	}
	b.WriteString(`</dict><key>files2</key><dict><key>MacOS/GameUI</key><dict>`)
	cdhash, _ := hex.DecodeString(hashes[0])
	fmt.Fprintf(&b, "<key>cdhash</key><data>%s</data><key>requirement</key><string>", base64.StdEncoding.EncodeToString(cdhash))
	var requirements []string
	for _, h := range hashes {
		requirements = append(requirements, `cdhash H"`+h+`"`)
	}
	b.WriteString(xmlString(strings.Join(requirements, " or ")))
	b.WriteString(`</string></dict>`)
	for _, name := range keys {
		digest := sha256.Sum256(files[name])
		fmt.Fprintf(&b, "<key>%s</key><dict><key>hash2</key><data>%s</data></dict>", xmlString(name), base64.StdEncoding.EncodeToString(digest[:]))
	}
	b.WriteString(`</dict><key>rules</key><dict><key>^Resources/</key><true/></dict><key>rules2</key><dict>
<key>^.*</key><true/>
<key>^(.*/)?\.DS_Store$</key><dict><key>omit</key><true/><key>weight</key><integer>2000</integer></dict>
<key>^MacOS/</key><dict><key>nested</key><true/><key>weight</key><integer>10</integer></dict>
<key>^Resources/</key><dict><key>weight</key><integer>20</integer></dict>
<key>^Info\.plist$</key><dict><key>omit</key><true/><key>weight</key><integer>20</integer></dict>
</dict></dict></plist>`)
	return []byte(b.String())
}
