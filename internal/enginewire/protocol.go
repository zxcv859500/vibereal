// Package enginewire defines the bounded, private host/engine pipe protocol.
// The optional diagnostic HTTP API uses a separate, legacy version-1 adapter.
package enginewire

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	Version                  = 3
	ProjectVersion           = 11
	MeshVersion              = 2
	MaxSceneBytes            = 3 << 20
	MaxProjectFunctionsBytes = 512 << 10
	MaxStartBytes            = 4 << 20
	MaxInputBytes            = 2 << 10
	MaxFrameBytes            = 512 << 10
	MaxJobRequestBytes       = 14 << 20
	MaxJobResponseBytes      = 32 << 20
	MaxMessageBytes          = 4096
	MaxSequence              = 1<<53 - 2 // reserve one safe integer for the terminal diagnostic
)

type Limits struct {
	Scene       int `json:"scene"`
	Start       int `json:"start"`
	Input       int `json:"input"`
	Frame       int `json:"frame"`
	JobRequest  int `json:"jobRequest"`
	JobResponse int `json:"jobResponse"`
}

var ContractLimits = Limits{MaxSceneBytes, MaxStartBytes, MaxInputBytes, MaxFrameBytes, MaxJobRequestBytes, MaxJobResponseBytes}

type Ready struct {
	Version        int    `json:"version"`
	Type           string `json:"type"`
	ProjectVersion int    `json:"projectVersion"`
	MeshVersion    int    `json:"meshVersion"`
	Limits         Limits `json:"limits"`
}

func ReadyMessage() Ready {
	return Ready{Version, "ready", ProjectVersion, MeshVersion, ContractLimits}
}

type Collider struct {
	ID     string    `json:"id"`
	Half   []float64 `json:"half"`
	Offset []float64 `json:"offset"`
}
type Start struct {
	Version          int             `json:"version"`
	Type             string          `json:"type"`
	Scene            json.RawMessage `json:"scene"`
	Colliders        []Collider      `json:"colliders"`
	ProjectFunctions json.RawMessage `json:"projectFunctions,omitempty"`
}
type InputState struct {
	Seq      int64    `json:"seq"`
	Keys     []string `json:"keys"`
	Jump     int64    `json:"jump"`
	Interact int64    `json:"interact"`
	Paused   bool     `json:"paused"`
}
type Input struct {
	Version int    `json:"version"`
	Type    string `json:"type"`
	InputState
}
type Packet struct {
	Version int             `json:"version"`
	Type    string          `json:"type"`
	Seq     int64           `json:"seq"`
	Frame   json.RawMessage `json:"frame,omitempty"`
	Message string          `json:"message,omitempty"`
}
type JobRequest struct {
	Version int             `json:"version"`
	Type    string          `json:"type"`
	ID      string          `json:"id"`
	Request json.RawMessage `json:"request"`
}
type JobResult struct {
	Version int             `json:"version"`
	Type    string          `json:"type"`
	ID      string          `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   string          `json:"error,omitempty"`
}

var idPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func ValidID(s string) bool { return idPattern.MatchString(s) }

// Object rejects duplicate keys at every depth, trailing documents, unknown or
// incorrectly cased envelope keys, and missing/null required values.
func Object(data []byte, allowed, required string) (map[string]json.RawMessage, error) {
	if !utf8.Valid(data) {
		return nil, errors.New("통신 메시지의 UTF-8 인코딩을 확인하세요.")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := consume(d, 0); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("통신 메시지는 JSON 문서 하나여야 합니다.")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil || fields == nil {
		return nil, errors.New("통신 메시지는 JSON 객체여야 합니다.")
	}
	for key := range fields {
		if allowed != "" && !slices.Contains(strings.Fields(allowed), key) {
			return nil, fmt.Errorf("알 수 없는 통신 필드: %s", key)
		}
	}
	for _, key := range strings.Fields(required) {
		value, ok := fields[key]
		if !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return nil, fmt.Errorf("통신 필드가 필요합니다: %s", key)
		}
	}
	return fields, nil
}
func consume(d *json.Decoder, depth int) error {
	if depth > 128 {
		return errors.New("통신 데이터의 중첩 한도를 초과했습니다.")
	}
	t, err := d.Token()
	if err != nil {
		return err
	}
	if delimiter, ok := t.(json.Delim); ok {
		switch delimiter {
		case '{':
			seen := make(map[string]bool)
			for d.More() {
				key, err := d.Token()
				if err != nil {
					return err
				}
				name, ok := key.(string)
				if !ok || seen[name] {
					return errors.New("통신 데이터에 중복된 키가 있습니다.")
				}
				seen[name] = true
				if err := consume(d, depth+1); err != nil {
					return err
				}
			}
		case '[':
			for d.More() {
				if err := consume(d, depth+1); err != nil {
					return err
				}
			}
		default:
			return errors.New("잘못된 JSON 구분자입니다.")
		}
		_, err = d.Token()
	}
	return err
}
func Decode(data []byte, dst any, allowed, required string) error {
	if _, err := Object(data, allowed, required); err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}
func ReadDocument(in io.Reader, limit int) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(in, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, errors.New("엔진 메시지 크기 한도를 초과했습니다.")
	}
	return data, nil
}
func Marshal(value any, limit int) ([]byte, error) {
	data, err := json.Marshal(value)
	switch value.(type) {
	case Start, JobRequest:
		data, err = PayloadJSON(value)
	}
	if err == nil && len(data) > limit {
		err = errors.New("엔진 메시지 크기 한도를 초과했습니다.")
	}
	return data, err
}
func Write(out io.Writer, value any, limit int) error {
	data, err := Marshal(value, limit-1)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	n, err := out.Write(data)
	if err == nil && n != len(data) {
		return io.ErrShortWrite
	}
	return err
}

// ReadLine applies the limit while reading, including the terminating LF.
func ReadLine(in *bufio.Reader, limit int) ([]byte, error) {
	var data []byte
	for {
		part, err := in.ReadSlice('\n')
		if len(part) > limit-len(data) {
			return nil, errors.New("엔진 메시지 크기 한도를 초과했습니다.")
		}
		data = append(data, part...)
		if err == nil {
			return data[:len(data)-1], nil
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if err == io.EOF && len(data) > 0 {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, err
	}
}
func Message(err error) string {
	s := err.Error()
	if len(s) > MaxMessageBytes {
		s = strings.ToValidUTF8(s[:MaxMessageBytes-3], "") + "…"
	}
	return s
}

// Buffer stops retaining bytes at its limit; overflow cancels the producer so
// a process blocked on a full pipe can still be reaped by exec.Cmd.Wait.
type Buffer struct {
	data     bytes.Buffer
	Limit    int
	Cancel   func()
	Overflow bool
}

func (b *Buffer) Len() int      { return b.data.Len() }
func (b *Buffer) Bytes() []byte { return b.data.Bytes() }

func (b *Buffer) Write(p []byte) (int, error) {
	if len(p) > b.Limit-b.Len() {
		b.Overflow = true
		if b.Cancel != nil {
			b.Cancel()
		}
		return 0, errors.New("엔진 작업 응답 크기 한도를 초과했습니다.")
	}
	return b.data.Write(p)
}
