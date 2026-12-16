package enginewire

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

func ValidateReady(data []byte) error {
	var ready Ready
	fields, err := Object(data, "version type projectVersion sceneVersion runtimeUIVersion meshVersion captureVersion capturePurpose worldPurpose limits", "version type projectVersion sceneVersion runtimeUIVersion meshVersion captureVersion capturePurpose worldPurpose limits")
	if err != nil {
		return err
	}
	if _, err = Object(fields["limits"], "scene start input frame uiFrame packet uiAck worldStart uiStart jobRequest jobResponse captureHistory capturePacket captureInput worldCheckpoint worldPacket startWithHistory restoreCandidate startWithRestore", "scene start input frame uiFrame packet uiAck worldStart uiStart jobRequest jobResponse captureHistory capturePacket captureInput worldCheckpoint worldPacket startWithHistory restoreCandidate startWithRestore"); err != nil {
		return err
	}
	if json.Unmarshal(data, &ready) != nil || ready != ReadyMessage() {
		return errors.New("엔진 기능·형식·메시지 한도가 호스트와 다릅니다.")
	}
	return nil
}

func SceneIDs(scene json.RawMessage) (map[string]bool, error) {
	return sceneIDs(scene, false)
}

func sceneIDs(scene json.RawMessage, empty bool) (map[string]bool, error) {
	var value struct {
		Objects []struct {
			ID string `json:"id"`
		} `json:"objects"`
	}
	if len(scene) > MaxSceneBytes || json.Unmarshal(scene, &value) != nil || value.Objects == nil || (!empty && len(value.Objects) < 1) || len(value.Objects) > 256 {
		return nil, errors.New("플레이 장면의 크기와 액터 수를 확인하세요.")
	}
	ids := make(map[string]bool)
	for _, object := range value.Objects {
		if !ValidID(object.ID) || ids[object.ID] {
			return nil, errors.New("플레이 액터 ID를 확인하세요.")
		}
		ids[object.ID] = true
	}
	return ids, nil
}

func parseCheckpointBasis(raw json.RawMessage) (*CheckpointBasis, error) {
	f, err := Object(raw, "version contentHash catalogHash", "version contentHash catalogHash")
	if err != nil {
		return nil, err
	}
	var value CheckpointBasis
	if json.Unmarshal(raw, &value) != nil || value.Version != 1 {
		return nil, errors.New("활성 세계 캡처 기준 자료의 버전을 확인하세요.")
	}
	for _, key := range []string{"contentHash", "catalogHash"} {
		var hash string
		if json.Unmarshal(f[key], &hash) != nil || len(hash) != 64 {
			return nil, errors.New("활성 세계 캡처 지문을 확인하세요.")
		}
		decoded, err := hex.DecodeString(hash)
		if err != nil || hex.EncodeToString(decoded) != hash {
			return nil, errors.New("활성 세계 캡처 지문은 소문자 SHA-256이어야 합니다.")
		}
	}
	return &value, nil
}

func ValidateStart(data []byte) (Start, error) {
	var start Start
	if len(data) > MaxStartWithRestoreBytes {
		return start, errors.New("엔진 시작 메시지 크기 한도를 초과했습니다.")
	}
	fields, err := Object(data, "version type authoringProjectVersion scene colliders projectFunctions lifecycle visitEpoch resourceRevision ui checkpointBasis restoreCandidate debugger", "version type scene colliders")
	if err != nil {
		return start, err
	}
	if _, hasRestore := fields["restoreCandidate"]; !hasRestore && len(data) > MaxStartWithHistoryBytes {
		return start, errors.New("엔진 시작 메시지 크기 한도를 초과했습니다.")
	}
	if err := json.Unmarshal(data, &start); err != nil {
		return start, err
	}
	if start.Version != Version || start.Type != "start" {
		return start, errors.New("엔진 시작 메시지의 버전이나 형식이 잘못되었습니다.")
	}
	if raw, present := fields["authoringProjectVersion"]; present {
		version, err := registryInteger(raw, 1, MaxAuthoringProjectVersion)
		if err != nil {
			return start, errors.New("제작 프로젝트 버전을 확인하세요.")
		}
		start.AuthoringProjectVersion = int(version)
	}
	if start.Debugger != nil {
		if err := ValidateDebuggerStart(*start.Debugger); err != nil {
			return start, err
		}
	}
	baseData, baseFields, err := startBudgetBase(data, fields)
	if err != nil {
		return start, err
	}
	if len(baseData) > MaxStartBytes {
		return start, errors.New("엔진 시작 메시지 크기 한도를 초과했습니다.")
	}
	if rawUI, exists := baseFields["ui"]; exists {
		if len(fields["ui"]) > MaxUIStartBytes || len(rawUI) > MaxUIStartBytes || len(baseData)-len(rawUI) > MaxWorldStartBytes+6 {
			return start, uiRuntimeError()
		}
		if _, err := PayloadJSON(baseData); err != nil {
			return start, err
		}
		world := make(map[string]json.RawMessage, len(baseFields)-1)
		for key, raw := range baseFields {
			if key != "ui" {
				world[key] = raw
			}
		}
		worldBytes, err := json.Marshal(world)
		if err != nil || len(worldBytes) > MaxWorldStartBytes {
			return start, uiRuntimeError()
		}
	} else if len(baseData) > MaxWorldStartBytes {
		return start, errors.New("기존 세계 시작 자료는 8 MiB까지입니다.")
	}
	if _, err := sceneIDs(start.Scene, len(start.Lifecycle) > 0); err != nil {
		return start, err
	}
	if err := ValidateSceneContext(start.Scene, start.ProjectFunctions); err != nil {
		return start, err
	}
	if len(start.Lifecycle) == 0 {
		if err := ValidateColliders(start.Scene, start.Colliders); err != nil {
			return start, err
		}
	}
	var colliderFields struct {
		Colliders []json.RawMessage `json:"colliders"`
	}
	_ = json.Unmarshal(data, &colliderFields)
	for _, raw := range colliderFields.Colliders {
		c, err := Object(raw, "id half offset", "id half offset")
		if err != nil {
			return start, err
		}
		if !vector(c["half"], 3, 256) || !vector(c["offset"], 3, 256) {
			return start, errors.New("충돌 영역 벡터를 확인하세요.")
		}
	}
	lifecycle, err := validateLifecycleStart(start, fields)
	if err != nil {
		return start, err
	}
	if rawBasis, exists := fields["checkpointBasis"]; exists {
		basis, err := parseCheckpointBasis(rawBasis)
		if err != nil || lifecycle == nil || lifecycle.programs == nil {
			return start, errors.New("활성 세계 캡처에는 검증된 프로그램 실행 기준이 필요합니다.")
		}
		start.CheckpointBasis = basis
	}
	if rawCandidate, exists := fields["restoreCandidate"]; exists {
		candidate, err := validateRestoreCandidate(rawCandidate, start)
		if err != nil {
			return start, err
		}
		if lifecycle == nil || lifecycle.programs == nil || start.CheckpointBasis == nil {
			return start, errors.New("전체 복원 후보에는 검증된 프로그램·캡처 기준이 필요합니다.")
		}
		start.RestoreCandidate = candidate
	}
	if _, err := parseGameUIStart(fields["ui"], start, lifecycle); err != nil {
		return start, err
	}
	return start, nil
}

// The library is separate from the authored scene but shares its packet budget.
// Semantic checks happen in the authoring validator and isolated runtime.
func ValidateSceneContext(scene, library json.RawMessage) error {
	if len(scene)+len(library) > MaxJobRequestBytes {
		return errors.New("장면과 공용 함수의 입력 크기 한도를 초과했습니다.")
	}
	var err error
	if scene != nil {
		scene, err = PayloadJSON(scene)
		if err != nil {
			return err
		}
	}
	if library != nil {
		library, err = PayloadJSON(library)
		if err != nil {
			return err
		}
	}
	if len(scene)+len(library) > MaxSceneBytes {
		return errors.New("장면과 공용 함수의 합계는 3 MiB까지입니다.")
	}
	if library == nil {
		return nil
	}
	if len(library) > MaxProjectFunctionsBytes {
		return errors.New("프로젝트 공용 함수는 512 KiB까지입니다.")
	}
	var functions []json.RawMessage
	if json.Unmarshal(library, &functions) != nil || functions == nil || len(functions) > 32 {
		return errors.New("공용 함수에는 32개 이하의 배열이 필요합니다.")
	}
	for _, f := range functions {
		if _, err := Object(f, "id name parameters locals returnType actions", "id name parameters locals returnType actions"); err != nil {
			return err
		}
	}
	return nil
}

func ValidateColliders(scene json.RawMessage, colliders []Collider) error {
	return validateColliders(scene, colliders, false)
}

func validateColliders(scene json.RawMessage, colliders []Collider, empty bool) error {
	var projection struct {
		Objects []struct {
			ID   string          `json:"id"`
			Body json.RawMessage `json:"body"`
		} `json:"objects"`
	}
	if _, err := sceneIDs(scene, empty); err != nil {
		return err
	}
	_ = json.Unmarshal(scene, &projection)
	required := make(map[string]bool)
	for _, o := range projection.Objects {
		if len(o.Body) > 0 && string(o.Body) != "null" {
			required[o.ID] = true
		}
	}
	if len(colliders) != len(required) {
		return errors.New("장면의 강체와 충돌 영역 수가 일치하지 않습니다.")
	}
	for _, c := range colliders {
		if !required[c.ID] || len(c.Half) != 3 || len(c.Offset) != 3 {
			return errors.New("충돌 영역의 액터와 좌표를 확인하세요.")
		}
		for i, h := range c.Half {
			if !finite(h, 256) || h < 0 || !finite(c.Offset[i], 256) {
				return errors.New("충돌 영역의 범위를 확인하세요.")
			}
		}
		delete(required, c.ID)
	}
	return nil
}

func ValidateInput(in InputState, previous InputState) error {
	if in.Seq <= 0 || in.Seq > MaxSequence || in.Jump < 0 || in.Jump > MaxSequence || in.Interact < 0 || in.Interact > MaxSequence || len(in.Keys) > 11 {
		return errors.New("입력 순서와 누계·키 목록을 확인하세요.")
	}
	seen := make(map[string]bool)
	for _, key := range in.Keys {
		if seen[key] || !slices.Contains([]string{"KeyW", "KeyA", "KeyS", "KeyD", "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight", "Space", "KeyR", "KeyE"}, key) {
			return errors.New("입력 키를 확인하세요.")
		}
		seen[key] = true
	}
	if in.Seq > previous.Seq && (in.Jump < previous.Jump || in.Interact < previous.Interact) {
		return errors.New("점프·상호작용 입력 누계가 역행했습니다.")
	}
	if in.Debugger != nil {
		if err := ValidateDebuggerCommand(*in.Debugger); err != nil {
			return err
		}
		if previous.Debugger != nil {
			if in.Debugger.Sequence < previous.Debugger.Sequence ||
				in.Debugger.Sequence == previous.Debugger.Sequence && !sameDebuggerCommand(in.Debugger, previous.Debugger) {
				return errors.New("디버거 명령 순서가 역행하거나 같은 번호의 내용이 바뀌었습니다.")
			}
		}
	}
	return nil
}

var breakpointKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_:/#\.\[\]-]{1,256}$`)

func validateBreakpoints(values []string) error {
	if values == nil {
		return errors.New("디버거 중단점 목록은 배열이어야 합니다.")
	}
	if len(values) > 16 {
		return errors.New("디버거 중단점은 16개까지 설정할 수 있습니다.")
	}
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		if !breakpointKeyPattern.MatchString(value) || seen[value] {
			return errors.New("디버거 중단점 위치를 확인하세요.")
		}
		seen[value] = true
	}
	return nil
}

func ValidateDebuggerStart(value DebuggerStart) error {
	return validateBreakpoints(value.Breakpoints)
}

func ValidateDebuggerCommand(value DebuggerCommand) error {
	if value.Sequence <= 0 || value.Sequence > MaxSequence || !slices.Contains([]string{"pause", "resume", "step", "breakpoints"}, value.Command) {
		return errors.New("디버거 명령과 순서를 확인하세요.")
	}
	return validateBreakpoints(value.Breakpoints)
}

func sameDebuggerCommand(a, b *DebuggerCommand) bool {
	return a != nil && b != nil && a.Sequence == b.Sequence && a.Command == b.Command && slices.Equal(a.Breakpoints, b.Breakpoints)
}
func ParseInput(data []byte, previous InputState) (Input, error) {
	var in Input
	if len(data) > MaxInputBytes {
		return in, errors.New("엔진 입력 크기 한도를 초과했습니다.")
	}
	if err := Decode(data, &in, "version type seq keys jump interact paused debugger", "version type seq keys jump interact paused"); err != nil {
		return in, err
	}
	if in.Version != Version || in.Type != "input" {
		return in, errors.New("엔진 입력 버전·형식을 확인하세요.")
	}
	return in, ValidateInput(in.InputState, previous)
}

func ParsePacket(data []byte) (Packet, error) {
	var packet Packet
	if len(data) >= MaxRuntimePacketBytes {
		return packet, errors.New("엔진 프레임 크기 한도를 초과했습니다.")
	}
	fields, err := Object(data, "version type seq frame message ack result", "version type seq")
	if err != nil {
		return packet, err
	}
	if json.Unmarshal(data, &packet) != nil || packet.Version != Version || packet.Seq <= 0 || packet.Seq > MaxSequence+1 {
		return packet, errors.New("엔진 출력 버전·순서를 확인하세요.")
	}
	if packet.Type == "captureResult" {
		if len(fields) != 4 || packet.Seq > MaxSequence || fields["result"] == nil {
			return packet, captureError()
		}
		result, err := ParseCaptureResult(packet.Result)
		if err != nil {
			return packet, err
		}
		payloadBytes := 0
		if result.Payload != nil {
			payloadBytes = len(result.Payload.History)
			if result.Payload.Checkpoint != "" {
				encoded, _ := json.Marshal(result.Payload.Checkpoint)
				payloadBytes = len(encoded)
			}
		}
		if len(data)+1-payloadBytes > MaxCaptureEnvelopeBytes {
			return packet, captureError()
		}
	} else if len(data) > MaxPacketBytes {
		return packet, errors.New("엔진 프레임 크기 한도를 초과했습니다.")
	} else if packet.Type == "error" {
		if len(data) > MaxFrameBytes || len(fields) != 4 || packet.Message == "" || len(packet.Message) > MaxMessageBytes {
			return packet, errors.New("엔진 오류 패킷을 확인하세요.")
		}
	} else if packet.Type == "uiAck" {
		if len(data) > MaxUIAckBytes || packet.Seq > MaxSequence || len(fields) != 4 {
			return packet, uiRuntimeError()
		}
		if _, err := parseUIAck(packet.Ack); err != nil {
			return packet, err
		}
	} else if packet.Type != "frame" || len(fields) != 4 || packet.Seq > MaxSequence || len(packet.Frame) == 0 || packet.Frame[0] != '{' {
		return packet, errors.New("엔진 화면 패킷을 확인하세요.")
	} else {
		frame, err := Object(packet.Frame, "", "")
		if err != nil {
			return packet, err
		}
		if _, hasUI := frame["ui"]; !hasUI && len(data) > MaxFrameBytes {
			return packet, errors.New("기존 세계 패킷은 512 KiB까지입니다.")
		}
	}
	return packet, nil
}

func finite(n, bound float64) bool {
	return !math.IsNaN(n) && !math.IsInf(n, 0) && math.Abs(n) <= bound
}
func vector(raw json.RawMessage, n int, bound float64) bool {
	var values []*float64
	if json.Unmarshal(raw, &values) != nil || len(values) != n {
		return false
	}
	for _, v := range values {
		if v == nil || !finite(*v, bound) {
			return false
		}
	}
	return true
}
func idList(raw json.RawMessage, ids map[string]bool, max int) bool {
	var list []string
	if json.Unmarshal(raw, &list) != nil || list == nil || len(list) > max {
		return false
	}
	seen := make(map[string]bool)
	for _, id := range list {
		if !ValidID(id) || seen[id] || (ids != nil && !ids[id]) {
			return false
		}
		seen[id] = true
	}
	return true
}
func ValidateFrame(raw json.RawMessage, ids map[string]bool) error {
	f, err := Object(raw, "status poses hidden playTime logic portal visit audioEvents animations ruleTrace functionTrace componentTrace debuggerTrace", "status poses hidden playTime")
	if err != nil {
		return err
	}
	if err := validateFrameFields(f, ids, nil, nil, nil, "", false); err != nil {
		return err
	}
	_, err = validateAudioEvents(f["audioEvents"], nil, 0)
	return err
}

func validateAnimationStates(raw json.RawMessage, ids map[string]bool) error {
	bad := errors.New("엔진 프레임의 애니메이션 상태가 올바르지 않습니다.")
	var entries []json.RawMessage
	if json.Unmarshal(raw, &entries) != nil || entries == nil || len(entries) > 256 {
		return bad
	}
	seen := make(map[string]bool, len(entries))
	for _, encoded := range entries {
		entry, err := Object(encoded, "id state attackSequence locomotionState rootMotionTime", "id state attackSequence")
		if err != nil {
			return bad
		}
		var id, state string
		if json.Unmarshal(entry["id"], &id) != nil || !ValidID(id) || ids != nil && !ids[id] || seen[id] ||
			json.Unmarshal(entry["state"], &state) != nil || !slices.Contains([]string{"idle", "move", "attack"}, state) {
			return bad
		}
		if _, err := registryInteger(entry["attackSequence"], 0, MaxSequence); err != nil {
			return bad
		}
		if rawLocomotion, ok := entry["locomotionState"]; ok {
			var locomotion string
			if json.Unmarshal(rawLocomotion, &locomotion) != nil || !slices.Contains([]string{"idle", "move"}, locomotion) || state != "attack" && locomotion != state {
				return bad
			}
		}
		if rawTime, ok := entry["rootMotionTime"]; ok {
			var time float64
			if json.Unmarshal(rawTime, &time) != nil || !finite(time, 1e12) || time < 0 {
				return bad
			}
		}
		seen[id] = true
	}
	return nil
}

func validateFrameFields(f map[string]json.RawMessage, ids map[string]bool, registry *ActorRegistry, programs *runtimeProgramLibrary,
	componentCapabilities map[string]actorComponentCapabilities, currentControllerID string, currentControllerKnown bool) error {
	bad := errors.New("엔진 프레임의 상태·액터·좌표가 올바르지 않습니다.")
	var elapsed float64
	if json.Unmarshal(f["playTime"], &elapsed) != nil || !finite(elapsed, 1e12) || elapsed < 0 {
		return bad
	}
	s, err := Object(f["status"], "mode collected goal remaining message", "mode collected goal message")
	if err != nil {
		return err
	}
	var status struct {
		Mode            string
		Collected, Goal int
		Remaining       *float64
		Message         string
	}
	if json.Unmarshal(f["status"], &status) != nil || !slices.Contains([]string{"play", "won", "lost"}, status.Mode) || status.Collected < 0 || status.Collected > 256 || status.Goal < 0 || status.Goal > 256 || len(status.Message) > MaxMessageBytes || len(s["remaining"]) == 0 {
		return bad
	}
	if status.Remaining != nil && (!finite(*status.Remaining, 600) || *status.Remaining < 0) {
		return bad
	}
	var poses []json.RawMessage
	if json.Unmarshal(f["poses"], &poses) != nil || poses == nil || len(poses) != len(ids) {
		return bad
	}
	seen := make(map[string]bool)
	for _, rawPose := range poses {
		p, err := Object(rawPose, "id p q matrix", "id p q matrix")
		if err != nil {
			return err
		}
		var id string
		if json.Unmarshal(p["id"], &id) != nil || !ids[id] || seen[id] || !vector(p["p"], 3, 1e6) || !vector(p["q"], 4, 2) || !vector(p["matrix"], 16, 1e6) {
			return bad
		}
		seen[id] = true
	}
	if animations, ok := f["animations"]; ok {
		if err := validateAnimationStates(animations, ids); err != nil {
			return err
		}
	}
	if !idList(f["hidden"], ids, 256) {
		return bad
	}
	var hidden []string
	_ = json.Unmarshal(f["hidden"], &hidden)
	hiddenSet := make(map[string]bool, len(hidden))
	for _, id := range hidden {
		hiddenSet[id] = true
	}
	logicVisible := make(map[string]bool)
	if logic, ok := f["logic"]; ok {
		if err := validateRuntimeState(logic, ids, registry, programs); err != nil {
			return err
		}
		logicFields, _ := Object(logic, "variables once visible collision transforms instances", "variables once visible collision transforms")
		visibleFields, _ := Object(logicFields["visible"], "", "")
		for id, rawVisible := range visibleFields {
			var visible bool
			_ = json.Unmarshal(rawVisible, &visible)
			logicVisible[id] = visible
		}
	}
	if trace, ok := f["ruleTrace"]; ok {
		if err := validateRuleTrace(trace); err != nil {
			return err
		}
	}
	if trace, ok := f["functionTrace"]; ok {
		if err := validateFunctionTrace(trace); err != nil {
			return err
		}
	}
	for id, visible := range logicVisible {
		if !visible && !hiddenSet[id] {
			return bad
		}
	}
	if trace, ok := f["componentTrace"]; ok {
		if err := validateComponentTrace(trace, ids, hiddenSet, logicVisible, registry, componentCapabilities, currentControllerID, currentControllerKnown); err != nil {
			return err
		}
	}
	if trace, ok := f["debuggerTrace"]; ok {
		if err := validateDebuggerTrace(trace); err != nil {
			return err
		}
	}
	portal, hasPortal := f["portal"]
	visit, hasVisit := f["visit"]
	if hasPortal != hasVisit {
		return bad
	}
	if hasPortal {
		p, err := Object(portal, "levelId actorId", "levelId")
		if err != nil {
			return err
		}
		for _, key := range []string{"levelId", "actorId"} {
			if v, ok := p[key]; ok {
				var id string
				if json.Unmarshal(v, &id) != nil || !ValidID(id) {
					return bad
				}
			}
		}
		allowed, required := "hidden remaining logic", "hidden"
		if registry != nil {
			allowed += " lifecycle"
			required += " lifecycle"
		}
		v, err := Object(visit, allowed, required)
		if err != nil {
			return err
		}
		if !idList(v["hidden"], ids, 256) || len(v["remaining"]) == 0 {
			return bad
		}
		var remaining *float64
		if json.Unmarshal(v["remaining"], &remaining) != nil || (remaining != nil && (!finite(*remaining, 600) || *remaining < 0)) {
			return bad
		}
		if logic, ok := v["logic"]; ok {
			if err := validateRuntimeState(logic, ids, registry, programs); err != nil {
				return err
			}
		}
	}
	return nil
}

// Rule traces are bounded, read-only frame diagnostics. They are intentionally
// separate from logic and visit state so checkpoints cannot persist them.
func validateRuleTrace(raw json.RawMessage) error {
	bad := errors.New("실행 규칙 진단을 확인하세요.")
	if len(raw) > 64*1024 {
		return bad
	}
	f, err := Object(raw, "version entries", "version entries")
	if err != nil {
		return bad
	}
	var version int
	if json.Unmarshal(f["version"], &version) != nil || (version != 1 && version != 2 && version != 3) {
		return bad
	}
	entries, err := lifecycleArray(f["entries"], 16)
	if err != nil {
		return bad
	}
	allowedEvents := []string{"start", "update", "timer", "enter", "exit", "interact", "contactBegin", "contactEnd", "change", "signal"}
	for _, rawEntry := range entries {
		entry, err := Object(rawEntry, "ruleId name owner event result conditions truncated shortCircuited mismatch", "ruleId event result conditions truncated shortCircuited")
		if err != nil {
			return bad
		}
		var ruleID, result string
		var truncated, shortCircuited *bool
		if json.Unmarshal(entry["ruleId"], &ruleID) != nil || !ValidID(ruleID) ||
			json.Unmarshal(entry["result"], &result) != nil || !slices.Contains([]string{"condition-pass", "condition-fail", "event-mismatch"}, result) ||
			json.Unmarshal(entry["truncated"], &truncated) != nil || truncated == nil ||
			json.Unmarshal(entry["shortCircuited"], &shortCircuited) != nil || shortCircuited == nil {
			return bad
		}
		if owner, ok := entry["owner"]; ok {
			var id string
			if json.Unmarshal(owner, &id) != nil || !ValidID(id) {
				return bad
			}
		}
		if name, ok := entry["name"]; version == 3 {
			if !ok || !validTraceRuleName(name) {
				return bad
			}
		} else if ok {
			return bad
		}
		event, err := Object(entry["event"], "type variable name", "type")
		if err != nil {
			return bad
		}
		var eventType string
		if json.Unmarshal(event["type"], &eventType) != nil || !slices.Contains(allowedEvents, eventType) {
			return bad
		}
		if value, ok := event["variable"]; ok && !validTraceText(value, maxTraceVariableBytes) {
			return bad
		}
		if value, ok := event["name"]; ok && !validTraceText(value, maxTraceSignalNameBytes) {
			return bad
		}
		conditions, err := lifecycleArray(entry["conditions"], 6)
		if err != nil {
			return bad
		}
		if result == "event-mismatch" {
			mismatch, err := Object(entry["mismatch"], "reason actual expected", "reason actual expected")
			if err != nil || version < 2 || len(conditions) != 0 || *truncated || *shortCircuited {
				return bad
			}
			var reason string
			if json.Unmarshal(mismatch["reason"], &reason) != nil || !slices.Contains([]string{"source", "variable", "name"}, reason) {
				return bad
			}
			limit := 128
			if reason == "variable" {
				limit = maxTraceAddressPreviewBytes
			} else if reason == "source" {
				limit = maxTraceSourcePreviewBytes
			} else if reason == "name" {
				limit = maxTraceSignalPreviewBytes
			}
			if !validTraceText(mismatch["actual"], limit) || !validTraceText(mismatch["expected"], limit) {
				return bad
			}
		} else if _, ok := entry["mismatch"]; ok {
			return bad
		}
		for _, rawCondition := range conditions {
			condition, err := Object(rawCondition, "variable op actual expected passed", "variable op actual expected passed")
			if err != nil || !validTraceText(condition["variable"], maxTraceVariableBytes) || !validTraceText(condition["actual"], 192) || !validTraceText(condition["expected"], 192) {
				return bad
			}
			var op string
			var passed *bool
			if json.Unmarshal(condition["op"], &op) != nil || !slices.Contains([]string{"eq", "ne", "lt", "lte", "gt", "gte"}, op) ||
				json.Unmarshal(condition["passed"], &passed) != nil || passed == nil {
				return bad
			}
		}
	}
	return nil
}

// entity:<64-byte actor ID>:<64-byte variable ID> is the longest valid address.
const maxTraceVariableBytes = len("entity:") + 64 + 1 + 64

// A lowered transition name joins two authored 80-code-point names and a separator.
const maxTraceRuleNameCodePoints = 163
const maxTraceRuleNameBytes = maxTraceRuleNameCodePoints * 4

// An instance-qualified preview can prefix its root actor to a full address.
const maxTraceAddressPreviewBytes = len("entity:") + 64 + 1 + maxTraceVariableBytes

// Signal names permit 80 Unicode code points, or at most 320 UTF-8 bytes.
const maxTraceSignalNameBytes = 80 * 4

// An instance-qualified signal preview can prefix its root actor to a name.
const maxTraceSignalPreviewBytes = len("entity:") + 64 + 1 + maxTraceSignalNameBytes

// Lifecycle actor values are rendered as "액터 <id>" and inspectionValue keeps 40 code points.
const maxTraceSourcePreviewBytes = len("액터 ") + 37

func validTraceText(raw json.RawMessage, maxBytes int) bool {
	var value *string
	if json.Unmarshal(raw, &value) != nil || value == nil || len(*value) > maxBytes || strings.ContainsAny(*value, "\x00\r\n") {
		return false
	}
	return true
}

func validTraceRuleName(raw json.RawMessage) bool {
	var value *string
	if json.Unmarshal(raw, &value) != nil || value == nil || len(*value) > maxTraceRuleNameBytes ||
		utf8.RuneCountInString(*value) > maxTraceRuleNameCodePoints || strings.ContainsAny(*value, "\x00\r\n") {
		return false
	}
	for _, character := range *value {
		if unicode.IsControl(character) || character == '\u2028' || character == '\u2029' {
			return false
		}
	}
	return true
}

// Function traces are short-lived frame diagnostics. Keep the child-process
// boundary as strict as the runtime serializer, and never mix them into logic
// or checkpoint state.
func validateFunctionTrace(raw json.RawMessage) error {
	bad := errors.New("함수 호출 진단을 확인하세요.")
	if len(raw) > 64*1024 {
		return bad
	}
	trace, err := Object(raw, "version entries truncated omitted", "version entries truncated omitted")
	if err != nil {
		return bad
	}
	var version int
	var truncated *bool
	var omitted uint64
	if json.Unmarshal(trace["version"], &version) != nil || version != 1 ||
		json.Unmarshal(trace["truncated"], &truncated) != nil || truncated == nil ||
		json.Unmarshal(trace["omitted"], &omitted) != nil || omitted > 1_000_000 || (*truncated != (omitted > 0)) {
		return bad
	}
	entries, err := lifecycleArray(trace["entries"], 16)
	if err != nil {
		return bad
	}
	var previous uint64
	for index, rawEntry := range entries {
		entry, err := Object(rawEntry, "sequence status suspended path origin parameters locals returnValue", "sequence status suspended path origin parameters locals")
		if err != nil {
			return bad
		}
		sequence, err := registryInteger(entry["sequence"], 1, MaxSequence)
		var status string
		var suspended *bool
		if err != nil || json.Unmarshal(entry["status"], &status) != nil || !slices.Contains([]string{"running", "returned"}, status) ||
			json.Unmarshal(entry["suspended"], &suspended) != nil || suspended == nil || status == "returned" && *suspended || (index > 0 && sequence >= previous) {
			return bad
		}
		previous = sequence
		if status == "running" {
			if _, exists := entry["returnValue"]; exists {
				return bad
			}
		} else if rawValue, exists := entry["returnValue"]; exists && !validFunctionTraceText(rawValue, 160, 40) {
			return bad
		}
		path, err := lifecycleArray(entry["path"], 8)
		if err != nil || len(path) == 0 {
			return bad
		}
		for _, rawFunction := range path {
			function, err := Object(rawFunction, "container containerId functionId name instanceOwner", "container functionId name")
			if err != nil {
				return bad
			}
			var container, functionID string
			if json.Unmarshal(function["container"], &container) != nil || !slices.Contains([]string{"world", "program", "project"}, container) ||
				json.Unmarshal(function["functionId"], &functionID) != nil || !ValidID(functionID) || !validFunctionTraceText(function["name"], 160, 40) {
				return bad
			}
			if rawContainerID, exists := function["containerId"]; exists {
				var containerID string
				if json.Unmarshal(rawContainerID, &containerID) != nil || !ValidID(containerID) || container != "program" {
					return bad
				}
			}
			if container == "program" {
				if _, exists := function["containerId"]; !exists {
					return bad
				}
			} else if _, exists := function["containerId"]; exists {
				return bad
			}
			if rawOwner, exists := function["instanceOwner"]; exists {
				var owner string
				if json.Unmarshal(rawOwner, &owner) != nil || !ValidID(owner) || !slices.Contains([]string{"program", "project"}, container) {
					return bad
				}
			}
		}
		origin, err := Object(entry["origin"], "kind root eventType owner taskName", "kind")
		if err != nil {
			return bad
		}
		var kind string
		if json.Unmarshal(origin["kind"], &kind) != nil || !slices.Contains([]string{"runtime", "rule", "ui", "task"}, kind) {
			return bad
		}
		if rawRoot, exists := origin["root"]; exists {
			root, err := Object(rawRoot, "container containerId kind id", "container kind id")
			if err != nil {
				return bad
			}
			var container, rootKind, id string
			if json.Unmarshal(root["container"], &container) != nil || !slices.Contains([]string{"world", "program", "ui"}, container) ||
				json.Unmarshal(root["kind"], &rootKind) != nil || !slices.Contains([]string{"rule", "uiAction"}, rootKind) ||
				json.Unmarshal(root["id"], &id) != nil || !ValidID(id) {
				return bad
			}
			if rawContainerID, exists := root["containerId"]; exists {
				var containerID string
				if json.Unmarshal(rawContainerID, &containerID) != nil || !ValidID(containerID) || (container != "program" && container != "ui") {
					return bad
				}
			}
			if (container == "program" || container == "ui") != hasFunctionTraceContainerID(root) ||
				(rootKind == "uiAction") != (container == "ui") ||
				(kind == "ui" && container != "ui") || (kind == "rule" && rootKind != "rule") {
				return bad
			}
		} else if kind == "ui" || kind == "rule" {
			return bad
		}
		if kind == "task" {
			var owner, name string
			if json.Unmarshal(origin["owner"], &owner) != nil || !ValidID(owner) || !validFunctionTraceText(origin["taskName"], 320, 80) ||
				json.Unmarshal(origin["taskName"], &name) != nil || name == "" {
				return bad
			}
		} else if _, owner := origin["owner"]; owner {
			return bad
		} else if _, name := origin["taskName"]; name {
			return bad
		}
		if rawEvent, exists := origin["eventType"]; exists {
			var event string
			if json.Unmarshal(rawEvent, &event) != nil || !slices.Contains([]string{"start", "update", "timer", "enter", "exit", "interact", "contactBegin", "contactEnd", "change", "signal"}, event) {
				return bad
			}
		}
		for _, key := range []string{"parameters", "locals"} {
			values, err := lifecycleArray(entry[key], 8)
			if err != nil {
				return bad
			}
			seen := make(map[string]bool)
			for _, rawValue := range values {
				value, err := Object(rawValue, "id name value", "id name value")
				var id string
				if err != nil || json.Unmarshal(value["id"], &id) != nil || !ValidID(id) || seen[id] ||
					!validFunctionTraceText(value["name"], 160, 40) || !validFunctionTraceText(value["value"], 160, 40) {
					return bad
				}
				seen[id] = true
			}
		}
	}
	return nil
}

func hasFunctionTraceContainerID(fields map[string]json.RawMessage) bool {
	_, exists := fields["containerId"]
	return exists
}

func validFunctionTraceText(raw json.RawMessage, maxBytes, maxRunes int) bool {
	var value *string
	if json.Unmarshal(raw, &value) != nil || value == nil || len(*value) > maxBytes || utf8.RuneCountInString(*value) > maxRunes {
		return false
	}
	for _, r := range *value {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return false
		}
	}
	return true
}

func nullableDiagnosticVector(raw json.RawMessage) bool {
	var values []*float64
	if json.Unmarshal(raw, &values) != nil {
		return false
	}
	if values == nil {
		return true
	}
	if len(values) != 3 {
		return false
	}
	for _, value := range values {
		if value == nil || !finite(*value, 1e6) {
			return false
		}
	}
	return true
}

// Component traces are transient read-only snapshots. Keep their separate
// budget small enough to leave room for poses, logic, and the other traces.
func validateComponentTrace(raw json.RawMessage, ids map[string]bool, hidden, logicVisible map[string]bool, registry *ActorRegistry,
	componentCapabilities map[string]actorComponentCapabilities, currentControllerID string, currentControllerKnown bool) error {
	bad := errors.New("컴포넌트 실행 진단을 확인하세요.")
	if len(raw) > 32*1024 {
		return bad
	}
	trace, err := Object(raw, "version entries truncated omitted", "version entries truncated omitted")
	if err != nil {
		return bad
	}
	var version int
	var truncated *bool
	var omitted uint64
	if json.Unmarshal(trace["version"], &version) != nil || version != 1 ||
		json.Unmarshal(trace["truncated"], &truncated) != nil || truncated == nil ||
		json.Unmarshal(trace["omitted"], &omitted) != nil || omitted > 1_000_000 || (*truncated != (omitted > 0)) {
		return bad
	}
	entries, err := lifecycleArray(trace["entries"], 256)
	if err != nil {
		return bad
	}
	seen := make(map[string]bool)
	for _, rawEntry := range entries {
		entry, err := Object(rawEntry, "id active renderPresent visible body controller navigation", "id active renderPresent visible")
		if err != nil {
			return bad
		}
		var id string
		var active, renderPresent, visible *bool
		if json.Unmarshal(entry["id"], &id) != nil || !ValidID(id) || (ids != nil && !ids[id]) || seen[id] ||
			json.Unmarshal(entry["active"], &active) != nil || active == nil ||
			json.Unmarshal(entry["renderPresent"], &renderPresent) != nil || renderPresent == nil ||
			json.Unmarshal(entry["visible"], &visible) != nil || visible == nil ||
			(*visible && (!*active || !*renderPresent)) {
			return bad
		}
		seen[id] = true
		expectedActive := true
		var expectedCapabilities actorComponentCapabilities
		checkCapabilities := false
		capabilityID := id
		if registry != nil {
			actor, exists := registry.Actor(id)
			if !exists {
				return bad
			}
			ref := &ActorRef{Session: registry.snapshot.Session, LevelID: registry.snapshot.LevelID, ActorID: id, Generation: actor.Generation}
			expectedActive = registry.EffectiveActive(ref)
			capabilityID = actor.PrototypeID
		}
		if componentCapabilities != nil {
			var exists bool
			expectedCapabilities, exists = componentCapabilities[capabilityID]
			if !exists || *renderPresent != expectedCapabilities.render {
				return bad
			}
			checkCapabilities = true
		}
		logicShown, hasLogicVisibility := logicVisible[id]
		expectedVisible := expectedActive && *renderPresent && !hidden[id] && (!hasLogicVisibility || logicShown)
		if *active != expectedActive || *visible != expectedVisible {
			return bad
		}
		var body *map[string]json.RawMessage
		if json.Unmarshal(entry["body"], &body) != nil {
			return bad
		}
		if checkCapabilities && (body != nil) != expectedCapabilities.body {
			return bad
		}
		if body != nil {
			fields, err := Object(entry["body"], "kind attached collisionGroup collisionMask collisionEnabled linearVelocity angularVelocityDegrees", "kind attached collisionGroup collisionMask collisionEnabled linearVelocity angularVelocityDegrees")
			if err != nil {
				return bad
			}
			var kind string
			var attached, collisionEnabled *bool
			var collisionGroup, collisionMask *int64
			if json.Unmarshal(fields["kind"], &kind) != nil || !slices.Contains([]string{"static", "kinematic", "dynamic"}, kind) ||
				json.Unmarshal(fields["attached"], &attached) != nil || attached == nil ||
				json.Unmarshal(fields["collisionGroup"], &collisionGroup) != nil || collisionGroup == nil || *collisionGroup < -2147483648 || *collisionGroup > 2147483647 ||
				json.Unmarshal(fields["collisionMask"], &collisionMask) != nil || collisionMask == nil || *collisionMask < -2147483648 || *collisionMask > 2147483647 ||
				json.Unmarshal(fields["collisionEnabled"], &collisionEnabled) != nil || collisionEnabled == nil ||
				*attached != expectedActive || *collisionEnabled != (*attached && *collisionGroup != 0 && *collisionMask != 0) ||
				!nullableDiagnosticVector(fields["linearVelocity"]) || !nullableDiagnosticVector(fields["angularVelocityDegrees"]) {
				return bad
			}
		}
		var controller *map[string]json.RawMessage
		if json.Unmarshal(entry["controller"], &controller) != nil {
			return bad
		}
		if checkCapabilities && (controller != nil) != expectedCapabilities.controller {
			return bad
		}
		if controller != nil {
			fields, err := Object(entry["controller"], "grounded facingDegrees", "")
			if err != nil {
				return bad
			}
			var grounded *bool
			var facing *float64
			if json.Unmarshal(fields["grounded"], &grounded) != nil || json.Unmarshal(fields["facingDegrees"], &facing) != nil ||
				(grounded == nil) != (facing == nil) || (facing != nil && (!finite(*facing, 360) || *facing < 0 || *facing >= 360)) {
				return bad
			}
			if currentControllerKnown && (id == currentControllerID) != (grounded != nil && facing != nil) {
				return bad
			}
		}
		if rawNavigation, exists := entry["navigation"]; exists {
			var navigation *string
			if json.Unmarshal(rawNavigation, &navigation) != nil || navigation != nil && !slices.Contains([]string{"idle", "moving", "arrived", "blocked", "stopped", "cancelled"}, *navigation) {
				return bad
			}
		}
	}
	if ids != nil && len(seen)+int(omitted) != len(ids) {
		return bad
	}
	return nil
}

func validateDebuggerTrace(raw json.RawMessage) error {
	bad := errors.New("실행 중단점 추적을 확인하세요.")
	if len(raw) > 16*1024 {
		return bad
	}
	trace, err := Object(raw, "version paused reason location breakpoints events truncated omitted", "version paused reason breakpoints events truncated omitted")
	if err != nil {
		return bad
	}
	var version int
	var paused, truncated *bool
	var reason string
	var omitted uint64
	if json.Unmarshal(trace["version"], &version) != nil || version != 1 ||
		json.Unmarshal(trace["paused"], &paused) != nil || paused == nil ||
		json.Unmarshal(trace["reason"], &reason) != nil || !slices.Contains([]string{"running", "manual", "breakpoint", "step", "waiting"}, reason) ||
		json.Unmarshal(trace["truncated"], &truncated) != nil || truncated == nil ||
		json.Unmarshal(trace["omitted"], &omitted) != nil || omitted > 1_000_000 || *truncated != (omitted > 0) ||
		(*paused && reason == "running") || (!*paused && reason != "running") {
		return bad
	}
	location, ok := trace["location"]
	if !ok {
		return bad
	}
	if !bytes.Equal(bytes.TrimSpace(location), []byte("null")) {
		var value string
		if json.Unmarshal(location, &value) != nil || !breakpointKeyPattern.MatchString(value) {
			return bad
		}
	}
	var breakpoints []string
	if json.Unmarshal(trace["breakpoints"], &breakpoints) != nil || validateBreakpoints(breakpoints) != nil {
		return bad
	}
	entries, err := lifecycleArray(trace["events"], 64)
	if err != nil {
		return bad
	}
	var previous uint64
	for _, rawEntry := range entries {
		entry, err := Object(rawEntry, "sequence kind key actionPath actionType detail eventType", "sequence kind key actionPath actionType")
		if err != nil {
			return bad
		}
		var sequence uint64
		var kind, key string
		if json.Unmarshal(entry["sequence"], &sequence) != nil || sequence <= previous || sequence > 1_000_000_000 ||
			json.Unmarshal(entry["kind"], &kind) != nil || !slices.Contains([]string{"action", "branch", "call", "return", "breakpoint"}, kind) ||
			json.Unmarshal(entry["key"], &key) != nil || !breakpointKeyPattern.MatchString(key) ||
			!validTraceText(entry["actionPath"], 512) || !validTraceText(entry["actionType"], 64) {
			return bad
		}
		if detail, ok := entry["detail"]; ok && !validTraceText(detail, 512) {
			return bad
		}
		if eventType, ok := entry["eventType"]; ok && !validTraceText(eventType, 64) {
			return bad
		}
		previous = sequence
	}
	return nil
}

func validateState(raw json.RawMessage, ids map[string]bool) error {
	return validateStateMode(raw, ids, false)
}

func validateStateMode(raw json.RawMessage, ids map[string]bool, weak bool) error {
	bad := errors.New("엔진 행동 상태를 확인하세요.")
	f, err := Object(raw, "variables once visible collision transforms", "variables once visible collision transforms")
	if err != nil {
		return err
	}
	if err := validateStateVariables(f["variables"], ids, weak, false); err != nil {
		return err
	}
	if !idList(f["once"], nil, 128) {
		return bad
	}
	for _, name := range []string{"visible", "collision", "transforms"} {
		values, err := Object(f[name], "", "")
		if err != nil || len(values) > 256 {
			return bad
		}
		for id, rawValue := range values {
			if !ids[id] {
				return bad
			}
			if name != "transforms" {
				var value *bool
				if json.Unmarshal(rawValue, &value) != nil || value == nil {
					return bad
				}
				continue
			}
			v, err := Object(rawValue, "position rotation", "")
			if err != nil {
				return err
			}
			for key, value := range v {
				bound := 64.
				if key == "rotation" {
					bound = 360
				}
				if !vector(value, 3, bound) {
					return bad
				}
			}
		}
	}
	return nil
}

func validateStateVariables(raw json.RawMessage, ids map[string]bool, weak, gameOnly bool) error {
	bad := errors.New("엔진 행동 변수 상태를 확인하세요.")
	variables, err := Object(raw, "", "")
	if err != nil || len(variables) > 256 {
		return bad
	}
	for key, rawValue := range variables {
		parts := strings.Split(key, ":")
		if gameOnly && (len(parts) != 2 || parts[0] != "game") {
			return bad
		}
		if len(parts) == 2 {
			if (parts[0] != "game" && parts[0] != "level") || !ValidID(parts[1]) {
				return bad
			}
		} else if len(parts) != 3 || parts[0] != "entity" || !ids[parts[1]] || !ValidID(parts[2]) {
			return bad
		}
		if weak && weakStateValue(rawValue) {
			continue
		}
		var value any
		if json.Unmarshal(rawValue, &value) != nil {
			return bad
		}
		switch v := value.(type) {
		case bool:
		case float64:
			if !finite(v, 1e6) {
				return bad
			}
		case string:
			if len([]rune(v)) > 160 {
				return bad
			}
		default:
			return bad
		}
	}
	return nil
}

func ParseJob(data []byte) (JobRequest, error) {
	var request JobRequest
	if len(data) > MaxJobRequestBytes {
		return request, errors.New("엔진 작업 요청 크기 한도를 초과했습니다.")
	}
	if err := Decode(data, &request, "version type id request", "version type id request"); err != nil {
		return request, err
	}
	if request.Version != Version || request.Type != "job" || !ValidID(request.ID) {
		return request, errors.New("엔진 작업의 버전·식별자를 확인하세요.")
	}
	props, err := Object(request.Request, "", "kind")
	if err != nil {
		return request, err
	}
	var kind string
	_ = json.Unmarshal(props["kind"], &kind)
	if kind == "gameUIProjection" {
		_, err := ParseGameUIProjectionJob(request.Request)
		return request, err
	}
	if authoring, present := props["authoring"]; present {
		if kind != "mesh" && kind != "plan" {
			return request, errors.New("이 작업은 공개 제작 문맥을 사용하지 않습니다.")
		}
		fields, err := Object(authoring, "projectVersion prefabs", "projectVersion prefabs")
		if err != nil {
			return request, err
		}
		if _, err = registryInteger(fields["projectVersion"], 1, uint64(AuthoringProjectVersion)); err != nil {
			return request, err
		}
		if _, err = lifecycleArray(fields["prefabs"], 64); err != nil || len(fields["prefabs"]) > MaxProgramLibraryBytes {
			return request, errors.New("제작 문맥의 프리팹 목록은 64개·1 MiB까지입니다.")
		}
	}
	if kind == "mesh" || kind == "plan" || kind == "runtimeMesh" {
		if err := ValidateSceneContext(props["scene"], props["projectFunctions"]); err != nil {
			return request, err
		}
		if kind == "runtimeMesh" {
			if _, err := Object(request.Request, "kind scene prototypes projectFunctions alphaSupported", "kind scene prototypes"); err != nil {
				return request, err
			}
			if raw, exists := props["alphaSupported"]; exists {
				var supported bool
				if json.Unmarshal(raw, &supported) != nil {
					return request, errors.New("실행 메시 alpha 기능 협상 값이 잘못되었습니다.")
				}
			}
			if _, err := lifecycleArray(props["prototypes"], ActorRegistryMaxPrototypes); err != nil || len(props["prototypes"]) > MaxPrototypeBytes {
				return request, errors.New("실행 메시 원본 목록의 크기와 형식을 확인하세요.")
			}
		}
	} else if _, present := props["projectFunctions"]; present {
		return request, errors.New("이 작업은 공용 함수 문맥을 사용하지 않습니다.")
	}
	return request, nil
}
func ParseJobResult(data []byte, id string) (JobResult, error) {
	var result JobResult
	if len(data) > MaxJobResponseBytes {
		return result, errors.New("엔진 작업 응답 크기 한도를 초과했습니다.")
	}
	f, err := Object(data, "version type id result error", "version type id")
	if err != nil {
		return result, err
	}
	if json.Unmarshal(data, &result) != nil || result.Version != Version || result.Type != "jobResult" || result.ID != id || !ValidID(result.ID) || len(f) != 4 {
		return result, errors.New("엔진 작업 응답의 버전·식별자·형식을 확인하세요.")
	}
	if result.Error != "" {
		if len(result.Error) > MaxMessageBytes || len(result.Result) > 0 {
			return result, errors.New("엔진 작업 오류 형식을 확인하세요.")
		}
	} else if len(result.Result) == 0 || string(result.Result) == "null" {
		return result, errors.New("엔진 작업 결과가 없습니다.")
	}
	return result, nil
}

func ParseJobProgress(data []byte, id string) (JobProgress, error) {
	var progress JobProgress
	if len(data) > MaxJobProgressBytes {
		return progress, errors.New("엔진 작업 진행 메시지 크기 한도를 초과했습니다.")
	}
	fields, err := Object(data, "version type id stage completed total", "version type id stage completed total")
	if err != nil {
		return progress, err
	}
	if err := json.Unmarshal(data, &progress); err != nil || len(fields) != 6 || progress.Version != Version || progress.Type != "jobProgress" || progress.ID != id || !ValidID(progress.ID) {
		return progress, errors.New("엔진 작업 진행 메시지의 버전·식별자·형식을 확인하세요.")
	}
	if progress.Stage != "parse" && progress.Stage != "normalize" && progress.Stage != "mesh" {
		return progress, errors.New("엔진 작업 진행 단계가 올바르지 않습니다.")
	}
	if progress.Total <= 0 || progress.Total > MaxJobRequestBytes || progress.Completed < 0 || progress.Completed > progress.Total {
		return progress, errors.New("엔진 작업 진행 횟수가 올바르지 않습니다.")
	}
	return progress, nil
}
