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
	Version        = 14 // Animation frames can now carry an independent locomotion state during attacks.
	ProjectVersion = 13
	// Keep this aligned with internal/studio's current game project format.
	MaxAuthoringProjectVersion = 32
	SceneVersion               = 13
	RuntimeUIVersion           = 1
	MeshVersion                = 3
	MaxSceneBytes              = 3 << 20
	MaxProjectFunctionsBytes   = 512 << 10
	MaxWorldStartBytes         = 8 << 20
	MaxUIStartBytes            = 8 << 20
	MaxStartBytes              = 16 << 20
	MaxInputBytes              = 8 << 10
	MaxFrameBytes              = 512 << 10
	MaxUIFrameBytes            = 512 << 10
	MaxPacketBytes             = (1 << 20) + 4096
	MaxUIAckBytes              = 8 << 10
	MaxJobRequestBytes         = 14 << 20
	MaxJobResponseBytes        = 32 << 20
	MaxJobProgressBytes        = 1024
	MaxJobProgressEvents       = 10000
	MaxMessageBytes            = 4096
	MaxSequence                = 1<<53 - 2 // reserve one safe integer for the terminal diagnostic
)

type Limits struct {
	Scene            int `json:"scene"`
	Start            int `json:"start"`
	Input            int `json:"input"`
	Frame            int `json:"frame"`
	UIFrame          int `json:"uiFrame"`
	Packet           int `json:"packet"`
	UIAck            int `json:"uiAck"`
	WorldStart       int `json:"worldStart"`
	UIStart          int `json:"uiStart"`
	JobRequest       int `json:"jobRequest"`
	JobResponse      int `json:"jobResponse"`
	CaptureHistory   int `json:"captureHistory"`
	CapturePacket    int `json:"capturePacket"`
	CaptureInput     int `json:"captureInput"`
	WorldCheckpoint  int `json:"worldCheckpoint"`
	WorldPacket      int `json:"worldPacket"`
	StartWithHistory int `json:"startWithHistory"`
	RestoreCandidate int `json:"restoreCandidate"`
	StartWithRestore int `json:"startWithRestore"`
}

var ContractLimits = Limits{Scene: MaxSceneBytes, Start: MaxStartBytes, Input: MaxInputBytes, Frame: MaxFrameBytes, UIFrame: MaxUIFrameBytes, Packet: MaxPacketBytes, UIAck: MaxUIAckBytes, WorldStart: MaxWorldStartBytes, UIStart: MaxUIStartBytes, JobRequest: MaxJobRequestBytes, JobResponse: MaxJobResponseBytes, CaptureHistory: MaxGenerationHistoryBytes, CapturePacket: MaxCapturePacketBytes, CaptureInput: MaxCaptureInputBytes, WorldCheckpoint: MaxWorldCheckpointBytes, WorldPacket: MaxWorldCheckpointPacketBytes, StartWithHistory: MaxStartWithHistoryBytes, RestoreCandidate: MaxRestoreCandidateBytes, StartWithRestore: MaxStartWithRestoreBytes}

type Ready struct {
	Version          int    `json:"version"`
	Type             string `json:"type"`
	ProjectVersion   int    `json:"projectVersion"`
	MeshVersion      int    `json:"meshVersion"`
	SceneVersion     int    `json:"sceneVersion"`
	RuntimeUIVersion int    `json:"runtimeUIVersion"`
	CaptureVersion   int    `json:"captureVersion"`
	CapturePurpose   string `json:"capturePurpose"`
	WorldPurpose     string `json:"worldPurpose"`
	Limits           Limits `json:"limits"`
}

func ReadyMessage() Ready {
	return Ready{Version: Version, Type: "ready", ProjectVersion: ProjectVersion, MeshVersion: MeshVersion, SceneVersion: SceneVersion, RuntimeUIVersion: RuntimeUIVersion, CaptureVersion: CaptureVersion, CapturePurpose: CapturePurpose, WorldPurpose: WorldCheckpointPurpose, Limits: ContractLimits}
}

type Collider struct {
	ID     string    `json:"id"`
	Half   []float64 `json:"half"`
	Offset []float64 `json:"offset"`
}
type Start struct {
	Version                 int               `json:"version"`
	Type                    string            `json:"type"`
	AuthoringProjectVersion int               `json:"authoringProjectVersion,omitempty"`
	Scene                   json.RawMessage   `json:"scene"`
	Colliders               []Collider        `json:"colliders"`
	ProjectFunctions        json.RawMessage   `json:"projectFunctions,omitempty"`
	Lifecycle               json.RawMessage   `json:"lifecycle,omitempty"`
	VisitEpoch              string            `json:"visitEpoch,omitempty"`
	ResourceRevision        uint64            `json:"resourceRevision,omitempty"`
	UI                      *GameUIStart      `json:"ui,omitempty"`
	CheckpointBasis         *CheckpointBasis  `json:"checkpointBasis,omitempty"`
	RestoreCandidate        *RestoreCandidate `json:"restoreCandidate,omitempty"`
	Debugger                *DebuggerStart    `json:"debugger,omitempty"`
}

// DebuggerStart is a transient editor-only configuration. It is not part of
// the authored scene, visit, or checkpoint state.
type DebuggerStart struct {
	Paused      bool     `json:"paused"`
	Breakpoints []string `json:"breakpoints"`
}

// RestoreCandidate is a bounded host-derived input to prepare a fresh private
// checkpoint world inside the child. It does not commit a slot or swap a live
// renderer/runtime.
type RestoreCandidate struct {
	Version         int             `json:"version"`
	Checkpoint      string          `json:"checkpoint"`
	Basis           json.RawMessage `json:"basis"`
	PortalCatalog   json.RawMessage `json:"portalCatalog"`
	TargetSession   string          `json:"targetSession"`
	MigrationPlan   json.RawMessage `json:"migrationPlan,omitempty"`
	FromDataVersion uint32          `json:"fromDataVersion,omitempty"`
	ToDataVersion   uint32          `json:"toDataVersion,omitempty"`
}

// CheckpointBasis is host-derived source metadata for private active-world
// capture. It is not a durable save format or authority to restore a world.
type CheckpointBasis struct {
	Version     int    `json:"version"`
	ContentHash string `json:"contentHash"`
	CatalogHash string `json:"catalogHash"`
}
type InputState struct {
	Seq      int64            `json:"seq"`
	Keys     []string         `json:"keys"`
	Jump     int64            `json:"jump"`
	Interact int64            `json:"interact"`
	Paused   bool             `json:"paused"`
	Debugger *DebuggerCommand `json:"debugger,omitempty"`
}

// DebuggerCommand is sequence-numbered independently of held-key updates so
// pause, resume, step, and breakpoint changes survive input coalescing.
type DebuggerCommand struct {
	Sequence    int64    `json:"sequence"`
	Command     string   `json:"command"`
	Breakpoints []string `json:"breakpoints"`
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
	Ack     json.RawMessage `json:"ack,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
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
type JobProgress struct {
	Version   int    `json:"version"`
	Type      string `json:"type"`
	ID        string `json:"id"`
	Stage     string `json:"stage"`
	Completed int    `json:"completed"`
	Total     int    `json:"total"`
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
	switch packet := value.(type) {
	case Start, JobRequest:
		data, err = PayloadJSON(value)
	case Packet:
		if isUIFramePacket(packet) {
			data, err = PayloadJSON(value)
		}
	case *Packet:
		if packet != nil && isUIFramePacket(*packet) {
			data, err = PayloadJSON(value)
		}
	}
	if err == nil && len(data) > limit {
		err = errors.New("엔진 메시지 크기 한도를 초과했습니다.")
	}
	return data, err
}

// The JS runtime budgets complete UI frames as compact UTF-8 JSON. Encoding
// their raw strings again with HTML/script escapes can exceed that budget on
// the pipe. Keep the legacy packet encoding for every other output shape.
func isUIFramePacket(packet Packet) bool {
	if packet.Version != Version || packet.Type != "frame" {
		return false
	}
	var frame map[string]json.RawMessage
	if json.Unmarshal(packet.Frame, &frame) != nil {
		return false
	}
	_, present := frame["ui"]
	return present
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
