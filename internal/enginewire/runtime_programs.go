package enginewire

// The wire owns immutable program declarations, not executable source. Full AST
// semantics are checked by VibeRuntimePrograms before the child emits ready.
// These independent checks bind snapshots to that accepted declaration library.
import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const MaxProgramLibraryBytes = 1 << 20

// CompiledBehaviorVersion is the UI-capable private behavior envelope. Older
// envelopes 1 and 2 remain accepted on their existing non-UI paths.
const CompiledBehaviorVersion = 3

type runtimeValueType struct {
	kind    string
	options []string
	owner   string
}
type runtimeLogicMeta struct {
	variables map[string]runtimeValueType
	signals   map[string]string
	rules     map[string]bool
	counts    [4]int // variables, rules, functions, declared signals
}
type runtimeProgramNode struct {
	id, prototype string
	parent        int
	portalInput   string
}
type runtimeProgramInput struct {
	kind     string
	value    runtimeValueType
	requires []string
}
type runtimeProgram struct {
	logic  runtimeLogicMeta
	nodes  []runtimeProgramNode
	inputs map[string]runtimeProgramInput
}
type runtimeProgramLibrary struct {
	version      int
	uiActions    map[string]bool
	base         runtimeLogicMeta
	programs     map[string]*runtimeProgram
	capabilities map[string]map[string]bool
}
type runtimeInstance struct {
	programID string
	root      ActorRef
	started   bool
	bindings  json.RawMessage
}
type runtimeInstances map[string]runtimeInstance

func programError() error {
	return lifecycleError("비공개 프로그램 선언·입력·인스턴스 상태를 확인하세요.")
}

func programString(raw json.RawMessage, max int, nonempty bool) (string, error) {
	var value *string
	if json.Unmarshal(raw, &value) != nil || value == nil || utf8.RuneCountInString(*value) > max || (nonempty && strings.TrimSpace(*value) == "") {
		return "", programError()
	}
	return *value, nil
}

func parseProgramValueType(f map[string]json.RawMessage, actor bool) (runtimeValueType, error) {
	kind, err := programString(f["type"], 16, true)
	if err != nil || (!slices.Contains([]string{"boolean", "number", "string"}, kind) && !(actor && kind == "actor")) {
		return runtimeValueType{}, programError()
	}
	value := runtimeValueType{kind: kind}
	if raw, exists := f["options"]; exists {
		items, err := lifecycleArray(raw, 32)
		if err != nil || kind != "string" || len(items) == 0 {
			return value, programError()
		}
		for _, item := range items {
			option, err := programString(item, 160, true)
			if err != nil || slices.Contains(value.options, option) {
				return value, programError()
			}
			value.options = append(value.options, option)
		}
	}
	return value, nil
}

func (value runtimeValueType) check(raw json.RawMessage) error {
	if len(raw) == 0 {
		return programError()
	}
	switch value.kind {
	case "actor":
		_, err := ParseActorRef(raw)
		return err
	case "boolean":
		var v *bool
		if json.Unmarshal(raw, &v) != nil || v == nil {
			return programError()
		}
	case "number":
		var v *float64
		if json.Unmarshal(raw, &v) != nil || v == nil || !finite(*v, 1e6) {
			return programError()
		}
	case "string":
		v, err := programString(raw, 160, false)
		if err != nil || (len(value.options) > 0 && !slices.Contains(value.options, v)) {
			return programError()
		}
	default:
		return programError()
	}
	return nil
}

func parseRuntimeLogicMeta(raw json.RawMessage, localNodes map[string]bool) (runtimeLogicMeta, error) {
	return parseRuntimeLogicMetaMode(raw, localNodes, false)
}

func parseRuntimeLogicMetaMode(raw json.RawMessage, localNodes map[string]bool, legacy bool) (runtimeLogicMeta, error) {
	m := runtimeLogicMeta{variables: map[string]runtimeValueType{}, signals: map[string]string{}, rules: map[string]bool{}}
	required := "version variables signals functions rules"
	if legacy {
		required = "version variables rules"
	}
	f, err := Object(raw, "version variables signals functions rules", required)
	if err != nil {
		return m, err
	}
	version, err := registryInteger(f["version"], 1, 7)
	if err != nil || version != 7 && (!legacy || version != 1 && version != 2) {
		return m, programError()
	}
	if version == 7 && (f["signals"] == nil || f["functions"] == nil) {
		return m, programError()
	}
	if version < 3 {
		if f["functions"] != nil || version == 1 && f["signals"] != nil || version == 2 && f["signals"] == nil {
			return m, programError()
		}
		// Metadata normalization does not rewrite the retained world AST/version.
		for _, key := range []string{"signals", "functions"} {
			if f[key] == nil {
				f[key] = json.RawMessage("[]")
			}
		}
	}
	for index, key := range []string{"variables", "rules", "functions", "signals"} {
		limit := []int{128, 128, 32, 32}[index]
		items, err := lifecycleArray(f[key], limit)
		if err != nil {
			return m, err
		}
		m.counts[index] = len(items)
		seen := map[string]bool{}
		for _, rawItem := range items {
			allowed, required := "", "id"
			if key == "variables" {
				allowed, required = "id name scope type initial owner options", "id name scope type"
			} else if key == "signals" {
				allowed, required = "name type", "name type"
			}
			item, err := Object(rawItem, allowed, required)
			if err != nil {
				return m, err
			}
			if key == "signals" {
				name, err := programString(item["name"], 80, true)
				kind, e := programString(item["type"], 16, true)
				if err != nil || e != nil || !slices.Contains([]string{"boolean", "number", "string"}, kind) || seen[name] {
					return m, programError()
				}
				seen[name], m.signals[name] = true, kind
				continue
			}
			id, err := registryID(item["id"])
			if err != nil || (key != "variables" && seen[id]) {
				return m, programError()
			}
			seen[id] = true
			if key == "rules" {
				var once *bool
				if json.Unmarshal(item["once"], &once) != nil || once == nil {
					return m, programError()
				}
				m.rules[id] = *once
			}
			if key != "variables" {
				continue
			}
			if _, err := programString(item["name"], 80, true); err != nil {
				return m, err
			}
			typeInfo, err := parseProgramValueType(item, version == 7)
			scope, scopeErr := programString(item["scope"], 16, true)
			if err != nil || scopeErr != nil || !slices.Contains([]string{"game", "level", "entity"}, scope) || (localNodes != nil && scope == "game") {
				return m, programError()
			}
			key := scope + ":" + id
			if scope == "entity" {
				owner, err := registryID(item["owner"])
				if err != nil || (localNodes != nil && !localNodes[owner]) {
					return m, programError()
				}
				typeInfo.owner, key = owner, "entity:"+owner+":"+id
			} else if _, hasOwner := item["owner"]; hasOwner {
				return m, programError()
			}
			if _, duplicate := m.variables[key]; duplicate || typeInfo.check(item["initial"]) != nil || (typeInfo.kind == "actor" && !bytes.Equal(bytes.TrimSpace(item["initial"]), []byte("null"))) {
				return m, programError()
			}
			m.variables[key] = typeInfo
		}
	}
	// Payload-free signals have no declaration; their identity must still be
	// present in an emit or signal subscription in this immutable program.
	var syntax any
	_ = json.Unmarshal(raw, &syntax)
	var signals func(any)
	signals = func(value any) {
		switch node := value.(type) {
		case []any:
			for _, item := range node {
				signals(item)
			}
		case map[string]any:
			if node["type"] == "emit" || node["type"] == "signal" {
				if name, ok := node["name"].(string); ok && m.signals[name] == "" {
					m.signals[name] = "none"
				}
			}
			if node["type"] == "spawnProgram" {
				if bindings, ok := node["bindings"].(map[string]any); ok {
					if aliases, ok := bindings["signals"].(map[string]any); ok {
						for _, target := range aliases {
							if name, ok := target.(string); ok && m.signals[name] == "" {
								m.signals[name] = "none"
							}
						}
					}
				}
			}
			for _, child := range node {
				signals(child)
			}
		}
	}
	signals(syntax)
	return m, nil
}

func parseRuntimeProgramLibrary(raw, prototypesRaw json.RawMessage, context *ActorRegistryContext) (*runtimeProgramLibrary, error) {
	f, err := Object(raw, "version logic projectFunctions programs uiActions", "version logic projectFunctions")
	if err != nil {
		return nil, err
	}
	version, err := registryInteger(f["version"], 1, CompiledBehaviorVersion)
	if err != nil {
		return nil, err
	}
	if version == 1 {
		if _, exists := f["programs"]; exists {
			return nil, programError()
		}
		return nil, validateCompiledBehavior(raw)
	}
	if version == 2 && f["uiActions"] != nil {
		return nil, programError()
	}
	if len(raw) > MaxLifecycleBytes {
		return nil, programError()
	}
	base, err := parseRuntimeLogicMetaMode(f["logic"], nil, version == CompiledBehaviorVersion)
	if err != nil {
		return nil, err
	}
	shared, err := lifecycleArray(f["projectFunctions"], 32)
	if err != nil || len(f["projectFunctions"]) > MaxProjectFunctionsBytes {
		return nil, programError()
	}
	_ = shared // Full function AST validation runs before child ready.
	programs, err := lifecycleArray(f["programs"], 64)
	if err != nil || len(f["programs"]) > MaxProgramLibraryBytes {
		return nil, programError()
	}
	library := &runtimeProgramLibrary{version: int(version), base: base, programs: map[string]*runtimeProgram{}, capabilities: map[string]map[string]bool{}, uiActions: map[string]bool{}}
	if version == CompiledBehaviorVersion {
		actions, err := Object(f["uiActions"], "version actionVersion entries", "version actionVersion entries")
		if err != nil {
			return nil, err
		}
		if _, err = registryInteger(actions["version"], 1, 1); err != nil {
			return nil, err
		}
		if _, err = registryInteger(actions["actionVersion"], 7, 7); err != nil {
			return nil, err
		}
		entries, err := lifecycleArray(actions["entries"], 512)
		if err != nil {
			return nil, err
		}
		for _, rawEntry := range entries {
			entry, err := Object(rawEntry, "screenId nodeId actions", "screenId nodeId actions")
			if err != nil {
				return nil, err
			}
			screen, err := registryID(entry["screenId"])
			node, e := registryID(entry["nodeId"])
			list, actionErr := lifecycleArray(entry["actions"], 16)
			key := screen + "/" + node
			if err != nil || e != nil || actionErr != nil || len(list) == 0 || library.uiActions[key] {
				return nil, programError()
			}
			for _, action := range list {
				if _, err := Object(action, "", "type"); err != nil {
					return nil, err
				}
			}
			library.uiActions[key] = true
		}
	}
	var prototypeList []struct {
		ID     string
		Object json.RawMessage
	}
	if json.Unmarshal(prototypesRaw, &prototypeList) != nil {
		return nil, programError()
	}
	prototypeObjects := map[string]map[string]json.RawMessage{}
	for _, item := range prototypeList {
		object, err := Object(item.Object, "", "type")
		if err != nil {
			return nil, err
		}
		prototypeObjects[item.ID] = object
		library.capabilities[item.ID] = programCapabilities(object)
	}
	for _, rawProgram := range programs {
		p, err := Object(rawProgram, "id nodes inputs logic", "id nodes inputs logic")
		if err != nil {
			return nil, err
		}
		id, err := registryID(p["id"])
		if err != nil || library.programs[id] != nil {
			return nil, programError()
		}
		program := &runtimeProgram{inputs: map[string]runtimeProgramInput{}}
		nodes, err := lifecycleArray(p["nodes"], 64)
		if err != nil || len(nodes) == 0 {
			return nil, programError()
		}
		locals := map[string]bool{}
		for index, rawNode := range nodes {
			n, err := Object(rawNode, "id prototypeId parentIndex portal", "id prototypeId")
			if err != nil {
				return nil, err
			}
			local, err := registryID(n["id"])
			prototype, e := registryID(n["prototypeId"])
			if err != nil || e != nil || locals[local] {
				return nil, programError()
			}
			if _, exists := context.catalog[prototype]; !exists {
				return nil, programError()
			}
			if _, hasPortal := prototypeObjects[prototype]["portal"]; hasPortal {
				return nil, programError()
			}
			parent := -1
			if index == 0 {
				if _, exists := n["parentIndex"]; exists {
					return nil, programError()
				}
			} else {
				value, err := registryInteger(n["parentIndex"], 0, uint64(len(nodes)-1))
				if err != nil || int(value) == index {
					return nil, programError()
				}
				parent = int(value)
			}
			portalInput := ""
			if rawPortal, exists := n["portal"]; exists {
				portal, err := Object(rawPortal, "levelId", "levelId")
				if err != nil {
					return nil, err
				}
				binding, err := programString(portal["levelId"], 72, true)
				portalInput = strings.TrimPrefix(binding, "binding:")
				object := prototypeObjects[prototype]
				kind, kindErr := programString(object["type"], 32, true)
				if err != nil || kindErr != nil || !strings.HasPrefix(binding, "binding:") || !ValidID(portalInput) || kind != "gate" {
					return nil, programError()
				}
			}
			locals[local] = true
			program.nodes = append(program.nodes, runtimeProgramNode{local, prototype, parent, portalInput})
		}
		for index := range nodes {
			seen, depth := map[int]bool{}, 0
			for node := index; node >= 0; node = program.nodes[node].parent {
				depth++
				if seen[node] || depth > ActorRegistryMaxDepth {
					return nil, programError()
				}
				seen[node] = true
			}
		}
		inputs, err := Object(p["inputs"], "actors variables signals portals", "actors variables signals portals")
		if err != nil {
			return nil, err
		}
		for _, kind := range []string{"actors", "variables", "signals", "portals"} {
			items, err := lifecycleArray(inputs[kind], 32)
			if err != nil {
				return nil, err
			}
			for _, rawInput := range items {
				allowed, required := "id name", "id name"
				switch kind {
				case "actors":
					allowed += " requires"
				case "variables":
					allowed += " type options"
					required += " type"
				case "signals":
					allowed += " type"
					required += " type"
				}
				input, err := Object(rawInput, allowed, required)
				if err != nil {
					return nil, err
				}
				inputID, err := registryID(input["id"])
				if err != nil {
					return nil, err
				}
				if _, duplicate := program.inputs[inputID]; duplicate || len(program.inputs) >= 32 {
					return nil, programError()
				}
				if _, err := programString(input["name"], 80, true); err != nil {
					return nil, err
				}
				declaration := runtimeProgramInput{kind: kind}
				if kind == "variables" {
					declaration.value, err = parseProgramValueType(input, true)
				} else if kind == "signals" {
					declaration.value.kind, err = programString(input["type"], 16, true)
					if !slices.Contains([]string{"none", "boolean", "number", "string"}, declaration.value.kind) {
						err = programError()
					}
				} else if kind == "actors" {
					if raw, exists := input["requires"]; exists {
						var requirements []string
						if json.Unmarshal(raw, &requirements) != nil || len(requirements) < 1 || len(requirements) > 6 {
							return nil, programError()
						}
						for _, name := range requirements {
							if !slices.Contains([]string{"body", "render", "collider", "trigger", "controller", "tween"}, name) || slices.Contains(declaration.requires, name) {
								return nil, programError()
							}
							declaration.requires = append(declaration.requires, name)
						}
					}
				}
				if err != nil {
					return nil, err
				}
				program.inputs[inputID] = declaration
			}
		}
		program.logic, err = parseRuntimeLogicMeta(p["logic"], locals)
		if err != nil {
			return nil, err
		}
		for _, node := range program.nodes {
			if node.portalInput != "" && program.inputs[node.portalInput].kind != "portals" {
				return nil, programError()
			}
		}
		library.programs[id] = program
	}
	return library, nil
}

func sameProgramJSON(a, b json.RawMessage) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

func validateRuntimeState(raw json.RawMessage, ids map[string]bool, registry *ActorRegistry, programs *runtimeProgramLibrary) error {
	if programs == nil {
		return validateStateMode(raw, ids, registry != nil)
	}
	_, err := programs.validateState(raw, registry)
	return err
}

func (library *runtimeProgramLibrary) validateState(raw json.RawMessage, registry *ActorRegistry) (runtimeInstances, error) {
	f, err := Object(raw, "variables once visible collision transforms instances", "variables once visible collision transforms instances")
	if err != nil {
		return nil, err
	}
	instances, err := lifecycleArray(f["instances"], ActorRegistryMaxActors)
	if err != nil || len(raw) > MaxFrameBytes {
		return nil, programError()
	}
	base := make(map[string]json.RawMessage, len(f)-1)
	for key, value := range f {
		if key != "instances" {
			base[key] = value
		}
	}
	baseJSON, _ := json.Marshal(base)
	if err := validateStateMode(baseJSON, registryIDs(registry), true); err != nil {
		return nil, err
	}
	if err := validateProgramVariables(f["variables"], library.base, registry, nil); err != nil {
		return nil, err
	}
	if err := validateProgramOnce(f["once"], library.base); err != nil {
		return nil, err
	}
	result := runtimeInstances{}
	fields := map[string]map[string]json.RawMessage{}
	counts := library.base.counts
	var lastGeneration uint64
	for _, rawInstance := range instances {
		i, err := Object(rawInstance, "programId root nodes bindings started variables once", "programId root nodes bindings started variables once")
		if err != nil {
			return nil, err
		}
		programID, err := registryID(i["programId"])
		program := library.programs[programID]
		root, e := ParseActorRef(i["root"])
		if err != nil || e != nil || program == nil || root == nil || !programRoot(root, registry) || programActor(registry, root) == nil {
			return nil, programError()
		}
		// Runtime subscriptions execute in creation order. Unlike the unordered
		// actor registry, reordering this list would change restored rule order.
		if root.Generation <= lastGeneration {
			return nil, programError()
		}
		lastGeneration = root.Generation
		if _, duplicate := result[root.ActorID]; duplicate {
			return nil, programError()
		}
		var started *bool
		if json.Unmarshal(i["started"], &started) != nil || started == nil {
			return nil, programError()
		}
		nodes, err := lifecycleArray(i["nodes"], 64)
		if err != nil || len(nodes) != len(program.nodes) {
			return nil, programError()
		}
		localLive := map[string]bool{}
		for index, rawNode := range nodes {
			n, err := Object(rawNode, "id ref", "id ref")
			if err != nil {
				return nil, err
			}
			local, err := registryID(n["id"])
			ref, e := ParseActorRef(n["ref"])
			expectedID := "rt_" + strconv.FormatUint(root.Generation, 36) + "_" + strconv.FormatInt(int64(index), 36)
			declaration := program.nodes[index]
			if err != nil || e != nil || local != declaration.id || ref == nil || ref.Session != root.Session || ref.LevelID != root.LevelID || ref.Generation != root.Generation || ref.ActorID != expectedID {
				return nil, programError()
			}
			if actor := programActor(registry, ref); actor != nil {
				localLive[local] = true
				if actor.PrototypeID != declaration.prototype || (index > 0 && actor.ParentID != "rt_"+strconv.FormatUint(root.Generation, 36)+"_"+strconv.FormatInt(int64(declaration.parent), 36)) {
					return nil, programError()
				}
			}
		}
		// A program generation cannot hide additional live raw-spawn nodes.
		for _, actor := range registry.actors {
			if actor.Generation == root.Generation {
				found := false
				for index := range program.nodes {
					if actor.ID == "rt_"+strconv.FormatUint(root.Generation, 36)+"_"+strconv.FormatInt(int64(index), 36) {
						found = true
						break
					}
				}
				if !found {
					return nil, programError()
				}
			}
		}
		if err := validateProgramVariables(i["variables"], program.logic, registry, localLive); err != nil {
			return nil, err
		}
		if err := validateProgramOnce(i["once"], program.logic); err != nil {
			return nil, err
		}
		for index, value := range program.logic.counts {
			counts[index] += value
			if counts[index] > []int{128, 128, 32, 32}[index] {
				return nil, programError()
			}
		}
		result[root.ActorID] = runtimeInstance{programID, *root, *started, append(json.RawMessage(nil), i["bindings"]...)}
		fields[root.ActorID] = i
	}
	for id, instance := range result {
		if err := library.validateBindings(fields[id]["bindings"], library.programs[instance.programID], registry, result); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func programRoot(ref *ActorRef, registry *ActorRegistry) bool {
	return ref != nil && ref.Session == registry.context.session && ref.LevelID == registry.context.levelID && ref.Generation > 0 && ref.Generation < registry.snapshot.NextGeneration && ref.ActorID == "rt_"+strconv.FormatUint(ref.Generation, 36)+"_0"
}

func programActor(registry *ActorRegistry, ref *ActorRef) *ActorRegistryActor {
	if !registry.Exists(ref) {
		return nil
	}
	actor := registry.actors[ref.ActorID]
	return &actor
}

func programCapabilities(object map[string]json.RawMessage) map[string]bool {
	var kind string
	_ = json.Unmarshal(object["type"], &kind)
	var components map[string]json.RawMessage
	_ = json.Unmarshal(object["components"], &components)
	result := map[string]bool{}
	for _, name := range []string{"render", "collider", "trigger", "controller"} {
		result[name] = len(components[name]) > 0 && string(components[name]) != "null"
	}
	result["body"] = kind == "player" || slices.Contains([]string{"tree", "rock", "lamp", "platform"}, kind) || result["controller"] || result["collider"]
	static := func(raw json.RawMessage) bool {
		if len(raw) == 0 {
			return true
		}
		var body struct{ Kind string }
		return json.Unmarshal(raw, &body) == nil && body.Kind == "static"
	}
	result["tween"] = slices.Contains([]string{"tree", "rock", "lamp", "platform", "gate", "entity"}, kind) && !result["controller"] && static(object["body"]) && static(components["collider"])
	return result
}

func validateProgramVariables(raw json.RawMessage, logic runtimeLogicMeta, registry *ActorRegistry, localLive map[string]bool) error {
	values, err := Object(raw, "", "")
	if err != nil || len(values) > 128 {
		return programError()
	}
	expected := 0
	for key, definition := range logic.variables {
		alive := definition.owner == "" || (localLive != nil && localLive[definition.owner]) || (localLive == nil && registry.actors[definition.owner].ID != "")
		if !alive {
			if _, exists := values[key]; exists {
				return programError()
			}
			continue
		}
		expected++
		if err := definition.check(values[key]); err != nil {
			return err
		}
	}
	if expected != len(values) {
		return programError()
	}
	return nil
}

func validateProgramOnce(raw json.RawMessage, logic runtimeLogicMeta) error {
	var ids []string
	if json.Unmarshal(raw, &ids) != nil || ids == nil || len(ids) > 128 {
		return programError()
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !logic.rules[id] || seen[id] {
			return programError()
		}
		seen[id] = true
	}
	return nil
}

func (library *runtimeProgramLibrary) validateBindings(raw json.RawMessage, program *runtimeProgram, registry *ActorRegistry, instances runtimeInstances) error {
	f, err := Object(raw, "actors variables signals portals", "actors variables signals portals")
	if err != nil {
		return err
	}
	for _, kind := range []string{"actors", "variables", "signals", "portals"} {
		values, err := Object(f[kind], "", "")
		if err != nil {
			return err
		}
		expected := 0
		for _, input := range program.inputs {
			if input.kind == kind {
				expected++
			}
		}
		if len(values) != expected {
			return programError()
		}
		for id, value := range values {
			input, exists := program.inputs[id]
			if !exists || input.kind != kind {
				return programError()
			}
			switch kind {
			case "actors":
				ref, err := ParseActorRef(value)
				if err != nil {
					return err
				}
				if actor := programActor(registry, ref); actor != nil {
					for _, requirement := range input.requires {
						if !library.capabilities[actor.PrototypeID][requirement] {
							return programError()
						}
					}
				}
			case "portals":
				p, err := Object(value, "levelId actorId", "levelId")
				if err != nil {
					return err
				}
				for _, rawID := range p {
					if _, err := registryID(rawID); err != nil {
						return err
					}
				}
			default:
				field := "key"
				if kind == "signals" {
					field = "name"
				}
				a, err := Object(value, "instance "+field, field)
				if err != nil {
					return err
				}
				owner, err := ParseActorRef(a["instance"])
				if err != nil {
					return err
				}
				maxLength := 160
				if kind == "signals" {
					maxLength = 80
				}
				key, err := programString(a[field], maxLength, true)
				if err != nil {
					return programError()
				}
				if kind == "variables" && !programVariableKey(key) {
					return programError()
				}
				logic := library.base
				if owner != nil {
					if !programRoot(owner, registry) || (kind == "variables" && strings.HasPrefix(key, "game:")) || (kind == "signals" && strings.HasPrefix(key, "binding:")) {
						return programError()
					}
					instance, exists := instances[owner.ActorID]
					if !exists {
						if programActor(registry, owner) != nil {
							return programError()
						}
						continue // Dead owner is an unreadable weak address.
					}
					logic = library.programs[instance.programID].logic
				}
				if kind == "variables" {
					actual, exists := logic.variables[key]
					if !exists || actual.kind != input.value.kind || !slices.Equal(actual.options, input.value.options) {
						return programError()
					}
				} else {
					actual := logic.signals[key]
					if actual != input.value.kind {
						return programError()
					}
				}
			}
		}
	}
	return nil
}

func programVariableKey(key string) bool {
	parts := strings.Split(key, ":")
	return len(parts) == 2 && slices.Contains([]string{"game", "level"}, parts[0]) && ValidID(parts[1]) || len(parts) == 3 && parts[0] == "entity" && ValidID(parts[1]) && ValidID(parts[2])
}

func validateProgramTransition(previous, next runtimeInstances, before, after *ActorRegistry) error {
	for id, instance := range previous {
		current, exists := next[id]
		if !exists {
			if programActor(after, &instance.root) != nil {
				return programError()
			}
			continue
		}
		if instance.root != current.root || instance.programID != current.programID || (instance.started && !current.started) || !sameProgramJSON(instance.bindings, current.bindings) {
			return programError()
		}
	}
	for id, instance := range next {
		if _, existed := previous[id]; !existed && instance.root.Generation < before.snapshot.NextGeneration {
			return programError()
		}
	}
	return nil
}
