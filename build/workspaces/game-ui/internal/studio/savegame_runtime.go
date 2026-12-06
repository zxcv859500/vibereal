package studioapp

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
)

var errSavegameRuntimeOriginsUnsupported = errors.New("체크포인트 출처는 private behavior envelope 2/3 컴파일 결과만 지원합니다.")

// This is a host-side preparation result, not a checkpoint or permission to
// play/restore file15 or UI13. None of its metadata crosses the engine wire.
type savegameRuntime struct {
	Project     GameProject
	ContentHash string
	LevelID     string
	Compiled    *compiledRuntimeLevel
	Origins     savegameRuntimeOrigins
}

// A compiled address is local to one level's catalog. IDs alone are ambiguous:
// world/project/program functions may share an ID, as may nodes across screens.
type savegameRuntimeAddress struct {
	LevelID     string `json:"levelId"`
	Container   string `json:"container"`
	ContainerID string `json:"containerId,omitempty"`
	Kind        string `json:"kind"`
	ID          string `json:"id"`
}

// Source identifies authored ownership, not a live instance or call context.
// Placement bodies refer to the effective remapped/overridden member, not an
// array position in the unmodified prefab. ID is a variable key or signal name
// for those kinds; it is deliberately not restricted to object ID syntax.
type savegameRuntimeSource struct {
	Scope       string `json:"scope"`
	LevelID     string `json:"levelId,omitempty"`
	PlacementID string `json:"placementId,omitempty"`
	PrefabID    string `json:"prefabId,omitempty"`
	ScreenID    string `json:"screenId,omitempty"`
	Kind        string `json:"kind"`
	ID          string `json:"id"`
}

type savegameRuntimeOrigin struct {
	Address savegameRuntimeAddress `json:"address"`
	Source  savegameRuntimeSource  `json:"source"`
}

// Each step selects a then/else array on one action in its enclosing block.
// There are no authored action UUIDs and no parsing of diagnostic path strings.
type savegameRuntimeBranch struct {
	ActionIndex int    `json:"actionIndex"`
	Branch      string `json:"branch"`
}

type savegameRuntimeBlock struct {
	Path   []savegameRuntimeBranch `json:"path"`
	Length int                     `json:"length"`
}

type savegameRuntimeBody struct {
	Address        savegameRuntimeAddress `json:"address"`
	Source         savegameRuntimeSource  `json:"source"`
	GrammarVersion int                    `json:"grammarVersion"`
	Blocks         []savegameRuntimeBlock `json:"blocks"`
}

// validPosition checks only a structural address in this emitted body. The VM
// advances its block cursor before executing an action; nextIndex == Length is
// the valid completed-block position. It does not restore waits/calls/tasks.
func (b savegameRuntimeBody) validPosition(path []savegameRuntimeBranch, nextIndex int) bool {
	for _, block := range b.Blocks {
		if slices.Equal(block.Path, path) {
			return nextIndex >= 0 && nextIndex <= block.Length
		}
	}
	return false
}

type savegameRuntimeOrigins struct {
	Version     int                     `json:"version"`
	ContentHash string                  `json:"contentHash"`
	LevelID     string                  `json:"levelId"`
	CatalogHash string                  `json:"catalogHash"`
	Entries     []savegameRuntimeOrigin `json:"entries"`
	Bodies      []savegameRuntimeBody   `json:"bodies"`
}

func (m savegameRuntimeOrigins) originFor(address savegameRuntimeAddress) (savegameRuntimeSource, bool) {
	for _, entry := range m.Entries {
		if entry.Address == address {
			return entry.Source, true
		}
	}
	return savegameRuntimeSource{}, false
}

// One source can have multiple addresses (for example, a seed actor and its
// prototype). Never assume source-to-compiled is a globally one-to-one map.
func (m savegameRuntimeOrigins) addressesFor(source savegameRuntimeSource) []savegameRuntimeAddress {
	addresses := []savegameRuntimeAddress{}
	for _, entry := range m.Entries {
		if entry.Source == source {
			addresses = append(addresses, entry.Address)
		}
	}
	return addresses
}

// matchesRuntime checks source/level and exact current host compiled output.
// current must be an unmodified compileSavegameRuntime result, not an untrusted
// save file. Compare entries/bodies too: matching catalog bytes alone do not
// authenticate ownership. This is not a signature or a runtime ABI check;
// persisted checkpoints will need separate validation.
func (m savegameRuntimeOrigins) matchesRuntime(current *savegameRuntime) bool {
	if current == nil || m.Version != 1 || m.ContentHash != current.ContentHash || m.LevelID != current.LevelID {
		return false
	}
	hash, err := savegameRuntimeCatalogHash(current.LevelID, current.Compiled)
	return err == nil && m.CatalogHash == hash && reflect.DeepEqual(m.Entries, current.Origins.Entries) && reflect.DeepEqual(m.Bodies, current.Origins.Bodies)
}

// The original document owns both fingerprint and compile input. Re-marshalling
// a promoted project here would lose the original schema part of its identity.
func compileSavegameRuntime(raw json.RawMessage, levelID string) (*savegameRuntime, error) {
	if len(raw) > maxGameFileBytes {
		return nil, errors.New("체크포인트 출처 입력은 전체 프로젝트 파일 32 MiB까지 지원합니다.")
	}
	owned := slices.Clone(raw)
	contentHash, err := savegameContentHash(owned)
	if err != nil {
		return nil, err
	}
	project, err := parseProject(owned)
	if err != nil {
		return nil, err
	}
	resolved, err := project.resolvePrefabLevel(levelID)
	if err != nil {
		return nil, err
	}
	return compileSavegameRuntimeFromResolved(project, contentHash, levelID, resolved)
}

func compileSavegameRuntimeFromResolved(project GameProject, contentHash, levelID string, resolved PrefabLevelView) (*savegameRuntime, error) {
	collector := savegameRuntimeOriginCollector{project: project, levelID: levelID,
		manifest: savegameRuntimeOrigins{Version: 1, ContentHash: contentHash, LevelID: levelID,
			Entries: []savegameRuntimeOrigin{}, Bodies: []savegameRuntimeBody{}}}
	compiled, err := project.compileRuntimeLevelWithResolved(levelID, resolved, &collector)
	if err != nil {
		return nil, err
	}
	var envelope struct{ Version int }
	if len(compiled.Behavior) == 0 {
		return nil, errSavegameRuntimeOriginsUnsupported
	}
	if err := json.Unmarshal(compiled.Behavior, &envelope); err != nil {
		return nil, err
	}
	if envelope.Version != 2 && envelope.Version != 3 {
		return nil, errSavegameRuntimeOriginsUnsupported
	}
	// The existing compiler's referencedAssets selection copies Asset values;
	// mesh buffers remain shared with its input. This opt-in bundle owns both
	// products, so separate those buffers without changing their encoded bytes.
	compiled.Scene.Assets = clonePrefabAssets(compiled.Scene.Assets)
	if err := collector.validate(); err != nil {
		return nil, err
	}
	collector.manifest.CatalogHash, err = savegameRuntimeCatalogHash(levelID, compiled)
	if err != nil {
		return nil, err
	}
	return &savegameRuntime{Project: project, ContentHash: contentHash, LevelID: levelID, Compiled: compiled, Origins: collector.manifest}, nil
}

// Hash the host artifacts before JS cloning/default insertion. Length framing
// preserves field boundaries; Behavior's bytes are used without re-encoding.
// The domain describes this encoding, not a promise of compiler/runtime ABI.
func savegameRuntimeCatalogHash(levelID string, compiled *compiledRuntimeLevel) (string, error) {
	if compiled == nil {
		return "", errors.New("체크포인트 출처에 컴파일 결과가 없습니다.")
	}
	digest := sha256.New()
	_, _ = digest.Write([]byte("ViberealSaveRuntimeCatalogV1\x00"))
	write := func(raw []byte) {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(raw)))
		_, _ = digest.Write(size[:])
		_, _ = digest.Write(raw)
	}
	write([]byte(levelID))
	for _, value := range []any{compiled.Scene, compiled.Prototypes, compiled.Shared} {
		raw, err := json.Marshal(value)
		if err != nil {
			return "", err
		}
		write(raw)
	}
	write(compiled.Behavior)
	return hex.EncodeToString(digest.Sum(nil)), nil
}

type savegameRuntimeOriginCollector struct {
	project  GameProject
	levelID  string
	view     PrefabLevelView
	manifest savegameRuntimeOrigins
}

func prefabRuntimeSource(prefab, kind, id string) savegameRuntimeSource {
	return savegameRuntimeSource{Scope: "prefab", PrefabID: prefab, Kind: kind, ID: id}
}

func (c *savegameRuntimeOriginCollector) add(container, containerID, kind, id string, source savegameRuntimeSource) savegameRuntimeAddress {
	address := savegameRuntimeAddress{LevelID: c.levelID, Container: container, ContainerID: containerID, Kind: kind, ID: id}
	c.manifest.Entries = append(c.manifest.Entries, savegameRuntimeOrigin{Address: address, Source: source})
	return address
}

// Only actual emitted declarations are collected. In particular, view.Signals
// also indexes implicit references; iterating that map would invent declarations.
func (c *savegameRuntimeOriginCollector) worldSource(kind, id string) (savegameRuntimeSource, error) {
	if kind == "rule" {
		if machineID, _, _, ok := parseStateMachineRuleID(id); ok {
			level := c.project.level(c.levelID)
			if level != nil && level.Scene.Logic != nil && slices.ContainsFunc(level.Scene.Logic.StateMachines, func(machine LogicStateMachine) bool { return machine.ID == machineID }) {
				return savegameRuntimeSource{Scope: "level", LevelID: c.levelID, Kind: "stateMachine", ID: machineID}, nil
			}
			for _, placement := range c.project.PrefabInstances {
				if placement.LevelID == c.levelID {
					for sourceID, effectiveID := range placement.IDs.StateMachines {
						if effectiveID == machineID {
							return savegameRuntimeSource{Scope: "placement", LevelID: c.levelID, PlacementID: placement.ID, PrefabID: placement.PrefabID, Kind: "stateMachine", ID: sourceID}, nil
						}
					}
				}
			}
		}
	}
	var origins map[string]PrefabOrigin
	switch kind {
	case "object":
		origins = c.view.Objects
	case "variable":
		origins = c.view.Variables
	case "signal":
		origins = c.view.Signals
	case "rule":
		origins = c.view.Rules
	case "function":
		origins = c.view.Functions
	}
	if origin, ok := origins[id]; ok {
		for _, placement := range c.project.PrefabInstances {
			if placement.ID == origin.InstanceID && placement.LevelID == c.levelID && origin.Kind == kind {
				return savegameRuntimeSource{Scope: "placement", LevelID: c.levelID, PlacementID: placement.ID,
					PrefabID: placement.PrefabID, Kind: kind, ID: origin.SourceID}, nil
			}
		}
		return savegameRuntimeSource{}, fmt.Errorf("해결된 %s %q의 작성 배치를 찾을 수 없습니다.", kind, id)
	}
	level := c.project.level(c.levelID)
	if level != nil && savegameRuntimeHasMember(level.Scene, kind, id) {
		return savegameRuntimeSource{Scope: "level", LevelID: c.levelID, Kind: kind, ID: id}, nil
	}
	return savegameRuntimeSource{}, fmt.Errorf("해결된 %s %q의 작성 출처를 찾을 수 없습니다.", kind, id)
}

func savegameRuntimeHasMember(scene Scene, kind, id string) bool {
	if kind == "object" {
		return slices.ContainsFunc(scene.Objects, func(o Object) bool { return o.ID == id })
	}
	if scene.Logic == nil {
		return false
	}
	switch kind {
	case "variable":
		return slices.ContainsFunc(scene.Logic.Variables, func(v LogicVariable) bool { return v.key() == id })
	case "signal":
		return slices.ContainsFunc(scene.Logic.Signals, func(s LogicSignal) bool { return s.Name == id })
	case "rule":
		return slices.ContainsFunc(scene.Logic.Rules, func(r LogicRule) bool { return r.ID == id })
	case "function":
		return slices.ContainsFunc(scene.Logic.Functions, func(f LogicFunction) bool { return f.ID == id })
	case "stateMachine":
		return slices.ContainsFunc(scene.Logic.StateMachines, func(machine LogicStateMachine) bool { return machine.ID == id })
	}
	return false
}

type savegameRuntimeEmittedBody struct {
	ID      string          `json:"id"`
	Actions json.RawMessage `json:"actions"`
}

func (c *savegameRuntimeOriginCollector) collectLogic(container, containerID, prefabID string, raw json.RawMessage) error {
	var logic struct {
		Version   int
		Variables []LogicVariable
		Signals   []LogicSignal
		Rules     []savegameRuntimeEmittedBody
		Functions []savegameRuntimeEmittedBody
	}
	if err := json.Unmarshal(raw, &logic); err != nil {
		return err
	}
	add := func(kind, id string) (savegameRuntimeAddress, savegameRuntimeSource, error) {
		source := prefabRuntimeSource(prefabID, kind, id)
		if container == "world" {
			var err error
			source, err = c.worldSource(kind, id)
			if err != nil {
				return savegameRuntimeAddress{}, savegameRuntimeSource{}, err
			}
		}
		return c.add(container, containerID, kind, id, source), source, nil
	}
	for _, variable := range logic.Variables {
		if _, _, err := add("variable", variable.key()); err != nil {
			return err
		}
	}
	for _, signal := range logic.Signals {
		if _, _, err := add("signal", signal.Name); err != nil {
			return err
		}
	}
	for _, group := range []struct {
		kind   string
		bodies []savegameRuntimeEmittedBody
	}{{"rule", logic.Rules}, {"function", logic.Functions}} {
		for _, body := range group.bodies {
			address, source, err := add(group.kind, body.ID)
			if err != nil {
				return err
			}
			if err := c.addBody(address, source, logic.Version, body.Actions); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *savegameRuntimeOriginCollector) collectShared(raw json.RawMessage) error {
	var functions []savegameRuntimeEmittedBody
	if err := json.Unmarshal(raw, &functions); err != nil {
		return err
	}
	for _, function := range functions {
		source := savegameRuntimeSource{Scope: "project", Kind: "function", ID: function.ID}
		address := c.add("project", "", "function", function.ID, source)
		// Lowered syntax is 7. At runtime a shared call still inherits the caller's
		// actionVersion and instance context; this metadata never substitutes them.
		if err := c.addBody(address, source, 7, function.Actions); err != nil {
			return err
		}
	}
	return nil
}

func (c *savegameRuntimeOriginCollector) addBody(address savegameRuntimeAddress, source savegameRuntimeSource, version int, raw json.RawMessage) error {
	body := savegameRuntimeBody{Address: address, Source: source, GrammarVersion: version, Blocks: []savegameRuntimeBlock{}}
	var visit func(json.RawMessage, []savegameRuntimeBranch) error
	visit = func(raw json.RawMessage, path []savegameRuntimeBranch) error {
		var actions []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &actions); err != nil {
			return err
		}
		body.Blocks = append(body.Blocks, savegameRuntimeBlock{Path: slices.Clone(path), Length: len(actions)})
		for i, action := range actions {
			for _, branch := range []string{"then", "else"} {
				if nested, ok := action[branch]; ok {
					next := append(slices.Clone(path), savegameRuntimeBranch{ActionIndex: i, Branch: branch})
					if err := visit(nested, next); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	if err := visit(raw, []savegameRuntimeBranch{}); err != nil {
		return err
	}
	c.manifest.Bodies = append(c.manifest.Bodies, body)
	return nil
}

func (c *savegameRuntimeOriginCollector) validate() error {
	seen := map[savegameRuntimeAddress]savegameRuntimeSource{}
	for _, entry := range c.manifest.Entries {
		if _, duplicate := seen[entry.Address]; duplicate {
			return fmt.Errorf("컴파일 출처 주소가 중복되었습니다: %+v", entry.Address)
		}
		seen[entry.Address] = entry.Source
	}
	bodies := map[savegameRuntimeAddress]bool{}
	for _, body := range c.manifest.Bodies {
		if source, ok := seen[body.Address]; !ok || source != body.Source || bodies[body.Address] {
			return fmt.Errorf("컴파일 행동 본문의 출처가 일치하지 않습니다: %+v", body.Address)
		}
		bodies[body.Address] = true
	}
	return nil
}
