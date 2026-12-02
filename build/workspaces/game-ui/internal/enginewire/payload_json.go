package enginewire

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"unicode/utf8"
)

// PayloadJSON uses compact UTF-8 JSON, matching JSON.stringify's escaping for
// authored data. Go's HTML/script escaping would otherwise charge <>& and the
// Unicode line separators differently from the native editors and JS runtime.
// This encoder is for pipe payloads only: exported HTML keeps HTML-safe quoting.
func PayloadJSON(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(raw) {
		return nil, errors.New("통신 JSON은 UTF-8이어야 합니다.")
	}
	// Never normalize malformed/duplicate-key RawMessage data into valid input.
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := consume(d, 0); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("통신 JSON 값은 하나여야 합니다.")
	}
	// encoding/json replaces an unpaired surrogate with U+FFFD. Reject it
	// instead so a malformed authored string cannot silently change on a pipe.
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' {
			continue
		}
		if raw[i+1] != 'u' {
			i++
			continue
		}
		code, _ := strconv.ParseUint(string(raw[i+2:i+6]), 16, 16)
		if code >= 0xD800 && code <= 0xDBFF {
			if i+12 > len(raw) || raw[i+6] != '\\' || raw[i+7] != 'u' {
				return nil, errors.New("통신 JSON의 유니코드 쌍을 확인하세요.")
			}
			low, err := strconv.ParseUint(string(raw[i+8:i+12]), 16, 16)
			if err != nil || low < 0xDC00 || low > 0xDFFF {
				return nil, errors.New("통신 JSON의 유니코드 쌍을 확인하세요.")
			}
			i += 11
		} else if code >= 0xDC00 && code <= 0xDFFF {
			return nil, errors.New("통신 JSON의 유니코드 쌍을 확인하세요.")
		} else {
			i += 5
		}
	}
	var normalized any
	d = json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber() // Preserve integer spelling and precision for later typed validation.
	if err := d.Decode(&normalized); err != nil {
		return nil, err
	}
	raw, err = json.Marshal(normalized)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); {
		if raw[i] != '"' {
			out = append(out, raw[i])
			i++
			continue
		}
		start := i
		i++
		for i < len(raw) {
			if raw[i] == '\\' {
				i += 2
				continue
			}
			if raw[i] == '"' {
				i++
				break
			}
			i++
		}
		var text string
		if err := json.Unmarshal(raw[start:i], &text); err != nil {
			return nil, err
		}
		out = append(out, '"')
		for j := 0; j < len(text); j++ {
			c := text[j]
			switch c {
			case '"', '\\':
				out = append(out, '\\', c)
			case '\b':
				out = append(out, '\\', 'b')
			case '\f':
				out = append(out, '\\', 'f')
			case '\n':
				out = append(out, '\\', 'n')
			case '\r':
				out = append(out, '\\', 'r')
			case '\t':
				out = append(out, '\\', 't')
			default:
				if c < 32 {
					const hex = "0123456789abcdef"
					out = append(out, '\\', 'u', '0', '0', hex[c>>4], hex[c&15])
				} else {
					out = append(out, c)
				}
			}
		}
		out = append(out, '"')
	}
	return out, nil
}
