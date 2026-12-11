package enginewire

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

const (
	MaxLifecycleBytes = 4 << 20
	MaxPrototypeBytes = 3 << 20
)

type lifecycleStart struct {
	context      *ActorRegistryContext
	initial      *ActorRegistry
	renderBudget *lifecycleRenderBudget
	programs     *runtimeProgramLibrary
	instances    runtimeInstances
}

// Per-prototype counts are instance draw costs, not deduplicated resident costs.
// The preparing host must derive them from the exact baked native catalog.
type lifecycleRenderBudget struct {
	environment uint64
	vertices    map[string]uint64
}

const MaxLifecycleDrawVertices = 600000

func lifecycleError(message string) error {
	return errors.New("실행 수명 통신: " + message)
}

func lifecycleArray(raw json.RawMessage, max int) ([]json.RawMessage, error) {
	var values []json.RawMessage
	if json.Unmarshal(raw, &values) != nil || values == nil || len(values) > max {
		return nil, lifecycleError(fmt.Sprintf("null이 아닌 %d개 이하의 배열이 필요합니다.", max))
	}
	return values, nil
}

// The wire checks shape, ownership and budgets. Object/component and compiled
// behavior semantics are checked by the runtime validator before simulation.
func validateLifecycleStart(start Start, envelope map[string]json.RawMessage) (*lifecycleStart, error) {
	count := 0
	for _, key := range []string{"lifecycle", "visitEpoch", "resourceRevision"} {
		if _, exists := envelope[key]; exists {
			count++
		}
	}
	if count == 0 {
		return nil, nil
	}
	if count != 3 || !ValidID(start.VisitEpoch) {
		return nil, lifecycleError("lifecycle·visitEpoch·resourceRevision을 함께 지정하세요.")
	}
	if _, err := registryInteger(envelope["resourceRevision"], 1, ActorRegistryMaxSafeInteger); err != nil {
		return nil, err
	}
	if values, err := lifecycleArray(envelope["colliders"], 0); err != nil || len(values) != 0 {
		return nil, lifecycleError("수명 시작의 colliders는 빈 배열이어야 합니다. 원본의 로컬 충돌 범위를 사용하세요.")
	}
	fields, err := Object(start.Lifecycle, "config prototypes visit behavior renderBudget generationHistory", "config prototypes")
	if err != nil {
		return nil, err
	}
	base, err := lifecycleBase(start.Lifecycle, fields)
	if err != nil {
		return nil, err
	}
	// Preserve strict raw JSON validation before canonical byte accounting.
	canonical, err := PayloadJSON(base)
	if err != nil {
		return nil, err
	}
	if len(canonical) > MaxLifecycleBytes {
		return nil, lifecycleError("수명 문맥은 4 MiB까지입니다.")
	}
	context, err := ParseActorRegistryContext(fields["config"])
	if err != nil {
		return nil, err
	}
	prototypeJSON, err := PayloadJSON(fields["prototypes"])
	if err != nil || len(prototypeJSON) > MaxPrototypeBytes || len(fields["prototypes"]) > MaxPrototypeBytes {
		return nil, lifecycleError("원본 목록은 3 MiB까지입니다.")
	}
	prototypes, err := lifecycleArray(fields["prototypes"], ActorRegistryMaxPrototypes)
	if err != nil {
		return nil, err
	}
	known := make(map[string]bool, len(prototypes))
	rendered := make(map[string]bool, len(prototypes))
	componentCapabilities := make(map[string]actorComponentCapabilities, len(prototypes))
	for _, prototype := range prototypes {
		p, err := Object(prototype, "id object collider", "id object")
		if err != nil {
			return nil, err
		}
		id, err := registryID(p["id"])
		if err != nil || known[id] {
			return nil, lifecycleError("원본 ID가 올바르지 않거나 중복됐습니다.")
		}
		if _, exists := context.catalog[id]; !exists {
			return nil, lifecycleError("설정에 없는 원본입니다.")
		}
		known[id] = true
		object, err := Object(p["object"], "", "id type")
		if err != nil {
			return nil, err
		}
		if _, err := registryID(object["id"]); err != nil {
			return nil, err
		}
		var kind string
		if json.Unmarshal(object["type"], &kind) != nil {
			return nil, lifecycleError("원본 종류는 문자열이어야 합니다.")
		}
		controller := kind == "player"
		rendered[id] = kind != "entity"
		if components, exists := object["components"]; exists {
			c, err := Object(components, "", "")
			if err != nil {
				return nil, err
			}
			if value, exists := c["controller"]; exists {
				if _, err := Object(value, "", ""); err != nil {
					return nil, err
				}
				controller = true
			}
			if rawComponentPresent(c["render"]) {
				rendered[id] = true
			}
		}
		if controller != context.catalog[id] {
			return nil, lifecycleError("원본과 controller 선언이 다릅니다.")
		}
		if collider, exists := p["collider"]; exists {
			c, err := Object(collider, "half offset", "half offset")
			if err != nil || !vector(c["half"], 3, 1e6) || !vector(c["offset"], 3, 1e6) {
				return nil, lifecycleError("원본 충돌 범위를 확인하세요.")
			}
			var half []float64
			_ = json.Unmarshal(c["half"], &half)
			for _, n := range half {
				if n < 0 {
					return nil, lifecycleError("충돌 반경은 음수일 수 없습니다.")
				}
			}
		}
		componentCapabilities[id] = componentCapabilitiesForObject(object)
		rendered[id] = componentCapabilities[id].render
	}
	if len(known) != len(context.catalog) {
		return nil, lifecycleError("설정과 원본 목록이 일치하지 않습니다.")
	}
	context.componentCapabilities = componentCapabilities
	var scene struct {
		Objects []struct {
			ID       string `json:"id"`
			ParentID string `json:"parentId"`
		} `json:"objects"`
	}
	_ = json.Unmarshal(start.Scene, &scene)
	if len(scene.Objects) != len(context.seed) {
		return nil, lifecycleError("장면과 작성 초기 목록이 다릅니다.")
	}
	for _, object := range scene.Objects {
		seed, exists := context.seed[object.ID]
		if !exists || seed.ParentID != object.ParentID {
			return nil, lifecycleError("장면과 작성 초기 ID·부모가 다릅니다.")
		}
	}
	actors := make([]ActorRegistryActor, 0, len(context.seed))
	for _, seed := range context.Seed() {
		actors = append(actors, ActorRegistryActor{seed.ID, 0, seed.PrototypeID, seed.ParentID, seed.Active})
	}
	initial, err := validateActorRegistry(ActorRegistrySnapshot{context.session, context.levelID, 0, 1, actors}, context)
	if err != nil {
		return nil, err
	}
	if visit, exists := fields["visit"]; exists {
		parsed, err := validateLifecycleVisit(visit, context)
		if err != nil {
			return nil, err
		}
		initial = parsed.registry
	}
	sceneFields, err := Object(start.Scene, "", "objects")
	if err != nil {
		return nil, err
	}
	var programs *runtimeProgramLibrary
	if behavior, exists := fields["behavior"]; exists {
		programs, err = parseRuntimeProgramLibrary(behavior, fields["prototypes"], context)
		if err != nil {
			return nil, err
		}
	}
	if programs != nil {
		_, hasLifecycleVisit := fields["visit"]
		_, hasBehaviorVisit := sceneFields["visit"]
		if hasLifecycleVisit != hasBehaviorVisit {
			return nil, lifecycleError("프로그램 복원에는 수명 방문과 행동 방문을 함께 지정하세요.")
		}
	}
	if err := validateLifecycleStartState(sceneFields, initial, programs); err != nil {
		return nil, err
	}
	instances := runtimeInstances{}
	if programs != nil && sceneFields["visit"] != nil {
		visit, err := Object(sceneFields["visit"], "hidden remaining logic", "hidden logic")
		if err != nil {
			return nil, err
		}
		instances, err = programs.validateState(visit["logic"], initial)
		if err != nil {
			return nil, err
		}
	}
	var renderBudget *lifecycleRenderBudget
	if raw, exists := fields["renderBudget"]; exists {
		renderBudget, err = parseLifecycleRenderBudget(raw, rendered)
		if err != nil {
			return nil, err
		}
		hidden := make(map[string]bool)
		if visit, exists := sceneFields["visit"]; exists {
			var state struct {
				Hidden []string `json:"hidden"`
				Logic  struct {
					Visible map[string]bool `json:"visible"`
				} `json:"logic"`
			}
			_ = json.Unmarshal(visit, &state) // Shape was checked by validateLifecycleStartState.
			for _, id := range state.Hidden {
				hidden[id] = true
			}
			for id, visible := range state.Logic.Visible {
				if !visible {
					hidden[id] = true
				}
			}
		}
		if err := renderBudget.validateDraw(initial, hidden); err != nil {
			return nil, err
		}
	}
	if behavior, exists := fields["behavior"]; exists {
		_ = behavior // Already validated before restored state.
		if _, exists := sceneFields["logic"]; exists {
			return nil, lifecycleError("컴파일된 행동과 장면 logic을 함께 지정할 수 없습니다.")
		}
		if start.ProjectFunctions != nil {
			library, err := lifecycleArray(start.ProjectFunctions, 0)
			if err != nil || len(library) != 0 {
				return nil, lifecycleError("컴파일된 행동은 자체 공용 함수 목록을 사용합니다.")
			}
		}
	}
	if history, exists := fields["generationHistory"]; exists {
		if _, restored := fields["visit"]; !restored {
			return nil, captureError()
		}
		if err := validateGenerationHistory(history, initial, programs, instances); err != nil {
			return nil, err
		}
	}
	return &lifecycleStart{context: context, initial: initial, renderBudget: renderBudget, programs: programs, instances: instances}, nil
}

func rawComponentPresent(raw json.RawMessage) bool {
	return len(raw) > 0 && !bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func componentCapabilitiesForObject(object map[string]json.RawMessage) actorComponentCapabilities {
	capabilities := programCapabilities(object)
	var kind string
	_ = json.Unmarshal(object["type"], &kind)
	return actorComponentCapabilities{
		render:     kind != "entity" || capabilities["render"],
		body:       capabilities["body"],
		controller: kind == "player" || capabilities["controller"],
	}
}

func sceneComponentCapabilities(scene json.RawMessage) (map[string]actorComponentCapabilities, string, error) {
	var source struct {
		Version int               `json:"version"`
		Physics json.RawMessage   `json:"physics"`
		Objects []json.RawMessage `json:"objects"`
	}
	if json.Unmarshal(scene, &source) != nil || source.Objects == nil {
		return nil, "", lifecycleError("시작 장면의 컴포넌트 원본을 읽을 수 없습니다.")
	}
	capabilities := make(map[string]actorComponentCapabilities, len(source.Objects))
	currentController := ""
	legacyPropBody := false
	for _, raw := range source.Objects {
		object, err := Object(raw, "", "id")
		if err != nil {
			return nil, "", err
		}
		id, err := registryID(object["id"])
		if err != nil {
			return nil, "", err
		}
		componentCapabilities := componentCapabilitiesForObject(object)
		if _, duplicate := capabilities[id]; duplicate {
			return nil, "", lifecycleError("시작 장면의 액터 ID가 중복됐습니다.")
		}
		capabilities[id] = componentCapabilities
		if !componentCapabilities.controller && componentCapabilities.body && rawComponentPresent(object["body"]) {
			legacyPropBody = true
		}
		if currentController == "" && componentCapabilities.controller {
			currentController = id
		}
	}
	physicsWorld := source.Version >= 4 || rawComponentPresent(source.Physics) || legacyPropBody
	if !physicsWorld {
		for id, componentCapabilities := range capabilities {
			componentCapabilities.body = false
			capabilities[id] = componentCapabilities
		}
	}
	return capabilities, currentController, nil
}

func parseLifecycleRenderBudget(raw json.RawMessage, rendered map[string]bool) (*lifecycleRenderBudget, error) {
	f, err := Object(raw, "environmentVertices prototypeVertices", "environmentVertices prototypeVertices")
	if err != nil {
		return nil, err
	}
	environment, err := registryInteger(f["environmentVertices"], 0, MaxLifecycleDrawVertices)
	if err != nil || environment%3 != 0 {
		return nil, lifecycleError("환경 정점은 600,000 이하의 3의 배수 정수여야 합니다.")
	}
	entries, err := lifecycleArray(f["prototypeVertices"], ActorRegistryMaxPrototypes)
	if err != nil || len(entries) != len(rendered) {
		return nil, lifecycleError("정점 예산과 원본 목록이 다릅니다.")
	}
	budget := &lifecycleRenderBudget{environment: environment, vertices: make(map[string]uint64, len(entries))}
	for _, entry := range entries {
		p, err := Object(entry, "prototypeId vertices", "prototypeId vertices")
		if err != nil {
			return nil, err
		}
		id, err := registryID(p["prototypeId"])
		shown, exists := rendered[id]
		if _, duplicate := budget.vertices[id]; err != nil || !exists || duplicate {
			return nil, lifecycleError("정점 예산의 원본 ID가 없거나 중복됐습니다.")
		}
		vertices, err := registryInteger(p["vertices"], 0, MaxLifecycleDrawVertices)
		if err != nil || vertices%3 != 0 || (shown && vertices == 0) || (!shown && vertices != 0) {
			return nil, lifecycleError("표시 원본 정점은 3 이상인 3의 배수이며 표시 없는 원본은 0이어야 합니다.")
		}
		budget.vertices[id] = vertices
	}
	return budget, nil
}

func (b *lifecycleRenderBudget) validateDraw(registry *ActorRegistry, hidden map[string]bool) error {
	if b == nil {
		return nil
	}
	total := b.environment
	for id, actor := range registry.actors {
		if registry.effective[id] && !hidden[id] {
			total += b.vertices[actor.PrototypeID]
			if total > MaxLifecycleDrawVertices {
				return lifecycleError("환경과 표시 중인 인스턴스는 합계 정점 600,000개까지 그릴 수 있습니다.")
			}
		}
	}
	return nil
}

func validateLifecycleStartState(scene map[string]json.RawMessage, initial *ActorRegistry, programs *runtimeProgramLibrary) error {
	ids := registryIDs(initial)
	if game, exists := scene["gameState"]; exists {
		if err := validateStateVariables(game, ids, true, true); err != nil {
			return err
		}
	}
	if visit, exists := scene["visit"]; exists {
		f, err := Object(visit, "hidden remaining logic", "hidden")
		if err != nil {
			return err
		}
		if !idList(f["hidden"], ids, 256) {
			return lifecycleError("복원할 숨김 목록을 확인하세요.")
		}
		if raw, exists := f["remaining"]; exists {
			var remaining *float64
			if json.Unmarshal(raw, &remaining) != nil || (remaining != nil && (!finite(*remaining, 600) || *remaining < 0)) {
				return lifecycleError("복원할 남은 시간을 확인하세요.")
			}
		}
		if logic, exists := f["logic"]; exists {
			if err := validateRuntimeState(logic, ids, initial, programs); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateCompiledBehavior(raw json.RawMessage) error {
	f, err := Object(raw, "version logic projectFunctions", "version logic projectFunctions")
	if err != nil {
		return err
	}
	if version, err := registryInteger(f["version"], 1, 1); err != nil || version != 1 {
		return lifecycleError("컴파일된 행동 형식은 1이어야 합니다.")
	}
	logic, err := Object(f["logic"], "version variables signals functions rules", "version variables signals functions rules")
	if err != nil {
		return err
	}
	if _, err := registryInteger(logic["version"], 7, 7); err != nil {
		return lifecycleError("컴파일된 logic 형식은 7이어야 합니다.")
	}
	for key, max := range map[string]int{"variables": 128, "signals": 32, "functions": 32, "rules": 128} {
		if _, err := lifecycleArray(logic[key], max); err != nil {
			return err
		}
	}
	library, err := PayloadJSON(f["projectFunctions"])
	if err != nil || len(library) > MaxProjectFunctionsBytes {
		return lifecycleError("컴파일된 공용 함수는 512 KiB까지입니다.")
	}
	_, err = lifecycleArray(f["projectFunctions"], 32)
	return err
}

// JSON null is legal only for a typed weak actor value, never for a container.
func weakStateValue(raw json.RawMessage) bool {
	raw = bytes.Trim(raw, " \t\r\n")
	if bytes.Equal(raw, []byte("null")) || (len(raw) > 0 && raw[0] == '{') {
		_, err := ParseActorRef(raw)
		return err == nil
	}
	return false
}
