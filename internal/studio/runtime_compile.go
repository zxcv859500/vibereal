package studioapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"vibereal.studio/editor/internal/enginewire"
	"vibereal.studio/editor/internal/gamerelease"
)

type compiledRuntimeLevel struct {
	ProjectVersion int
	Scene          Scene
	Behavior       json.RawMessage
	Prototypes     []runtimePrototype
	Shared         []LogicFunction
}
type compiledProgramNode struct {
	ID          string  `json:"id"`
	PrototypeID string  `json:"prototypeId"`
	ParentIndex *int    `json:"parentIndex,omitempty"`
	Portal      *Portal `json:"portal,omitempty"`
}
type compiledPrefabProgram struct {
	ID     string                `json:"id"`
	Nodes  []compiledProgramNode `json:"nodes"`
	Inputs PrefabInputs          `json:"inputs"`
	Logic  json.RawMessage       `json:"logic"`
}

type compiledUIActionEntry struct {
	ScreenID string          `json:"screenId"`
	NodeID   string          `json:"nodeId"`
	Actions  json.RawMessage `json:"actions"`
}

type runtimeUIActionRoot struct {
	ScreenID, ScreenName, NodeID, NodeName, Path string
	Actions                                      []LogicAction
}

// Visibility and enabled bindings may change during play. Every authored action
// in an applicable screen is a root, including currently hidden buttons.
func (p GameProject) runtimeUIActionRoots(levelID string) []runtimeUIActionRoot {
	var roots []runtimeUIActionRoot
	if p.UI == nil {
		return roots
	}
	for i, screen := range p.UI.Screens {
		if len(screen.Levels) != 0 && !slices.Contains(screen.Levels, levelID) {
			continue
		}
		for j, node := range screen.Nodes {
			if node.OnClick != nil && node.OnClick.Kind == "actions" {
				roots = append(roots, runtimeUIActionRoot{screen.ID, screen.Name, node.ID, node.Name,
					fmt.Sprintf("ui.screens[%d].nodes[%d].onClick.actions", i, j), node.OnClick.Actions})
			}
		}
	}
	return roots
}

func runtimeUIActionBlocks(roots []runtimeUIActionRoot) [][]LogicAction {
	blocks := make([][]LogicAction, len(roots))
	for i, root := range roots {
		blocks[i] = root.Actions
	}
	return blocks
}

func emptyRuntimeLogic() *GameplayLogic {
	return &GameplayLogic{Version: 7, Variables: []LogicVariable{}, Signals: []LogicSignal{}, Functions: []LogicFunction{}, Rules: []LogicRule{}}
}

// Lower only action positions. User strings, task names and IDs in expressions
// are not a search/replace surface, and the editable source is never mutated.
func lowerRuntimeLogic(logic *GameplayLogic, programs map[string]string) (json.RawMessage, error) {
	if logic == nil {
		logic = emptyRuntimeLogic()
	} else {
		logic = cloneLogic(logic)
		if logic.Version >= 9 {
			variables := make(map[string]LogicVariable, len(logic.Variables))
			for _, variable := range logic.Variables {
				variables[variable.key()] = variable
			}
			stateRules, err := compileStateMachineRules(logic.StateMachines, variables)
			if err != nil {
				return nil, err
			}
			if len(stateRules)+len(logic.Rules) > 128 {
				return nil, errors.New("상태 머신 전개 후 규칙은 128개까지입니다.")
			}
			logic.Rules = append(stateRules, logic.Rules...)
			logic.StateMachines = nil
		}
		logic.Version = 7
		if logic.Signals == nil {
			logic.Signals = []LogicSignal{}
		}
		if logic.Functions == nil {
			logic.Functions = []LogicFunction{}
		}
	}
	raw, err := json.Marshal(logic)
	if err != nil {
		return nil, err
	}
	var value map[string]any
	if err = json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	for _, key := range []string{"rules", "functions"} {
		for _, item := range value[key].([]any) {
			if err := lowerRuntimeActionValues(item.(map[string]any)["actions"].([]any), programs); err != nil {
				return nil, err
			}
		}
	}
	return json.Marshal(value)
}

func lowerRuntimeActionValues(block []any, programs map[string]string) error {
	for _, item := range block {
		a := item.(map[string]any)
		if a["type"] == "spawn" {
			id, _ := a["prefabId"].(string)
			program, ok := programs[id]
			if !ok {
				return fmt.Errorf("준비하지 않은 생성 프리팹 %q입니다.", id)
			}
			a["type"], a["programId"] = "spawnProgram", program
			delete(a, "prefabId")
		}
		for _, key := range []string{"then", "else"} {
			if child, ok := a[key].([]any); ok {
				if err := lowerRuntimeActionValues(child, programs); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func lowerRuntimeActions(actions []LogicAction, programs map[string]string) (json.RawMessage, error) {
	raw, err := json.Marshal(actions)
	if err != nil {
		return nil, err
	}
	var value []any
	if err = json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	if err = lowerRuntimeActionValues(value, programs); err != nil {
		return nil, err
	}
	return json.Marshal(value)
}

func lowerRuntimeFunctions(functions []LogicFunction, programs map[string]string) (json.RawMessage, error) {
	l := emptyRuntimeLogic()
	l.Functions = nonNilProjectFunctions(functions)
	raw, err := lowerRuntimeLogic(l, programs)
	if err != nil {
		return nil, err
	}
	var f map[string]json.RawMessage
	_ = json.Unmarshal(raw, &f)
	return f["functions"], nil
}

func (p GameProject) reachablePrograms(logic *GameplayLogic, uiActions ...[]LogicAction) (map[string]bool, error) {
	definitions := map[string]PrefabDefinition{}
	for _, d := range p.Prefabs {
		definitions[d.ID] = d
	}
	reached := map[string]bool{}
	var visit func(*GameplayLogic) error
	visit = func(l *GameplayLogic) error {
		if l == nil {
			return nil
		}
		return walkLogicActions(l, func(a LogicAction) error {
			if a.Type != "spawn" {
				return nil
			}
			d, ok := definitions[a.PrefabID]
			if !ok {
				return fmt.Errorf("생성 프리팹 %q를 찾을 수 없습니다.", a.PrefabID)
			}
			if reached[d.ID] {
				return nil
			}
			reached[d.ID] = true
			effective, err := p.expandedPrefabDefinition(d.ID)
			if err != nil {
				return fmt.Errorf("생성 프리팹 %s를 펼치지 못했습니다: %w", d.Name, err)
			}
			return visit(effective.Logic)
		})
	}
	if err := visit(logic); err != nil {
		return nil, err
	}
	if err := visit(&GameplayLogic{Functions: p.ProjectFunctions}); err != nil {
		return nil, err
	}
	for _, actions := range uiActions {
		if err := visit(&GameplayLogic{Rules: []LogicRule{{Actions: actions}}}); err != nil {
			return nil, err
		}
	}
	return reached, nil
}

func (p GameProject) compileRuntimeLevel(levelID string) (*compiledRuntimeLevel, error) {
	return p.compileRuntimeLevelWithOrigins(levelID, nil)
}

func stripRuntimeProjectAssetMetadata(assets []Asset) {
	for i := range assets {
		assets[i].BundleFolder = ""
	}
	clearAssetAuthoringMetadata(assets)
}

// The optional collector is host-only. It observes the same allocation and
// lowering steps; it never contributes fields to the engine payload.
func (p GameProject) compileRuntimeLevelWithOrigins(levelID string, origins *savegameRuntimeOriginCollector) (*compiledRuntimeLevel, error) {
	resolved, err := p.resolvePrefabLevel(levelID)
	if err != nil {
		return nil, err
	}
	return p.compileRuntimeLevelWithResolved(levelID, resolved, origins)
}

// compileRuntimeLevelWithResolved is the same compiler path with its prefab
// expansion supplied by a caller that already resolved the project once.
func (p GameProject) compileRuntimeLevelWithResolved(levelID string, resolved PrefabLevelView, origins *savegameRuntimeOriginCollector) (*compiledRuntimeLevel, error) {
	view := resolved.Scene
	if origins != nil {
		origins.view = resolved
	}
	result := &compiledRuntimeLevel{ProjectVersion: p.Version, Scene: view.forPlayback(), Shared: cloneFunctions(nonNilProjectFunctions(p.ProjectFunctions))}
	stripRuntimeProjectAssetMetadata(result.Scene.Assets)
	if p.Version < 12 {
		return result, nil
	}
	uiMode := p.Version >= gameUIProjectVersion && p.UI != nil
	if uiMode {
		if err := validateGameUI(p); err != nil {
			return nil, err
		}
	}
	// Behavior 1/2 cannot call functions or spawn. Preserve its non-halting
	// terminal-action semantics instead of silently upgrading it to internal 7.
	if !uiMode && (view.Logic == nil || view.Logic.Version < 3) {
		result.Shared = []LogicFunction{}
		return result, nil
	}
	uiRoots := p.runtimeUIActionRoots(levelID)
	reached, err := p.reachablePrograms(view.Logic, runtimeUIActionBlocks(uiRoots)...)
	if err != nil {
		return nil, err
	}
	programIDs := map[string]string{}
	for i, d := range p.Prefabs {
		if reached[d.ID] {
			programIDs[d.ID] = fmt.Sprintf("program_%d", i)
			if origins != nil {
				origins.add("catalog", "", "program", programIDs[d.ID], prefabRuntimeSource(d.ID, "prefab", d.ID))
			}
		}
	}
	result.Prototypes = make([]runtimePrototype, 0, len(view.Objects))
	appendPrototype := func(o Object) string {
		id := fmt.Sprintf("prototype_%d", len(result.Prototypes))
		result.Prototypes = append(result.Prototypes, runtimePrototype{ID: id, Object: clonePrefabObject(o)})
		return id
	}
	used := map[string]bool{}
	usedInLevel(used, view)
	usedInActionBlocks(used, runtimeUIActionBlocks(uiRoots)...)
	for _, o := range view.Objects {
		id := appendPrototype(o)
		if origins != nil {
			source, err := origins.worldSource("object", o.ID)
			if err != nil {
				return nil, err
			}
			origins.add("catalog", "", "prototype", id, source)
			origins.add("world", "", "actor", o.ID, source)
		}
	}
	programs := []compiledPrefabProgram{}
	for _, d := range p.Prefabs {
		if !reached[d.ID] {
			continue
		}
		effective, err := p.expandedPrefabDefinition(d.ID)
		if err != nil {
			return nil, fmt.Errorf("생성 프리팹 %s를 펼치지 못했습니다: %w", d.Name, err)
		}
		ordered := make([]Object, 0, len(effective.Objects))
		for _, o := range effective.Objects {
			if o.ID == effective.RootID {
				ordered = append(ordered, o)
			}
		}
		for _, o := range effective.Objects {
			if o.ID != effective.RootID {
				ordered = append(ordered, o)
			}
		}
		indices := map[string]int{}
		for i, o := range ordered {
			indices[o.ID] = i
		}
		nodes := make([]compiledProgramNode, 0, len(ordered))
		for i, o := range ordered {
			if o.AssetID != "" {
				used[o.AssetID] = true
			}
			node := compiledProgramNode{ID: o.ID, Portal: o.Portal}
			o = clonePrefabObject(o)
			o.Portal = nil
			node.PrototypeID = appendPrototype(o)
			if origins != nil {
				source := prefabRuntimeSource(d.ID, "object", o.ID)
				origins.add("catalog", "", "prototype", node.PrototypeID, source)
				origins.add("program", programIDs[d.ID], "node", o.ID, source)
			}
			if i > 0 {
				parent, ok := indices[o.ParentID]
				if !ok {
					return nil, errors.New("프리팹 생성 부모를 찾을 수 없습니다.")
				}
				node.ParentIndex = &parent
			}
			nodes = append(nodes, node)
		}
		logic, err := lowerRuntimeLogic(effective.Logic, programIDs)
		if err != nil {
			return nil, err
		}
		if origins != nil {
			if err := origins.collectLogic("program", programIDs[d.ID], d.ID, logic); err != nil {
				return nil, err
			}
		}
		programs = append(programs, compiledPrefabProgram{ID: programIDs[d.ID], Nodes: nodes, Inputs: effective.Inputs, Logic: logic})
	}
	var logic json.RawMessage
	if uiMode && (view.Logic == nil || view.Logic.Version < 3) {
		world := view.Logic
		if world == nil {
			world = &GameplayLogic{Version: 1, Variables: []LogicVariable{}, Rules: []LogicRule{}}
		}
		logic, err = json.Marshal(world)
	} else {
		logic, err = lowerRuntimeLogic(view.Logic, programIDs)
	}
	if err != nil {
		return nil, err
	}
	if origins != nil {
		if err := origins.collectLogic("world", "", "", logic); err != nil {
			return nil, err
		}
	}
	shared, err := lowerRuntimeFunctions(p.ProjectFunctions, programIDs)
	if err != nil {
		return nil, err
	}
	if origins != nil {
		if err := origins.collectShared(shared); err != nil {
			return nil, err
		}
	}
	programRaw, err := enginewire.PayloadJSON(programs)
	if err != nil {
		return nil, err
	}
	if len(programRaw) > enginewire.MaxProgramLibraryBytes {
		return nil, errors.New("생성 프로그램 원본은 정규화된 JSON 1 MiB까지입니다.")
	}
	envelope := fields{"version": 2, "logic": logic, "projectFunctions": shared, "programs": programs}
	if uiMode {
		entries := make([]compiledUIActionEntry, 0, len(uiRoots))
		for _, root := range uiRoots {
			actions, err := lowerRuntimeActions(root.Actions, programIDs)
			if err != nil {
				return nil, err
			}
			entries = append(entries, compiledUIActionEntry{root.ScreenID, root.NodeID, actions})
			if origins != nil {
				source := savegameRuntimeSource{Scope: "ui", Kind: "uiAction", ID: root.NodeID, ScreenID: root.ScreenID}
				address := origins.add("ui", root.ScreenID, "uiAction", root.NodeID, source)
				if err := origins.addBody(address, source, 7, actions); err != nil {
					return nil, err
				}
			}
		}
		envelope["version"] = 3
		envelope["uiActions"] = fields{"version": 1, "actionVersion": 7, "entries": entries}
	}
	result.Behavior, err = enginewire.PayloadJSON(envelope)
	if err != nil {
		return nil, err
	}
	if len(result.Behavior) > enginewire.MaxLifecycleBytes {
		return nil, errors.New("컴파일된 행동은 4 MiB까지입니다.")
	}
	prototypeRaw, err := enginewire.PayloadJSON(result.Prototypes)
	if err != nil {
		return nil, err
	}
	if len(prototypeRaw) > enginewire.MaxPrototypeBytes || len(result.Prototypes) > enginewire.ActorRegistryMaxPrototypes {
		return nil, errors.New("생성 원본은 4,352개·3 MiB까지입니다.")
	}
	result.Scene = view
	result.Scene.Logic = nil
	result.Scene.Assets = referencedAssets(p.Assets, used)
	stripRuntimeProjectAssetMetadata(result.Scene.Assets)
	result.Shared = []LogicFunction{}
	return result, nil
}

// Static placement is flattened in a deployment copy. Reached definitions and
// their assets remain authored so the player runs this same compiler.
func (p GameProject) nativeDeploymentProject() (GameProject, error) {
	if err := p.checkSavegameRuntime(); err != nil {
		return GameProject{}, err
	}
	resolved, _, err := p.resolvePrefabProject()
	if err != nil {
		return GameProject{}, err
	}
	// Deployment owns its authored UI copy; private action lowering never leaks
	// back into it, nor can a caller edit the source through the returned copy.
	resolved.UI = cloneGameUI(p.UI)
	resolved.PlayerSaveLocation = gamerelease.Effective(p.Release, p.Name).SaveLocation
	// Saved-file14 release settings stay out of the scene/core. The effective
	// title becomes the deployed project name; save location travels separately
	// in the runtime envelope. Keep the core version and authored source intact.
	resolved.Name = gamerelease.Effective(p.Release, p.Name).Title
	resolved.Release = nil
	// Original OBJ text is authoring-only; deployed players use validated meshes.
	resolved.AssetSources = nil
	used := map[string]bool{}
	reachable := map[string]bool{}
	for _, level := range resolved.Levels {
		usedInLevel(used, level.Scene)
		if p.Version >= 12 {
			set, err := p.reachablePrograms(level.Scene.Logic, runtimeUIActionBlocks(p.runtimeUIActionRoots(level.ID))...)
			if err != nil {
				return GameProject{}, err
			}
			for id := range set {
				reachable[id] = true
			}
		}
	}
	usedInGameUI(used, resolved.UI)
	if p.Version >= 12 {
		resolved.Prefabs = []PrefabDefinition{}
		resolved.PrefabInstances = []PrefabInstance{}
		resolved.PrefabRuleOrders = map[string][]PrefabRuleSlot{}
		// A dynamically spawned variant needs its authored parent chain in the
		// deployment copy so that it remains a valid inherited definition. Its
		// raw nested definition references must be kept as well, even though the
		// compiled program uses their expanded objects and logic.
		toRetain := make([]string, 0, len(reachable))
		for id := range reachable {
			toRetain = append(toRetain, id)
		}
		retained := map[string]bool{}
		for len(toRetain) > 0 {
			id := toRetain[0]
			toRetain = toRetain[1:]
			if retained[id] {
				continue
			}
			retained[id] = true
			definition := p.prefabDefinition(id)
			if definition == nil {
				return GameProject{}, fmt.Errorf("도달 가능한 프리팹 %s를 찾을 수 없습니다.", id)
			}
			reachable[id] = true
			if definition.VariantOf != "" {
				toRetain = append(toRetain, definition.VariantOf)
			}
			for _, nested := range definition.Nested {
				toRetain = append(toRetain, nested.PrefabID)
			}
		}
		for _, d := range p.Prefabs {
			if !reachable[d.ID] {
				continue
			}
			resolved.Prefabs = append(resolved.Prefabs, d)
			effective, err := p.expandedPrefabDefinition(d.ID)
			if err != nil {
				return GameProject{}, fmt.Errorf("생성 프리팹 %s를 펼치지 못했습니다: %w", d.Name, err)
			}
			usedInLevel(used, Scene{Logic: effective.Logic})
			for _, o := range effective.Objects {
				if o.AssetID != "" {
					used[o.AssetID] = true
				}
			}
		}
	}
	resolved.Assets = referencedAssets(p.Assets, used)
	if resolved.Version == gameProjectAudioAssetsVersion && !projectHasAudioAssets(resolved) {
		resolved.Version = gameProjectAssetBundleFoldersVersion
	}
	clearProjectAssetBundleFolders(&resolved)
	clearProjectAssetAuthoringMetadata(&resolved)
	if resolved.Version == gameProjectAssetTagsVersion || resolved.Version == gameProjectAssetProvenanceVersion {
		resolved.Version = gameProjectNavigationVersion
	}
	if err := resolved.validate(); err != nil {
		return GameProject{}, err
	}
	return resolved, nil
}
