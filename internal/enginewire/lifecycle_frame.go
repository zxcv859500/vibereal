package enginewire

import (
	"bytes"
	"encoding/json"
	"maps"
	"math"
)

// FrameValidator owns the accepted registry for one engine visit. Callers must
// serialize Validate calls. A rejected frame never advances the accepted state.
// Stream sequence checking remains in the packet owner, outside this validator.
type FrameValidator struct {
	ids                   map[string]bool
	audioAssetIDs         map[string]bool
	audioSequence         uint64
	componentCapabilities map[string]actorComponentCapabilities
	currentControllerID   string
	context               *ActorRegistryContext
	previous              *ActorRegistry
	visitEpoch            string
	resourceRevision      uint64
	renderBudget          *lifecycleRenderBudget
	programs              *runtimeProgramLibrary
	instances             runtimeInstances
	ui                    *uiRuntimeState
}

func NewFrameValidator(start Start) (*FrameValidator, error) {
	if len(start.Lifecycle) > 0 {
		if err := ValidateLifecycleInputBudget(start.Lifecycle); err != nil {
			return nil, err
		}
	}
	raw, err := Marshal(start, MaxStartWithHistoryBytes)
	if err != nil {
		return nil, err
	}
	start, err = ValidateStart(raw)
	if err != nil {
		return nil, err
	}
	fields, err := Object(raw, "", "")
	if err != nil {
		return nil, err
	}
	audioIDs, err := audioAssetIDs(start.Scene)
	if err != nil {
		return nil, err
	}
	lifecycle, err := validateLifecycleStart(start, fields)
	if err != nil {
		return nil, err
	}
	if lifecycle == nil {
		ids, err := SceneIDs(start.Scene)
		if err != nil {
			return nil, err
		}
		capabilities, currentController, err := sceneComponentCapabilities(start.Scene)
		if err != nil {
			return nil, err
		}
		return &FrameValidator{ids: ids, audioAssetIDs: audioIDs, componentCapabilities: capabilities,
			currentControllerID: currentController}, nil
	}
	ui, err := parseGameUIStart(fields["ui"], start, lifecycle)
	if err != nil {
		return nil, err
	}
	return &FrameValidator{context: lifecycle.context, previous: lifecycle.initial, audioAssetIDs: audioIDs,
		visitEpoch: start.VisitEpoch, resourceRevision: start.ResourceRevision, renderBudget: lifecycle.renderBudget,
		programs: lifecycle.programs, instances: lifecycle.instances, ui: ui}, nil
}

func (v *FrameValidator) Validate(raw json.RawMessage) error {
	if v == nil {
		return lifecycleError("프레임 검증 문맥을 확인하세요.")
	}
	if v.ui == nil {
		return v.validateWorld(raw)
	}
	if len(raw) > MaxPacketBytes {
		return uiRuntimeError()
	}
	f, err := Object(raw, "", "")
	if err != nil {
		return err
	}
	uiRaw, exists := f["ui"]
	if !exists {
		return uiRuntimeError()
	}
	if len(raw)-len(uiRaw) > MaxFrameBytes+6 {
		return uiRuntimeError()
	}
	delete(f, "ui")
	world, err := json.Marshal(f)
	if err != nil {
		return err
	}
	// Neither validator can publish a partial accepted state. The UI trial only
	// replaces its viewport map after success and otherwise shares immutable data.
	trial := *v
	uiTrial := *v.ui
	trial.ui = &uiTrial
	if err := trial.validateWorld(world); err != nil {
		return err
	}
	if err := uiTrial.validateFrame(uiRaw, v.visitEpoch, v.resourceRevision); err != nil {
		return err
	}
	if !bytes.Equal(uiTrial.transition, []byte("null")) {
		var transition struct {
			Intent string
			Portal json.RawMessage
		}
		_ = json.Unmarshal(uiTrial.transition, &transition)
		if transition.Intent == "portal" && !uiJSONEqual(transition.Portal, f["portal"]) {
			return uiRuntimeError()
		}
	}
	*v = trial
	return nil
}

func (v *FrameValidator) validateWorld(raw json.RawMessage) error {
	if v == nil || len(raw) > MaxFrameBytes {
		return lifecycleError("프레임 검증 문맥 또는 512 KiB 한도를 확인하세요.")
	}
	if v.context == nil {
		if len(raw) > MaxFrameBytes {
			return lifecycleError("프레임 크기 한도를 확인하세요.")
		}
		f, err := Object(raw, "status poses hidden playTime logic portal visit audioEvents animations ruleTrace functionTrace componentTrace debuggerTrace", "status poses hidden playTime")
		if err != nil {
			return err
		}
		if err := validateFrameFields(f, v.ids, nil, nil, v.componentCapabilities, v.currentControllerID, true); err != nil {
			return err
		}
		sequence, err := validateAudioEvents(f["audioEvents"], v.audioAssetIDs, v.audioSequence)
		if err != nil {
			return err
		}
		v.audioSequence = sequence
		return nil
	}
	f, err := Object(raw, "status poses hidden playTime logic portal visit registry camera visitEpoch resourceRevision audioEvents animations ruleTrace functionTrace componentTrace debuggerTrace",
		"status poses hidden playTime registry camera visitEpoch resourceRevision")
	if err != nil {
		return err
	}
	epoch, err := registryID(f["visitEpoch"])
	if err != nil || epoch != v.visitEpoch {
		return lifecycleError("다른 방문의 프레임입니다.")
	}
	revision, err := registryInteger(f["resourceRevision"], 1, ActorRegistryMaxSafeInteger)
	if err != nil || revision != v.resourceRevision {
		return lifecycleError("준비한 자원 번호와 다릅니다.")
	}
	registry, err := ParseActorRegistrySnapshot(f["registry"], v.context)
	if err != nil {
		return err
	}
	if err := ValidateActorRegistryTransition(v.previous, registry); err != nil {
		return err
	}
	camera, err := validateLifecycleCamera(f["camera"], registry)
	if err != nil {
		return err
	}
	ids := registryIDs(registry)
	currentControllerID := ""
	if camera.Controller != nil {
		currentControllerID = camera.Controller.ActorID
	}
	if err := validateFrameFields(f, ids, registry, v.programs, v.context.componentCapabilities, currentControllerID, true); err != nil {
		return err
	}
	audioSequence, err := validateAudioEvents(f["audioEvents"], v.audioAssetIDs, v.audioSequence)
	if err != nil {
		return err
	}
	var instances runtimeInstances
	if v.programs != nil {
		instances, err = v.programs.validateState(f["logic"], registry)
		if err != nil {
			return err
		}
		if err := validateProgramTransition(v.instances, instances, v.previous, registry); err != nil {
			return err
		}
	}
	var poses []struct {
		ID     string    `json:"id"`
		P      []float64 `json:"p"`
		Matrix []float64 `json:"matrix"`
	}
	_ = json.Unmarshal(f["poses"], &poses)
	for _, pose := range poses {
		m := pose.Matrix
		determinant := m[0]*(m[5]*m[10]-m[9]*m[6]) - m[4]*(m[1]*m[10]-m[9]*m[2]) + m[8]*(m[1]*m[6]-m[5]*m[2])
		if m[3] != 0 || m[7] != 0 || m[11] != 0 || m[15] != 1 ||
			pose.P[0] != m[12] || pose.P[1] != m[13] || pose.P[2] != m[14] || math.Abs(determinant) < 1e-12 {
			return lifecycleError("프레임은 위치가 일치하는 affine world matrix여야 합니다.")
		}
		if camera.Controller != nil && camera.Controller.ActorID == pose.ID &&
			(camera.Focus[0] != pose.P[0] || camera.Focus[1] != pose.P[1] || camera.Focus[2] != pose.P[2]) {
			return lifecycleError("카메라 초점과 controller 위치가 다릅니다.")
		}
	}
	var hidden []string
	_ = json.Unmarshal(f["hidden"], &hidden)
	hiddenSet := make(map[string]bool, len(hidden))
	for _, id := range hidden {
		hiddenSet[id] = true
	}
	for id := range ids {
		if !registry.effective[id] && !hiddenSet[id] {
			return lifecycleError("비활성 액터가 숨김 목록에 없습니다.")
		}
	}
	if err := v.renderBudget.validateDraw(registry, hiddenSet); err != nil {
		return err
	}
	if visit, exists := f["visit"]; exists {
		visitFields, err := Object(visit, "hidden remaining logic lifecycle", "hidden lifecycle")
		if err != nil {
			return err
		}
		saved, err := validateLifecycleVisit(visitFields["lifecycle"], v.context)
		if err != nil {
			return err
		}
		if !sameRegistry(registry, saved.registry) || !sameCamera(camera, saved.camera) {
			return lifecycleError("방문 저장과 현재 프레임의 액터·카메라가 다릅니다.")
		}
		if v.programs != nil && !sameProgramJSON(f["logic"], visitFields["logic"]) {
			return lifecycleError("방문 저장과 현재 프레임의 프로그램 상태가 다릅니다.")
		}
		var status struct{ Collected int }
		_ = json.Unmarshal(f["status"], &status)
		var collectedIDs []string
		_ = json.Unmarshal(visitFields["hidden"], &collectedIDs)
		if saved.collected != status.Collected || len(collectedIDs) > saved.collected {
			return lifecycleError("방문 저장과 현재 수집 점수가 다릅니다.")
		}
	}
	v.previous = registry
	v.instances = instances
	v.audioSequence = audioSequence
	return nil
}

func registryIDs(registry *ActorRegistry) map[string]bool {
	ids := make(map[string]bool, len(registry.actors))
	for id := range registry.actors {
		ids[id] = true
	}
	return ids
}

func sameRegistry(a, b *ActorRegistry) bool {
	return a.snapshot.Session == b.snapshot.Session && a.snapshot.LevelID == b.snapshot.LevelID &&
		a.snapshot.Revision == b.snapshot.Revision && a.snapshot.NextGeneration == b.snapshot.NextGeneration && maps.Equal(a.actors, b.actors)
}

type lifecycleCamera struct {
	Controller *ActorRef
	Focus      [3]float64
}

func sameCamera(a, b lifecycleCamera) bool {
	if a.Focus != b.Focus || (a.Controller == nil) != (b.Controller == nil) {
		return false
	}
	return a.Controller == nil || *a.Controller == *b.Controller
}

func validateLifecycleCamera(raw json.RawMessage, registry *ActorRegistry) (lifecycleCamera, error) {
	var camera lifecycleCamera
	f, err := Object(raw, "controller focus", "focus")
	if err != nil {
		return camera, err
	}
	controller, present := f["controller"]
	if !present || !vector(f["focus"], 3, 1e6) {
		return camera, lifecycleError("카메라의 controller와 초점을 확인하세요.")
	}
	camera.Controller, err = ParseActorRef(controller)
	if err != nil {
		return camera, err
	}
	_ = json.Unmarshal(f["focus"], &camera.Focus)
	expected := ""
	for id, actor := range registry.actors {
		if registry.effective[id] && registry.context.catalog[actor.PrototypeID] {
			expected = id
		}
	}
	if camera.Controller == nil {
		if expected != "" {
			return camera, lifecycleError("활성 controller의 카메라 참조가 필요합니다.")
		}
	} else if !registry.EffectiveActive(camera.Controller) || camera.Controller.ActorID != expected {
		return camera, lifecycleError("카메라 참조는 현재 활성 controller여야 합니다.")
	}
	return camera, nil
}

type lifecycleVisit struct {
	registry  *ActorRegistry
	camera    lifecycleCamera
	collected int
}

func validateLifecycleVisit(raw json.RawMessage, context *ActorRegistryContext) (*lifecycleVisit, error) {
	if len(raw) > MaxFrameBytes {
		return nil, lifecycleError("방문 수명 자료는 512 KiB까지입니다.")
	}
	f, err := Object(raw, "registry placements camera collected", "registry placements camera collected")
	if err != nil {
		return nil, err
	}
	registry, err := ParseActorRegistrySnapshot(f["registry"], context)
	if err != nil {
		return nil, err
	}
	camera, err := validateLifecycleCamera(f["camera"], registry)
	if err != nil {
		return nil, err
	}
	collected, err := registryInteger(f["collected"], 0, 256)
	if err != nil {
		return nil, err
	}
	placements, err := lifecycleArray(f["placements"], ActorRegistryMaxActors)
	if err != nil || len(placements) != len(registry.actors) {
		return nil, lifecycleError("방문 배치와 살아 있는 액터 집합이 다릅니다.")
	}
	seen := make(map[string]bool, len(placements))
	for _, placement := range placements {
		p, err := Object(placement, "id position rotation scale scale3", "id position rotation scale scale3")
		if err != nil {
			return nil, err
		}
		id, err := registryID(p["id"])
		if _, exists := registry.actors[id]; err != nil || !exists || seen[id] {
			return nil, lifecycleError("방문 배치 ID가 없거나 중복됐습니다.")
		}
		seen[id] = true
		if !vector(p["position"], 3, 64) || !vector(p["rotation"], 3, 360) || !vector(p["scale3"], 3, 20) {
			return nil, lifecycleError("방문 배치 벡터 범위를 확인하세요.")
		}
		var position []float64
		_ = json.Unmarshal(p["position"], &position)
		if registry.actors[id].ParentID == "" && (position[1] < 0 || position[1] > 12) {
			return nil, lifecycleError("방문 루트의 로컬 Y는 0~12여야 합니다.")
		}
		var scale *float64
		var axes []float64
		_ = json.Unmarshal(p["scale3"], &axes)
		if json.Unmarshal(p["scale"], &scale) != nil || scale == nil || !finite(*scale, 4) || *scale < .2 {
			return nil, lifecycleError("방문 배율은 0.2~4여야 합니다.")
		}
		for _, axis := range axes {
			if axis < .05 {
				return nil, lifecycleError("방문 축 배율은 0.05~20이어야 합니다.")
			}
		}
	}
	return &lifecycleVisit{registry, camera, int(collected)}, nil
}
