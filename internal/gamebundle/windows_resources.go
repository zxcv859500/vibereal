package gamebundle

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image/png"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"vibereal.studio/editor/internal/gamerelease"
)

const (
	windowsTemplateLimit       = 128 << 20
	windowsResourceLimit       = 16 << 20
	windowsExportLimit   int64 = windowsTemplateLimit + windowsResourceLimit + MaxProjectBytes + int64(footerSize)
	windowsIconLimit           = 4 << 20
)

var winLE = binary.LittleEndian

type WindowsPlayerSettings struct {
	WindowPreset    int
	WindowMode      int
	GraphicsQuality int
	InteractionKey  string
}

type winResourceKey struct{ kind, id, language uint32 }
type winResource struct {
	data     []byte
	codepage uint32
}
type winSection struct {
	header, virtual, address, rawSize, raw uint32
	flags                                  uint32
}
type winImage struct {
	data               []byte
	optional, checksum uint32
	sections           []winSection
	resource           winSection
	resources          map[winResourceKey]winResource
}

func winError(reason string) error { return fmt.Errorf("Windows 게임 리소스: %s", reason) }
func winRange(start, size uint32, limit int) bool {
	return uint64(start)+uint64(size) <= uint64(limit)
}
func winAlign(n, alignment uint32) (uint32, error) {
	v := (uint64(n) + uint64(alignment) - 1) &^ (uint64(alignment) - 1)
	if v > math.MaxUint32 {
		return 0, winError("정렬한 크기가 범위를 넘습니다.")
	}
	return uint32(v), nil
}
func winOverlap(a, sizeA, b, sizeB uint32) bool {
	return uint64(a) < uint64(b)+uint64(sizeB) && uint64(b) < uint64(a)+uint64(sizeA)
}

// BrandWindowsPlayer rewrites only the terminal resource section of a verified,
// unsigned Go player template. The caller must first use OpenTemplate's contract
// and checksum validation. This is deliberately not an arbitrary PE editor.
// The returned PE checksum covers this PE only; after AppendProject, the caller
// must call FinalizeWindowsChecksum on its still-private output file.
func BrandWindowsPlayer(template []byte, target, title, versionString string, build int, iconICO []byte, windowSettings ...int) ([]byte, error) {
	preset, mode, quality := 0, 0, 0
	if len(windowSettings) > 3 {
		return nil, winError("게임 기본 창 설정 인자 수를 확인하세요.")
	}
	if len(windowSettings) > 0 {
		preset = windowSettings[0]
	}
	if len(windowSettings) > 1 {
		mode = windowSettings[1]
	}
	if len(windowSettings) > 2 {
		quality = windowSettings[2]
	}
	return BrandWindowsPlayerWithSettings(template, target, title, versionString, build, iconICO, WindowsPlayerSettings{
		WindowPreset: preset, WindowMode: mode, GraphicsQuality: quality, InteractionKey: gamerelease.DefaultInteractionKey,
	})
}

// BrandWindowsPlayerWithSettings writes creator defaults to reserved RCDATA
// resources after validating the unsigned player template.
func BrandWindowsPlayerWithSettings(template []byte, target, title, versionString string, build int, iconICO []byte, settings WindowsPlayerSettings) ([]byte, error) {
	preset, mode, quality := settings.WindowPreset, settings.WindowMode, settings.GraphicsQuality
	if preset < 0 || preset > 3 {
		return nil, winError("게임 기본 창 크기를 확인하세요.")
	}
	if mode < 0 || mode > 1 {
		return nil, winError("게임 기본 창 모드를 확인하세요.")
	}
	if quality < 0 || quality > 1 {
		return nil, winError("게임 기본 그래픽 품질을 확인하세요.")
	}
	if !gamerelease.ValidInteractionKey(settings.InteractionKey) {
		return nil, winError("게임 기본 상호작용 키를 확인하세요.")
	}
	if !utf8.ValidString(title) || utf8.RuneCountInString(title) < 1 || utf8.RuneCountInString(title) > 80 || strings.ContainsFunc(title, func(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' }) {
		return nil, winError("게임 이름은 제어 문자가 없는 올바른 UTF-8 1~80자여야 합니다.")
	}
	gameVersion, err := winVersionNumbers(versionString, build, 9999)
	if err != nil {
		return nil, err
	}
	image, err := parseWindowsPlayer(template, target)
	if err != nil {
		return nil, err
	}
	versionKey := winResourceKey{16, 1, 0x409}
	version, found := image.resources[versionKey]
	if !found {
		return nil, winError("엔진 버전 리소스가 없습니다.")
	}
	for key := range image.resources {
		if key.kind == 16 && key != versionKey {
			return nil, winError("예상하지 않은 추가 버전 리소스입니다.")
		}
	}
	version.data, err = brandWindowsVersion(version.data, title, versionString, gameVersion)
	if err != nil {
		return nil, err
	}
	image.resources[versionKey] = version
	windowPresetKey := winResourceKey{10, 12, 0x409}
	if _, found := image.resources[windowPresetKey]; found {
		return nil, winError("템플릿에 예약된 기본 창 크기 리소스가 이미 있습니다.")
	}
	windowPresetData := make([]byte, 4)
	winLE.PutUint32(windowPresetData, uint32(preset))
	image.resources[windowPresetKey] = winResource{data: windowPresetData}
	windowModeKey := winResourceKey{10, 13, 0x409}
	if _, found := image.resources[windowModeKey]; found {
		return nil, winError("템플릿에 예약된 기본 창 모드 리소스가 이미 있습니다.")
	}
	windowModeData := make([]byte, 4)
	winLE.PutUint32(windowModeData, uint32(mode))
	image.resources[windowModeKey] = winResource{data: windowModeData}
	graphicsQualityKey := winResourceKey{10, 14, 0x409}
	if _, found := image.resources[graphicsQualityKey]; found {
		return nil, winError("템플릿에 예약된 기본 그래픽 품질 리소스가 이미 있습니다.")
	}
	graphicsQualityData := make([]byte, 4)
	winLE.PutUint32(graphicsQualityData, uint32(quality))
	image.resources[graphicsQualityKey] = winResource{data: graphicsQualityData}
	interactionKeyKey := winResourceKey{10, 15, 0x409}
	if _, found := image.resources[interactionKeyKey]; found {
		return nil, winError("템플릿에 예약된 기본 상호작용 키 리소스가 이미 있습니다.")
	}
	image.resources[interactionKeyKey] = winResource{data: []byte(settings.InteractionKey)}
	if iconICO != nil {
		frames, err := parseWindowsICO(iconICO)
		if err != nil {
			return nil, err
		}
		if err := replaceWindowsIcon(image.resources, frames); err != nil {
			return nil, err
		}
	}
	resourceBytes, err := encodeWindowsResources(image.resources, image.resource.address)
	if err != nil {
		return nil, err
	}
	rawSize, err := winAlign(uint32(len(resourceBytes)), 512)
	if err != nil || uint64(image.resource.raw)+uint64(rawSize) > windowsTemplateLimit+windowsResourceLimit {
		return nil, winError("새 리소스가 실행 파일 크기 한도를 넘습니다.")
	}
	sizeOfImage, err := winAlign(image.resource.address+uint32(len(resourceBytes)), 4096)
	if err != nil || uint64(image.resource.address)+uint64(len(resourceBytes)) > math.MaxUint32 {
		return nil, winError("새 리소스의 가상 주소가 범위를 넘습니다.")
	}
	initialized := int64(winLE.Uint32(template[image.optional+8:])) + int64(rawSize) - int64(image.resource.rawSize)
	if initialized < 0 || initialized > math.MaxUint32 {
		return nil, winError("초기화 데이터 크기가 범위를 넘습니다.")
	}
	out := make([]byte, int(image.resource.raw)+int(rawSize))
	copy(out, template[:image.resource.raw])
	copy(out[image.resource.raw:], resourceBytes)
	winLE.PutUint32(out[image.resource.header+8:], uint32(len(resourceBytes)))
	winLE.PutUint32(out[image.resource.header+16:], rawSize)
	winLE.PutUint32(out[image.optional+8:], uint32(initialized))
	winLE.PutUint32(out[image.optional+56:], sizeOfImage)
	winLE.PutUint32(out[image.optional+132:], uint32(len(resourceBytes)))
	winLE.PutUint32(out[image.checksum:], 0)
	winLE.PutUint32(out[image.checksum:], windowsChecksum(out, image.checksum))
	return out, nil
}

func parseWindowsPlayer(data []byte, target string) (*winImage, error) {
	machine := uint16(0)
	switch target {
	case "windows-amd64":
		machine = 0x8664
	case "windows-arm64":
		machine = 0xaa64
	default:
		return nil, winError("지원하지 않는 배포 대상입니다.")
	}
	if len(data) < 64 || len(data) > windowsTemplateLimit || string(data[:2]) != "MZ" {
		return nil, winError("실행 파일 헤더·크기를 확인하세요.")
	}
	pe := winLE.Uint32(data[60:])
	if pe < 64 || pe%4 != 0 || !winRange(pe, 24+240, len(data)) || string(data[pe:pe+4]) != "PE\x00\x00" {
		return nil, winError("PE 헤더가 잘못되었습니다.")
	}
	n, optional := winLE.Uint16(data[pe+6:]), pe+24
	if winLE.Uint16(data[pe+4:]) != machine || n < 2 || n > 96 || winLE.Uint16(data[pe+20:]) != 240 ||
		winLE.Uint16(data[pe+22:])&0x2002 != 2 || winLE.Uint16(data[optional:]) != 0x20b ||
		winLE.Uint16(data[optional+68:]) != 2 || winLE.Uint32(data[optional+108:]) != 16 ||
		winLE.Uint32(data[optional+32:]) != 4096 || winLE.Uint32(data[optional+36:]) != 512 {
		return nil, winError("현재 템플릿의 PE32+·GUI·정렬 형식과 다릅니다.")
	}
	tableEnd := optional + 240 + uint32(n)*40
	headers := winLE.Uint32(data[optional+60:])
	if !winRange(optional+240, uint32(n)*40, len(data)) || headers < tableEnd || headers%512 != 0 || headers > uint32(len(data)) {
		return nil, winError("섹션 헤더 범위가 잘못되었습니다.")
	}
	image := &winImage{data: data, optional: optional, checksum: optional + 64}
	lastRaw, lastVirtual := headers, uint32(4096)
	for i := uint32(0); i < uint32(n); i++ {
		p := optional + 240 + i*40
		s := winSection{p, winLE.Uint32(data[p+8:]), winLE.Uint32(data[p+12:]), winLE.Uint32(data[p+16:]), winLE.Uint32(data[p+20:]), winLE.Uint32(data[p+36:])}
		if s.virtual == 0 || s.rawSize == 0 || s.raw != lastRaw || s.raw%512 != 0 || s.rawSize%512 != 0 ||
			!winRange(s.raw, s.rawSize, len(data)) || s.address%4096 != 0 || s.address < lastVirtual ||
			uint64(s.address)+uint64(max(s.virtual, s.rawSize)) > math.MaxUint32 || !bytes.Equal(data[p+24:p+36], make([]byte, 12)) {
			return nil, winError("겹치거나 지원하지 않는 섹션 배치입니다.")
		}
		lastRaw = s.raw + s.rawSize
		lastVirtual, _ = winAlign(s.address+max(s.virtual, s.rawSize), 4096)
		if lastVirtual == 0 {
			return nil, winError("섹션 가상 주소가 범위를 넘습니다.")
		}
		image.sections = append(image.sections, s)
		if string(bytes.TrimRight(data[p:p+8], "\x00")) == ".rsrc" {
			if i != uint32(n)-1 || s.flags != 0x40000040 || s.virtual > s.rawSize {
				return nil, winError("리소스는 마지막 읽기 전용 데이터 섹션이어야 합니다.")
			}
			image.resource = s
		}
	}
	r := image.resource
	if r.raw == 0 || lastRaw != uint32(len(data)) || winLE.Uint32(data[optional+56:]) != lastVirtual ||
		winLE.Uint32(data[optional+128:]) != r.address || winLE.Uint32(data[optional+132:]) != r.virtual ||
		!bytes.Equal(data[r.raw+r.virtual:r.raw+r.rawSize], make([]byte, r.rawSize-r.virtual)) {
		return nil, winError("마지막 리소스·이미지 크기 또는 기존 overlay를 확인하세요.")
	}
	// Go retains a four-byte string table in .symtab even with zero symbols.
	// It remains before .rsrc and is never relocated or rewritten.
	symbols := winLE.Uint32(data[pe+12:])
	if winLE.Uint32(data[pe+16:]) != 0 || (symbols != 0 && (!winRange(symbols, 4, int(r.raw)) || symbols < headers)) {
		return nil, winError("지원하지 않는 COFF 기호 테이블입니다.")
	}
	entry := winLE.Uint32(data[optional+16:])
	entryOK := false
	for _, s := range image.sections[:len(image.sections)-1] {
		if s.flags&0x20000000 != 0 && entry >= s.address && uint64(entry) < uint64(s.address)+uint64(s.virtual) {
			entryOK = true
		}
	}
	if !entryOK {
		return nil, winError("시작 주소가 실행 코드 섹션에 없습니다.")
	}
	for i := uint32(0); i < 16; i++ {
		p := optional + 112 + i*8
		address, size := winLE.Uint32(data[p:]), winLE.Uint32(data[p+4:])
		if address == 0 && size == 0 {
			continue
		}
		if i == 2 {
			continue
		}
		// Certificates use file offsets; accepting them would invalidate the
		// signature. Other directory types are outside the shipped Go layout.
		if (i != 1 && i != 3 && i != 5 && i != 12) || address == 0 || size == 0 {
			return nil, winError("서명 또는 지원하지 않는 PE 디렉터리입니다.")
		}
		if _, ok := image.beforeResource(address, size); !ok {
			return nil, winError("다른 PE 디렉터리가 리소스를 참조하거나 범위를 벗어납니다.")
		}
	}
	if err := image.checkRelocations(); err != nil {
		return nil, err
	}
	if err := image.checkImports(); err != nil {
		return nil, err
	}
	if err := image.checkExceptions(machine); err != nil {
		return nil, err
	}
	resources, err := readWindowsResources(data[r.raw:r.raw+r.virtual], r.address)
	if err != nil {
		return nil, err
	}
	image.resources = resources
	return image, nil
}

func (p *winImage) beforeResource(address, size uint32) (uint32, bool) {
	for _, s := range p.sections[:len(p.sections)-1] {
		if address >= s.address && uint64(address)+uint64(size) <= uint64(s.address)+uint64(s.rawSize) {
			return s.raw + address - s.address, true
		}
	}
	return 0, false
}

// Validate the loader-visible pointers in the only ancillary directories the
// current Go templates use. Arbitrary instruction/data bytes are not scanned as
// pointers: their authenticity is established by OpenTemplate's SHA contract.
func (p *winImage) checkImports() error {
	base := p.optional + 120
	address, size := winLE.Uint32(p.data[base:]), winLE.Uint32(p.data[base+4:])
	if size == 0 {
		return nil
	}
	offset, _ := p.beforeResource(address, size)
	bad := func() error {
		return winError("가져오기 디렉터리의 문자열·포인터가 리소스를 참조하거나 손상되었습니다.")
	}
	cstring := func(address uint32, skip uint32) bool {
		if _, ok := p.beforeResource(address, skip+1); !ok {
			return false
		}
		for n := skip; n < 4096; n++ {
			if uint64(address)+uint64(n) > math.MaxUint32 {
				return false
			}
			at, ok := p.beforeResource(address+n, 1)
			if !ok {
				return false
			}
			if p.data[at] == 0 {
				return n > skip
			}
		}
		return false
	}
	iatAddress, iatSize := winLE.Uint32(p.data[p.optional+208:]), winLE.Uint32(p.data[p.optional+212:])
	for cursor := uint32(0); cursor+20 <= size; cursor += 20 {
		if cursor >= 128*20 {
			return bad()
		}
		entry := p.data[offset+cursor : offset+cursor+20]
		if bytes.Equal(entry, make([]byte, 20)) {
			return nil
		}
		lookup, name, iat := winLE.Uint32(entry), winLE.Uint32(entry[12:]), winLE.Uint32(entry[16:])
		if lookup == 0 || iat == 0 || winLE.Uint32(entry[4:]) != 0 || winLE.Uint32(entry[8:]) != 0 || !cstring(name, 0) {
			return bad()
		}
		ended := false
		for i := uint32(0); i < 8192; i++ {
			if uint64(lookup)+uint64(i)*8+8 > math.MaxUint32 || uint64(iat)+uint64(i)*8+8 > math.MaxUint32 {
				return bad()
			}
			l, ok := p.beforeResource(lookup+i*8, 8)
			if !ok {
				return bad()
			}
			a, ok := p.beforeResource(iat+i*8, 8)
			if !ok || iat+i*8 < iatAddress || uint64(iat)+uint64(i)*8+8 > uint64(iatAddress)+uint64(iatSize) {
				return bad()
			}
			value := winLE.Uint64(p.data[l:])
			if value != winLE.Uint64(p.data[a:]) {
				return bad()
			}
			if value == 0 {
				ended = true
				break
			}
			if value>>63 != 0 {
				if value & ^uint64(0x800000000000ffff) != 0 || value&65535 == 0 {
					return bad()
				}
			} else if value > math.MaxUint32 || !cstring(uint32(value), 2) {
				return bad()
			}
		}
		if !ended {
			return bad()
		}
	}
	return bad()
}

func (p *winImage) executableRange(address, size uint32) bool {
	for _, s := range p.sections[:len(p.sections)-1] {
		if s.flags&0x20000000 != 0 && address >= s.address && uint64(address)+uint64(size) <= uint64(s.address)+uint64(s.virtual) {
			return true
		}
	}
	return false
}

func (p *winImage) checkExceptions(machine uint16) error {
	address, size := winLE.Uint32(p.data[p.optional+136:]), winLE.Uint32(p.data[p.optional+140:])
	if size == 0 {
		return nil
	}
	bad := func() error { return winError("지원하지 않는 예외·unwind 리소스 참조입니다.") }
	// Current ARM64 Go templates have no exception directory. Do not guess at
	// packed ARM unwind records if a future compiler changes that contract.
	if machine != 0x8664 || size%12 != 0 {
		return bad()
	}
	offset, _ := p.beforeResource(address, size)
	for i := uint32(0); i < size; i += 12 {
		start, end, unwind := winLE.Uint32(p.data[offset+i:]), winLE.Uint32(p.data[offset+i+4:]), winLE.Uint32(p.data[offset+i+8:])
		if end <= start || !p.executableRange(start, end-start) {
			return bad()
		}
		u, ok := p.beforeResource(unwind, 4)
		if !ok {
			return bad()
		}
		header := p.data[u : u+4]
		flags := header[0] >> 3
		if header[0]&7 != 1 || flags > 3 || flags == 3 {
			return bad()
		}
		length := uint32(4) + ((uint32(header[2])+1)&^1)*2
		if flags != 0 {
			length += 4
		}
		if _, ok := p.beforeResource(unwind, length); !ok {
			return bad()
		}
		if flags != 0 && !p.executableRange(winLE.Uint32(p.data[u+length-4:]), 1) {
			return bad()
		}
	}
	return nil
}

func (p *winImage) checkRelocations() error {
	base := p.optional + 112 + 5*8
	address, size := winLE.Uint32(p.data[base:]), winLE.Uint32(p.data[base+4:])
	if size == 0 {
		return nil
	}
	offset, _ := p.beforeResource(address, size)
	raw := p.data[offset : offset+size]
	imageBase := winLE.Uint64(p.data[p.optional+24:])
	if imageBase > math.MaxUint64-uint64(p.resource.address)-uint64(p.resource.rawSize) {
		return winError("이미지 기준 주소가 범위를 넘습니다.")
	}
	for cursor := uint32(0); cursor < size; {
		if size-cursor < 8 {
			return winError("재배치 블록이 잘렸습니다.")
		}
		page, length := winLE.Uint32(raw[cursor:]), winLE.Uint32(raw[cursor+4:])
		if page%4096 != 0 || length < 8 || length%4 != 0 || length > size-cursor {
			return winError("재배치 블록 범위가 잘못되었습니다.")
		}
		for i := cursor + 8; i < cursor+length; i += 2 {
			entry := winLE.Uint16(raw[i:])
			if entry>>12 == 0 {
				continue
			}
			if entry>>12 != 10 || uint64(page)+uint64(entry&0xfff) > math.MaxUint32 {
				return winError("지원하지 않는 재배치 항목입니다.")
			}
			target, ok := p.beforeResource(page+uint32(entry&0xfff), 8)
			if !ok {
				return winError("재배치가 리소스를 참조합니다.")
			}
			value := winLE.Uint64(p.data[target:])
			if value >= imageBase+uint64(p.resource.address) && value < imageBase+uint64(p.resource.address)+uint64(p.resource.rawSize) {
				return winError("다른 섹션의 포인터가 리소스를 참조합니다.")
			}
		}
		cursor += length
	}
	return nil
}

func readWindowsResources(raw []byte, address uint32) (map[winResourceKey]winResource, error) {
	if len(raw) < 16 || len(raw) > windowsResourceLimit {
		return nil, winError("리소스 크기를 확인하세요.")
	}
	type span struct{ start, size uint32 }
	var spans []span
	claim := func(start, size uint32) bool {
		if size == 0 || !winRange(start, size, len(raw)) {
			return false
		}
		for _, s := range spans {
			if winOverlap(start, size, s.start, s.size) {
				return false
			}
		}
		spans = append(spans, span{start, size})
		return true
	}
	result := make(map[winResourceKey]winResource)
	var walk func(uint32, []uint32) error
	walk = func(offset uint32, path []uint32) error {
		if offset%4 != 0 || !winRange(offset, 16, len(raw)) || len(spans) > 2048 {
			return winError("리소스 디렉터리 범위를 확인하세요.")
		}
		count := uint32(winLE.Uint16(raw[offset+14:]))
		if winLE.Uint16(raw[offset+12:]) != 0 || count == 0 || count > 512 || !bytes.Equal(raw[offset:offset+12], make([]byte, 12)) || !claim(offset, 16+8*count) {
			return winError("중복·이름형 또는 겹치는 리소스 디렉터리입니다.")
		}
		var previous uint32
		for i := uint32(0); i < count; i++ {
			p := offset + 16 + 8*i
			id, target := winLE.Uint32(raw[p:]), winLE.Uint32(raw[p+4:])
			if id > 65535 || (i > 0 && id <= previous) || (len(path) < 2 && id == 0) {
				return winError("정렬되지 않거나 잘못된 리소스 ID입니다.")
			}
			previous = id
			if len(path) < 2 {
				if target&0x80000000 == 0 {
					return winError("리소스 디렉터리 깊이가 잘못되었습니다.")
				}
				if err := walk(target&0x7fffffff, append(slices.Clone(path), id)); err != nil {
					return err
				}
			} else {
				if target&0x80000000 != 0 || target%4 != 0 || !claim(target, 16) || len(result) >= 512 {
					return winError("리소스 데이터 항목이 잘못되었습니다.")
				}
				rva, size := winLE.Uint32(raw[target:]), winLE.Uint32(raw[target+4:])
				if rva < address || rva%4 != 0 || winLE.Uint32(raw[target+12:]) != 0 || !claim(rva-address, size) {
					return winError("리소스 데이터가 겹치거나 범위를 벗어납니다.")
				}
				result[winResourceKey{path[0], path[1], id}] = winResource{raw[rva-address : rva-address+size], winLE.Uint32(raw[target+8:])}
			}
		}
		return nil
	}
	if err := walk(0, nil); err != nil {
		return nil, err
	}
	slices.SortFunc(spans, func(a, b span) int { return int(a.start) - int(b.start) })
	end := uint32(0)
	for _, s := range spans {
		if !bytes.Equal(raw[end:s.start], make([]byte, s.start-end)) {
			return nil, winError("리소스 사이에 알 수 없는 데이터가 있습니다.")
		}
		end = s.start + s.size
	}
	if !bytes.Equal(raw[end:], make([]byte, uint32(len(raw))-end)) {
		return nil, winError("리소스 뒤에 알 수 없는 데이터가 있습니다.")
	}
	return result, nil
}

func encodeWindowsResources(resources map[winResourceKey]winResource, address uint32) ([]byte, error) {
	if len(resources) == 0 || len(resources) > 512 {
		return nil, winError("리소스 항목 수를 확인하세요.")
	}
	keys := make([]winResourceKey, 0, len(resources))
	for k := range resources {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b winResourceKey) int {
		for i, x := range []uint32{a.kind, a.id, a.language} {
			y := []uint32{b.kind, b.id, b.language}[i]
			if x < y {
				return -1
			}
			if x > y {
				return 1
			}
		}
		return 0
	})
	out := make([]byte, 0, 4096)
	reserve := func(n int) (uint32, error) {
		if n < 0 || n > windowsResourceLimit-len(out)-3 {
			return 0, winError("리소스 합계는 16 MiB까지입니다.")
		}
		out = append(out, make([]byte, -len(out)&3)...)
		p := uint32(len(out))
		out = append(out, make([]byte, n)...)
		return p, nil
	}
	var write func([]winResourceKey, int) (uint32, error)
	write = func(items []winResourceKey, depth int) (uint32, error) {
		id := func(k winResourceKey) uint32 { return []uint32{k.kind, k.id, k.language}[depth] }
		var groups [][]winResourceKey
		for _, k := range items {
			if len(groups) == 0 || id(groups[len(groups)-1][0]) != id(k) {
				groups = append(groups, nil)
			}
			groups[len(groups)-1] = append(groups[len(groups)-1], k)
		}
		start, err := reserve(16 + 8*len(groups))
		if err != nil {
			return 0, err
		}
		winLE.PutUint16(out[start+14:], uint16(len(groups)))
		for i, group := range groups {
			entry := start + 16 + 8*uint32(i)
			winLE.PutUint32(out[entry:], id(group[0]))
			var target uint32
			if depth < 2 {
				target, err = write(group, depth+1)
				target |= 0x80000000
			} else {
				target, err = reserve(16)
				if err == nil {
					value := resources[group[0]]
					var p uint32
					p, err = reserve(len(value.data))
					if err == nil && uint64(address)+uint64(p) <= math.MaxUint32 {
						copy(out[p:], value.data)
						winLE.PutUint32(out[target:], address+p)
						winLE.PutUint32(out[target+4:], uint32(len(value.data)))
						winLE.PutUint32(out[target+8:], value.codepage)
					} else if err == nil {
						err = winError("리소스 주소가 범위를 넘습니다.")
					}
				}
			}
			if err != nil {
				return 0, err
			}
			winLE.PutUint32(out[entry+4:], target)
		}
		return start, nil
	}
	_, err := write(keys, 0)
	return out, err
}

type winVersionBlock struct {
	key      string
	kind     uint16
	value    []byte
	children []winVersionBlock
}

func winUTF16(raw []byte) (string, error) {
	if len(raw)%2 != 0 {
		return "", winError("UTF-16 길이가 잘못되었습니다.")
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = winLE.Uint16(raw[2*i:])
	}
	for i := 0; i < len(units); i++ {
		if units[i] >= 0xd800 && units[i] <= 0xdbff {
			if i+1 >= len(units) || units[i+1] < 0xdc00 || units[i+1] > 0xdfff {
				return "", winError("UTF-16 서로게이트가 잘못되었습니다.")
			}
			i++
		} else if units[i] >= 0xdc00 && units[i] <= 0xdfff {
			return "", winError("UTF-16 서로게이트가 잘못되었습니다.")
		}
	}
	return string(utf16.Decode(units)), nil
}
func winUTF16Bytes(s string) []byte {
	units := utf16.Encode([]rune(s))
	out := make([]byte, 2*len(units))
	for i, u := range units {
		winLE.PutUint16(out[2*i:], u)
	}
	return out
}

func readWindowsVersion(raw []byte) (winVersionBlock, error) {
	var parse func(int, int, int) (winVersionBlock, int, error)
	parse = func(start, limit, depth int) (winVersionBlock, int, error) {
		bad := func() (winVersionBlock, int, error) {
			return winVersionBlock{}, 0, winError("버전 리소스 블록을 확인하세요.")
		}
		if depth > 4 || start+6 > limit {
			return bad()
		}
		length, valueLength, kind := int(winLE.Uint16(raw[start:])), int(winLE.Uint16(raw[start+2:])), winLE.Uint16(raw[start+4:])
		end := start + length
		if length < 8 || end > limit || kind > 1 {
			return bad()
		}
		p := start + 6
		for p+2 <= end && winLE.Uint16(raw[p:]) != 0 {
			p += 2
		}
		if p+2 > end {
			return bad()
		}
		key, err := winUTF16(raw[start+6 : p])
		if err != nil || strings.ContainsRune(key, 0) {
			return bad()
		}
		p = (p + 5) &^ 3
		if kind == 1 {
			valueLength *= 2
		}
		if p+valueLength > end {
			return bad()
		}
		node := winVersionBlock{key: key, kind: kind, value: raw[p : p+valueLength]}
		p = (p + valueLength + 3) &^ 3
		seen := map[string]bool{}
		for p < end {
			if end-p <= 3 && bytes.Equal(raw[p:end], make([]byte, end-p)) {
				break
			}
			child, following, err := parse(p, end, depth+1)
			if err != nil {
				return winVersionBlock{}, 0, err
			}
			if seen[child.key] {
				return bad()
			}
			seen[child.key] = true
			node.children = append(node.children, child)
			p = (following + 3) &^ 3
		}
		return node, end, nil
	}
	if len(raw) == 0 || len(raw) > 65535 {
		return winVersionBlock{}, winError("버전 리소스 크기를 확인하세요.")
	}
	node, end, err := parse(0, len(raw), 0)
	if err == nil && end != len(raw) {
		err = winError("버전 리소스 뒤에 데이터가 있습니다.")
	}
	return node, err
}

func encodeWindowsVersion(node winVersionBlock) ([]byte, error) {
	key := winUTF16Bytes(node.key + "\x00")
	out := make([]byte, 6)
	out = append(out, key...)
	out = append(out, make([]byte, -len(out)&3)...)
	n := len(node.value)
	if node.kind == 1 {
		n /= 2
	}
	if n > 65535 {
		return nil, winError("버전 문자열이 너무 깁니다.")
	}
	winLE.PutUint16(out[2:], uint16(n))
	winLE.PutUint16(out[4:], node.kind)
	out = append(out, node.value...)
	for _, child := range node.children {
		out = append(out, make([]byte, -len(out)&3)...)
		raw, err := encodeWindowsVersion(child)
		if err != nil {
			return nil, err
		}
		out = append(out, raw...)
	}
	if len(out) > 65535 {
		return nil, winError("버전 리소스가 너무 큽니다.")
	}
	winLE.PutUint16(out, uint16(len(out)))
	return out, nil
}
func winVersionNumbers(version string, build, maxBuild int) ([4]uint16, error) {
	var result [4]uint16
	parts := strings.Split(version, ".")
	if len(parts) != 3 || build < 1 || build > maxBuild {
		return result, winError("출시 버전은 0~65535 세 정수, 빌드 번호는 허용 범위의 양수여야 합니다.")
	}
	for i, s := range parts {
		n, err := strconv.ParseUint(s, 10, 16)
		if err != nil || strconv.FormatUint(n, 10) != s {
			return result, winError("버전은 앞자리 0이 없는 세 정수여야 합니다.")
		}
		result[i] = uint16(n)
	}
	result[3] = uint16(build)
	return result, nil
}

func brandWindowsVersion(raw []byte, title, version string, numbers [4]uint16) ([]byte, error) {
	node, err := readWindowsVersion(raw)
	if err != nil {
		return nil, err
	}
	bad := func() ([]byte, error) {
		return nil, winError("엔진 player VERSIONINFO와 일치하지 않습니다.")
	}
	if node.key != "VS_VERSION_INFO" || node.kind != 0 || len(node.value) != 52 || len(node.children) != 2 {
		return bad()
	}
	fixed := make([]uint32, 13)
	for i := range fixed {
		fixed[i] = winLE.Uint32(node.value[4*i:])
	}
	if fixed[0] != 0xfeef04bd || fixed[1] != 0x10000 || fixed[2] != fixed[4] || fixed[3] != fixed[5] || !slices.Equal(fixed[6:], []uint32{0x3f, 0, 0x40004, 1, 0, 0, 0}) {
		return bad()
	}
	var stringsBlock, vars *winVersionBlock
	for i := range node.children {
		switch node.children[i].key {
		case "StringFileInfo":
			stringsBlock = &node.children[i]
		case "VarFileInfo":
			vars = &node.children[i]
		}
	}
	if stringsBlock == nil || vars == nil || stringsBlock.kind != 1 || vars.kind != 1 || len(stringsBlock.value) != 0 || len(vars.value) != 0 || len(stringsBlock.children) != 1 || len(vars.children) != 1 {
		return bad()
	}
	table := &stringsBlock.children[0]
	translation := vars.children[0]
	if table.key != "040904b0" || table.kind != 1 || len(table.value) != 0 || translation.key != "Translation" || translation.kind != 0 || len(translation.children) != 0 || !bytes.Equal(translation.value, []byte{9, 4, 0xb0, 4}) {
		return bad()
	}
	values := map[string]string{}
	for _, leaf := range table.children {
		if leaf.kind != 1 || len(leaf.children) != 0 || len(leaf.value) < 2 || !bytes.Equal(leaf.value[len(leaf.value)-2:], []byte{0, 0}) {
			return bad()
		}
		s, err := winUTF16(leaf.value[:len(leaf.value)-2])
		if err != nil || strings.ContainsRune(s, 0) {
			return bad()
		}
		values[leaf.key] = s
	}
	engineVersion := fmt.Sprintf("%d.%d.%d", fixed[2]>>16, fixed[2]&65535, fixed[3]>>16)
	engineBuild := int(fixed[3] & 65535)
	if _, err := winVersionNumbers(engineVersion, engineBuild, 65535); err != nil {
		return bad()
	}
	for key, want := range map[string]string{"FileDescription": "Vibereal Game Player", "InternalName": "Game", "OriginalFilename": "Game.exe", "ProductName": "Vibereal Studio", "FileVersion": engineVersion + "." + strconv.Itoa(engineBuild), "ProductVersion": engineVersion} {
		if values[key] != want {
			return bad()
		}
	}
	if _, exists := values["ViberealEngineVersion"]; exists {
		return bad()
	}
	if _, exists := values["ViberealEngineBuild"]; exists {
		return bad()
	}
	values["ProductName"], values["FileDescription"] = title, title
	values["FileVersion"] = version + "." + strconv.Itoa(int(numbers[3]))
	values["ProductVersion"] = version
	values["ViberealEngineVersion"], values["ViberealEngineBuild"] = engineVersion, strconv.Itoa(engineBuild)
	node.value = bytes.Clone(node.value)
	for _, i := range []int{2, 4} {
		winLE.PutUint32(node.value[4*i:], uint32(numbers[0])<<16|uint32(numbers[1]))
		winLE.PutUint32(node.value[4*(i+1):], uint32(numbers[2])<<16|uint32(numbers[3]))
	}
	table.children = nil
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		table.children = append(table.children, winVersionBlock{key: k, kind: 1, value: winUTF16Bytes(values[k] + "\x00")})
	}
	return encodeWindowsVersion(node)
}

type winIconFrame struct {
	size uint16
	data []byte
}

func parseWindowsICO(raw []byte) ([]winIconFrame, error) {
	bad := func() ([]winIconFrame, error) {
		return nil, winError("아이콘은 4 MiB 이하, 1~16개의 서로 다른 정사각형 RGB8/RGBA8 PNG를 담은 ICO여야 합니다.")
	}
	if len(raw) < 6 || len(raw) > windowsIconLimit || winLE.Uint16(raw) != 0 || winLE.Uint16(raw[2:]) != 1 {
		return bad()
	}
	n := int(winLE.Uint16(raw[4:]))
	if n < 1 || n > 16 || 6+16*n > len(raw) {
		return bad()
	}
	type span struct{ start, end uint32 }
	spans := []span{{0, uint32(6 + 16*n)}}
	seen := map[uint16]bool{}
	frames := make([]winIconFrame, 0, n)
	for i := 0; i < n; i++ {
		p := 6 + 16*i
		w, h := uint16(raw[p]), uint16(raw[p+1])
		if w == 0 {
			w = 256
		}
		if h == 0 {
			h = 256
		}
		size, offset := winLE.Uint32(raw[p+8:]), winLE.Uint32(raw[p+12:])
		if w != h || seen[w] || raw[p+2] != 0 || raw[p+3] != 0 || winLE.Uint16(raw[p+4:]) > 1 || winLE.Uint16(raw[p+6:]) != 32 || size == 0 || !winRange(offset, size, len(raw)) {
			return bad()
		}
		for _, s := range spans {
			if winOverlap(offset, size, s.start, s.end-s.start) {
				return bad()
			}
		}
		spans = append(spans, span{offset, offset + size})
		seen[w] = true
		data := raw[offset : offset+size]
		if err := validateWindowsIconPNG(data, w); err != nil {
			return nil, err
		}
		frames = append(frames, winIconFrame{w, data})
	}
	slices.SortFunc(spans, func(a, b span) int { return int(a.start) - int(b.start) })
	for i := 1; i < len(spans); i++ {
		if !bytes.Equal(raw[spans[i-1].end:spans[i].start], make([]byte, spans[i].start-spans[i-1].end)) {
			return bad()
		}
	}
	if int(spans[len(spans)-1].end) != len(raw) {
		return bad()
	}
	return frames, nil
}
func validateWindowsIconPNG(raw []byte, size uint16) error {
	bad := func() error {
		return winError("아이콘 PNG가 손상되었거나 RGB8/RGBA8·비애니메이션 형식이 아닙니다.")
	}
	if len(raw) < 33 || !bytes.Equal(raw[:8], []byte{137, 80, 78, 71, 13, 10, 26, 10}) {
		return bad()
	}
	end := false
	for cursor := uint32(8); cursor < uint32(len(raw)); {
		if !winRange(cursor, 12, len(raw)) {
			return bad()
		}
		length := binary.BigEndian.Uint32(raw[cursor:])
		if uint64(cursor)+12+uint64(length) > uint64(len(raw)) {
			return bad()
		}
		kind := string(raw[cursor+4 : cursor+8])
		chunk := raw[cursor+8 : cursor+8+length]
		if crc32.ChecksumIEEE(raw[cursor+4:cursor+8+length]) != binary.BigEndian.Uint32(raw[cursor+8+length:]) {
			return bad()
		}
		if cursor == 8 && (kind != "IHDR" || length != 13) {
			return bad()
		}
		if kind == "IHDR" && (cursor != 8 || length != 13 || binary.BigEndian.Uint32(chunk) != uint32(size) || binary.BigEndian.Uint32(chunk[4:]) != uint32(size) || (chunk[8] != 8 || (chunk[9] != 2 && chunk[9] != 6) || !bytes.Equal(chunk[10:], []byte{0, 0, 0}))) {
			return bad()
		}
		if kind == "acTL" || kind == "fcTL" || kind == "fdAT" {
			return bad()
		}
		cursor += 12 + length
		if kind == "IEND" {
			if length != 0 || cursor != uint32(len(raw)) {
				return bad()
			}
			end = true
		}
	}
	if !end {
		return bad()
	}
	image, err := png.Decode(bytes.NewReader(raw))
	if err != nil || image.Bounds().Dx() != int(size) || image.Bounds().Dy() != int(size) {
		return bad()
	}
	return nil
}

func replaceWindowsIcon(resources map[winResourceKey]winResource, frames []winIconFrame) error {
	main, other := map[winResourceKey]bool{}, map[winResourceKey]bool{}
	var groups []winResourceKey
	for key, value := range resources {
		if key.kind != 14 {
			continue
		}
		raw := value.data
		if len(raw) < 6 || winLE.Uint16(raw) != 0 || winLE.Uint16(raw[2:]) != 1 {
			return winError("기존 아이콘 그룹이 잘못되었습니다.")
		}
		n := int(winLE.Uint16(raw[4:]))
		if n < 1 || n > 256 || len(raw) != 6+14*n {
			return winError("기존 아이콘 그룹 크기가 잘못되었습니다.")
		}
		if key.id == 1 {
			groups = append(groups, key)
		}
		for i := 0; i < n; i++ {
			id := uint32(winLE.Uint16(raw[6+14*i+12:]))
			k := winResourceKey{3, id, key.language}
			v, ok := resources[k]
			if !ok || uint32(len(v.data)) != winLE.Uint32(raw[6+14*i+8:]) {
				return winError("기존 아이콘 그룹의 이미지 참조가 잘못되었습니다.")
			}
			if key.id == 1 {
				main[k] = true
			} else {
				other[k] = true
			}
		}
	}
	if len(groups) == 0 {
		return winError("기본 아이콘 그룹 1이 없습니다.")
	}
	for k := range main {
		if !other[k] {
			delete(resources, k)
		}
	}
	used := map[uint32]bool{}
	for k := range resources {
		if k.kind == 3 {
			used[k.id] = true
		}
	}
	ids := make([]uint16, len(frames))
	next := uint32(1)
	for i := range frames {
		for next <= 65535 && used[next] {
			next++
		}
		if next > 65535 {
			return winError("아이콘 ID가 부족합니다.")
		}
		ids[i] = uint16(next)
		used[next] = true
		next++
	}
	for _, key := range groups {
		group := make([]byte, 6+14*len(frames))
		winLE.PutUint16(group[2:], 1)
		winLE.PutUint16(group[4:], uint16(len(frames)))
		for i, f := range frames {
			p := 6 + 14*i
			group[p], group[p+1] = byte(f.size), byte(f.size)
			winLE.PutUint16(group[p+4:], 1)
			winLE.PutUint16(group[p+6:], 32)
			winLE.PutUint32(group[p+8:], uint32(len(f.data)))
			winLE.PutUint16(group[p+12:], ids[i])
			resources[winResourceKey{3, uint32(ids[i]), key.language}] = winResource{data: f.data}
		}
		value := resources[key]
		value.data = group
		resources[key] = value
	}
	return nil
}

func windowsChecksum(raw []byte, field uint32) uint32 {
	var sum uint64
	for i := 0; i < len(raw); i += 2 {
		if uint32(i) >= field && uint32(i) < field+4 {
			continue
		}
		v := uint16(raw[i])
		if i+1 < len(raw) {
			v |= uint16(raw[i+1]) << 8
		}
		sum += uint64(v)
		sum = (sum & 65535) + (sum >> 16)
	}
	sum = (sum & 65535) + (sum >> 16)
	return uint32(sum) + uint32(len(raw))
}

// FinalizeWindowsChecksum covers the entire private output, including the game
// overlay/footer. It does not append, truncate, sign, execute, or own the file.
// All paths restore the original seek position; callers must discard their
// temporary file if an I/O failure occurs (including a partial checksum write).
func FinalizeWindowsChecksum(file io.ReadWriteSeeker) (result error) {
	if file == nil {
		return winError("체크섬 파일이 없습니다.")
	}
	original, err := file.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	defer func() {
		position, err := file.Seek(original, io.SeekStart)
		if err == nil && position != original {
			err = errors.New("체크섬 파일 위치 복귀 실패")
		}
		result = errors.Join(result, err)
	}()
	length, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if length < 64 || length > windowsExportLimit {
		return winError("최종 실행 파일 크기를 확인하세요.")
	}
	seek := func(offset int64) error {
		p, err := file.Seek(offset, io.SeekStart)
		if err == nil && p != offset {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	if err := seek(0); err != nil {
		return err
	}
	var dos [64]byte
	if _, err := io.ReadFull(file, dos[:]); err != nil {
		return err
	}
	pe := int64(winLE.Uint32(dos[60:]))
	if string(dos[:2]) != "MZ" || pe < 64 || pe%4 != 0 || pe > length-24-68 {
		return winError("체크섬 PE 헤더를 확인하세요.")
	}
	if err := seek(pe); err != nil {
		return err
	}
	var header [24 + 68]byte
	if _, err := io.ReadFull(file, header[:]); err != nil {
		return err
	}
	if string(header[:4]) != "PE\x00\x00" || winLE.Uint16(header[20:]) != 240 || pe+24+int64(winLE.Uint16(header[20:])) > length || winLE.Uint16(header[24:]) != 0x20b {
		return winError("체크섬 PE32+ 헤더를 확인하세요.")
	}
	field := pe + 24 + 64
	if err := seek(0); err != nil {
		return err
	}
	buffer := make([]byte, 64<<10)
	var sum uint64
	for offset := int64(0); offset < length; {
		n := int(min(int64(len(buffer)), length-offset))
		if _, err := io.ReadFull(file, buffer[:n]); err != nil {
			return err
		}
		for i := 0; i < n; i += 2 {
			position := offset + int64(i)
			if position >= field && position < field+4 {
				continue
			}
			v := uint16(buffer[i])
			if i+1 < n {
				v |= uint16(buffer[i+1]) << 8
			}
			sum += uint64(v)
			sum = (sum & 65535) + (sum >> 16)
		}
		offset += int64(n)
	}
	end, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if end != length {
		return winError("계산 중 실행 파일 크기가 변경되었습니다.")
	}
	sum = (sum & 65535) + (sum >> 16)
	var value [4]byte
	winLE.PutUint32(value[:], uint32(sum)+uint32(length))
	if err := seek(field); err != nil {
		return err
	}
	n, err := file.Write(value[:])
	if err != nil {
		return err
	}
	if n != len(value) {
		return io.ErrShortWrite
	}
	return nil
}
