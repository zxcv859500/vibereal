package studioapp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"sort"
)

// writeHTMLProjectJSONToContext writes the top-level fields from a compact
// json.Marshal result without decoding every value into RawMessage copies or
// assembling a second project-sized JSON buffer. Extra fields replace core
// fields with the same key, matching assignment into the old RawMessage map.
func writeHTMLProjectJSONToContext(ctx context.Context, dst io.Writer, core []byte, extra map[string]htmlJSONFieldWriter) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	coreFields, err := scanHTMLJSONProjectFields(ctx, core)
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(coreFields)+len(extra))
	seen := make(map[string]struct{}, len(coreFields)+len(extra))
	for key := range coreFields {
		seen[key] = struct{}{}
		keys = append(keys, key)
	}
	for key, write := range extra {
		if write == nil {
			return errors.New("HTML 프로젝트 JSON 필드 writer가 비어 있습니다.")
		}
		if _, ok := seen[key]; !ok {
			keys = append(keys, key)
			seen[key] = struct{}{}
		}
	}
	sort.Strings(keys)
	writer := htmlExportContextWriter{ctx: ctx, dst: dst}
	if _, err := writer.WriteString("{"); err != nil {
		return err
	}
	for index, key := range keys {
		if err := ctx.Err(); err != nil {
			return err
		}
		if index > 0 {
			if _, err := writer.WriteString(","); err != nil {
				return err
			}
		}
		encodedKey, err := json.Marshal(key)
		if err != nil {
			return err
		}
		if _, err := writer.Write(encodedKey); err != nil {
			return err
		}
		if _, err := writer.WriteString(":"); err != nil {
			return err
		}
		if write := extra[key]; write != nil {
			if err := write(ctx, writer); err != nil {
				return err
			}
		} else if _, err := writer.Write(coreFields[key]); err != nil {
			return err
		}
	}
	if _, err := writer.WriteString("}"); err != nil {
		return err
	}
	return ctx.Err()
}

// scanHTMLJSONProjectFields indexes slices into json.Marshal output. The
// caller supplies valid JSON; json.Valid keeps this helper defensive without
// allocating RawMessage copies for nested project values.
func scanHTMLJSONProjectFields(ctx context.Context, source []byte) (map[string][]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !json.Valid(source) {
		return nil, errors.New("HTML 프로젝트 JSON이 올바른 JSON이 아닙니다.")
	}
	fields, err := scanTopLevelJSONFields(ctx, source)
	if err != nil {
		return nil, err
	}
	return fields, nil
}

// scanTopLevelJSONFields indexes top-level JSON object values as slices into
// source. It leaves full lexical and schema validation to the caller.
func scanTopLevelJSONFields(ctx context.Context, source []byte) (map[string][]byte, error) {
	return scanTopLevelJSONFieldsWithVisitor(ctx, source, nil)
}

func scanTopLevelJSONFieldsWithVisitor(ctx context.Context, source []byte, visit func(string, []byte)) (map[string][]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	position := skipJSONWhitespace(source, 0)
	if position >= len(source) || source[position] != '{' {
		return nil, errors.New("JSON 최상위 값은 객체여야 합니다.")
	}
	position++
	fields := make(map[string][]byte)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		position = skipJSONWhitespace(source, position)
		if position < len(source) && source[position] == '}' {
			return fields, nil
		}
		keyStart := position
		keyEnd, err := scanJSONStringEnd(ctx, source, keyStart)
		if err != nil {
			return nil, err
		}
		var key string
		if err := json.Unmarshal(source[keyStart:keyEnd], &key); err != nil {
			return nil, err
		}
		position = skipJSONWhitespace(source, keyEnd)
		if position >= len(source) || source[position] != ':' {
			return nil, errors.New("JSON 필드에 콜론이 없습니다.")
		}
		valueStart := skipJSONWhitespace(source, position+1)
		valueEnd, err := scanJSONValueEnd(ctx, source, valueStart)
		if err != nil {
			return nil, err
		}
		value := source[valueStart:valueEnd]
		fields[key] = value
		if visit != nil {
			visit(key, value)
		}
		position = skipJSONWhitespace(source, valueEnd)
		if position >= len(source) {
			return nil, errors.New("JSON 객체가 닫히지 않았습니다.")
		}
		if source[position] == '}' {
			return fields, nil
		}
		if source[position] != ',' {
			return nil, errors.New("JSON 필드 구분자가 올바르지 않습니다.")
		}
		position++
	}
}

func skipJSONWhitespace(source []byte, position int) int {
	for position < len(source) {
		switch source[position] {
		case ' ', '\t', '\r', '\n':
			position++
		default:
			return position
		}
	}
	return position
}

func scanJSONStringEnd(ctx context.Context, source []byte, start int) (int, error) {
	if start >= len(source) || source[start] != '"' {
		return 0, errors.New("JSON 필드 이름이 문자열이 아닙니다.")
	}
	for position := start + 1; position < len(source); position++ {
		if position%htmlExportWriteChunkBytes == 0 {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
		}
		switch source[position] {
		case '\\':
			position++
		case '"':
			return position + 1, nil
		}
	}
	return 0, errors.New("JSON 문자열이 닫히지 않았습니다.")
}

func scanJSONValueEnd(ctx context.Context, source []byte, start int) (int, error) {
	if start >= len(source) {
		return 0, errors.New("JSON 값이 비어 있습니다.")
	}
	switch source[start] {
	case '"':
		return scanJSONStringEnd(ctx, source, start)
	case '{', '[':
		stack := []byte{source[start]}
		for position := start + 1; position < len(source); position++ {
			if position%htmlExportWriteChunkBytes == 0 {
				if err := ctx.Err(); err != nil {
					return 0, err
				}
			}
			switch source[position] {
			case '"':
				end, err := scanJSONStringEnd(ctx, source, position)
				if err != nil {
					return 0, err
				}
				position = end - 1
			case '{', '[':
				stack = append(stack, source[position])
			case '}', ']':
				if len(stack) == 0 || (source[position] == '}' && stack[len(stack)-1] != '{') || (source[position] == ']' && stack[len(stack)-1] != '[') {
					return 0, errors.New("JSON 중첩 값이 닫히지 않았습니다.")
				}
				stack = stack[:len(stack)-1]
				if len(stack) == 0 {
					return position + 1, nil
				}
			}
		}
		return 0, errors.New("JSON 중첩 값이 닫히지 않았습니다.")
	default:
		position := start
		for position < len(source) {
			if position%htmlExportWriteChunkBytes == 0 {
				if err := ctx.Err(); err != nil {
					return 0, err
				}
			}
			switch source[position] {
			case ',', '}', ']', ' ', '\t', '\r', '\n':
				if position == start {
					return 0, errors.New("JSON 값이 올바르지 않습니다.")
				}
				return position, nil
			default:
				position++
			}
		}
		return position, nil
	}
}

func htmlJSONLiteralWriter(literal string) htmlJSONFieldWriter {
	return func(ctx context.Context, dst io.Writer) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		writer := htmlExportContextWriter{ctx: ctx, dst: dst}
		_, err := writer.WriteString(literal)
		return err
	}
}

func htmlJSONValueWriter(value *any) htmlJSONFieldWriter {
	return func(ctx context.Context, dst io.Writer) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		var source any
		if value != nil {
			source, *value = *value, nil
		}
		encoded, err := json.Marshal(source)
		source = nil
		if err != nil {
			return err
		}
		defer func() { encoded = nil }()
		if err := ctx.Err(); err != nil {
			return err
		}
		writer := htmlExportContextWriter{ctx: ctx, dst: dst}
		_, err = writer.Write(encoded)
		return err
	}
}

func htmlJSONRuntimeLevelsWriter(levels *map[string]htmlRuntimeLevel) htmlJSONFieldWriter {
	return func(ctx context.Context, dst io.Writer) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		var source map[string]htmlRuntimeLevel
		if levels != nil {
			source, *levels = *levels, nil
		}
		keys := make([]string, 0, len(source))
		for key := range source {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		writer := htmlExportContextWriter{ctx: ctx, dst: dst}
		if _, err := writer.WriteString("{"); err != nil {
			return err
		}
		for index, key := range keys {
			if err := ctx.Err(); err != nil {
				return err
			}
			if index > 0 {
				if _, err := writer.WriteString(","); err != nil {
					return err
				}
			}
			encodedKey, err := json.Marshal(key)
			if err != nil {
				return err
			}
			if _, err := writer.Write(encodedKey); err != nil {
				return err
			}
			if _, err := writer.WriteString(":"); err != nil {
				return err
			}
			encoded, err := json.Marshal(source[key])
			if err != nil {
				return err
			}
			if _, err := writer.Write(encoded); err != nil {
				return err
			}
			encoded = nil
		}
		if _, err := writer.WriteString("}"); err != nil {
			return err
		}
		source = nil
		return ctx.Err()
	}
}
