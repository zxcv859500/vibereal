package studioapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"vibereal.studio/editor/internal/enginewire"
)

const (
	savegameBasisInputMaxBytes         = 32 << 20
	savegameBasisSignalNamesPerContext = 4096
	savegameBasisSignalNamesTotal      = 65536
)

// A selected-level projection for the pure JS helpers. This is not a runtime
// start payload, checkpoint, authenticated catalog or permission to play.
type savegameBasisInputs struct {
	Version      int                        `json:"version"`
	Identity     savegameIdentityBasisInput `json:"identity"`
	Declarations savegameBindingBasisInput  `json:"declarations"`
}

type savegameIdentityBasisInput struct {
	ContentHash string                       `json:"contentHash"`
	Levels      []savegameIdentityLevelInput `json:"levels"`
}

type savegameIdentityLevelInput struct {
	LevelID     string                           `json:"levelId"`
	CatalogHash string                           `json:"catalogHash"`
	Prototypes  []savegameIdentityPrototypeInput `json:"prototypes"`
	Seeds       []enginewire.ActorRegistrySeed   `json:"seeds"`
	Programs    []savegameIdentityProgramInput   `json:"programs"`
}

type savegameIdentityPrototypeInput struct {
	ID         string `json:"id"`
	Controller bool   `json:"controller"`
}

type savegameIdentityProgramInput struct {
	ID    string                      `json:"id"`
	Nodes []savegameIdentityNodeInput `json:"nodes"`
}

type savegameIdentityNodeInput struct {
	ID          string `json:"id"`
	PrototypeID string `json:"prototypeId"`
	ParentIndex *int   `json:"parentIndex,omitempty"`
}

type savegameBindingBasisInput struct {
	Version     int                         `json:"version"`
	ContentHash string                      `json:"contentHash"`
	Levels      []savegameBindingLevelInput `json:"levels"`
}

type savegameBindingLevelInput struct {
	LevelID     string                        `json:"levelId"`
	CatalogHash string                        `json:"catalogHash"`
	World       savegameBindingContextInput   `json:"world"`
	Programs    []savegameBindingProgramInput `json:"programs"`
}

type savegameBindingContextInput struct {
	Variables       []savegameVariableDeclarationInput `json:"variables"`
	Signals         []LogicSignal                      `json:"signals"`
	ImplicitSignals []string                           `json:"implicitSignals"`
}

type savegameBindingProgramInput struct {
	ID string `json:"id"`
	savegameBindingContextInput
	Inputs savegamePrivateInputs `json:"inputs"`
}

type savegameVariableDeclarationInput struct {
	ID         string               `json:"id"`
	Scope      string               `json:"scope"`
	Type       string               `json:"type"`
	TypeSchema *LogicTypeDescriptor `json:"typeSchema,omitempty"`
	Owner      string               `json:"owner,omitempty"`
	Options    []string             `json:"options,omitempty"`
}

type savegamePrivateInputs struct {
	Variables []savegameVariableInput `json:"variables"`
	Signals   []savegameSignalInput   `json:"signals"`
}

type savegameVariableInput struct {
	ID      string   `json:"id"`
	Type    string   `json:"type"`
	Options []string `json:"options,omitempty"`
}

type savegameSignalInput struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

// Lowered action unions differ from authoring LogicAction. Read their bodies as
// data for the small signal-name projection, never as another AST validator.
type savegameCompiledBasisEnvelope struct {
	Version          int                     `json:"version"`
	Logic            json.RawMessage         `json:"logic"`
	ProjectFunctions json.RawMessage         `json:"projectFunctions"`
	Programs         []compiledPrefabProgram `json:"programs"`
	UIActions        json.RawMessage         `json:"uiActions,omitempty"`
}

type savegameCompiledBasisLogic struct {
	Version   int             `json:"version"`
	Variables []LogicVariable `json:"variables"`
	Signals   []LogicSignal   `json:"signals,omitempty"`
	Rules     json.RawMessage `json:"rules"`
	Functions json.RawMessage `json:"functions,omitempty"`
}

func compileSavegameBasisInputs(raw json.RawMessage, levelID string) (*savegameBasisInputs, error) {
	prepared, err := compileSavegameRuntime(raw, levelID)
	if err != nil {
		return nil, err
	}
	return compileSavegameBasisInputsFromRuntime(prepared)
}

func compileSavegameBasisInputsFromRuntime(prepared *savegameRuntime) (*savegameBasisInputs, error) {
	if prepared == nil {
		return nil, errors.New("선택 레벨의 컴파일 기준 자료가 필요합니다.")
	}
	if prepared.LevelID == "" || !prepared.Origins.matchesRuntime(prepared) {
		return nil, errors.New("선택 레벨의 새 컴파일 출처가 일치하지 않습니다.")
	}
	compiled := prepared.Compiled
	var envelope savegameCompiledBasisEnvelope
	if err := decodeRequired(compiled.Behavior, &envelope, "version", "logic", "projectFunctions", "programs"); err != nil {
		return nil, err
	}
	if envelope.Version != 2 && envelope.Version != 3 {
		return nil, errSavegameRuntimeOriginsUnsupported
	}
	identity := savegameIdentityLevelInput{LevelID: prepared.LevelID, CatalogHash: prepared.Origins.CatalogHash,
		Prototypes: []savegameIdentityPrototypeInput{}, Seeds: []enginewire.ActorRegistrySeed{}, Programs: []savegameIdentityProgramInput{}}
	declarations := savegameBindingLevelInput{LevelID: prepared.LevelID, CatalogHash: prepared.Origins.CatalogHash, Programs: []savegameBindingProgramInput{}}
	if len(compiled.Prototypes) > enginewire.ActorRegistryMaxPrototypes || len(compiled.Scene.Objects) > enginewire.ActorRegistryMaxActors || len(envelope.Programs) > maxPrefabDefinitions {
		return nil, errors.New("출처 기준 자료의 원본/액터/프로그램 개수 한도를 초과했습니다.")
	}
	prototypes, seeds := map[string]bool{}, map[string]bool{}
	for _, prototype := range compiled.Prototypes {
		if !idPattern.MatchString(prototype.ID) || prototypes[prototype.ID] {
			return nil, errors.New("컴파일 prototype ID를 확인하세요.")
		}
		prototypes[prototype.ID] = true
		identity.Prototypes = append(identity.Prototypes, savegameIdentityPrototypeInput{prototype.ID, prototype.Object.controlled()})
	}
	for i, object := range compiled.Scene.Objects {
		id := fmt.Sprintf("prototype_%d", i)
		if i >= len(compiled.Prototypes) || compiled.Prototypes[i].ID != id || !reflect.DeepEqual(object, compiled.Prototypes[i].Object) || !idPattern.MatchString(object.ID) || seeds[object.ID] {
			return nil, errors.New("제작 액터와 compiler seed prototype prefix가 다릅니다.")
		}
		seeds[object.ID] = true
		identity.Seeds = append(identity.Seeds, enginewire.ActorRegistrySeed{ID: object.ID, PrototypeID: id, ParentID: object.ParentID, Active: true})
	}
	world, signalCount, err := projectSavegameBindingContext(envelope.Logic, seeds, nil)
	if err != nil {
		return nil, fmt.Errorf("레벨 %s world 선언: %w", prepared.LevelID, err)
	}
	declarations.World = world
	programIDs := map[string]bool{}
	for _, program := range envelope.Programs {
		if !idPattern.MatchString(program.ID) || programIDs[program.ID] || len(program.Nodes) == 0 || len(program.Nodes) > maxPrefabObjects {
			return nil, errors.New("컴파일 프로그램 ID/노드 개수를 확인하세요.")
		}
		programIDs[program.ID] = true
		projected := savegameIdentityProgramInput{ID: program.ID, Nodes: []savegameIdentityNodeInput{}}
		nodes := map[string]bool{}
		for i, node := range program.Nodes {
			if !idPattern.MatchString(node.ID) || nodes[node.ID] || !prototypes[node.PrototypeID] || (i == 0 && node.ParentIndex != nil) || (i > 0 && (node.ParentIndex == nil || *node.ParentIndex < 0 || *node.ParentIndex >= len(program.Nodes) || *node.ParentIndex == i)) {
				return nil, errors.New("컴파일 프로그램의 노드/원본/부모를 확인하세요.")
			}
			nodes[node.ID] = true
			next := savegameIdentityNodeInput{ID: node.ID, PrototypeID: node.PrototypeID}
			if node.ParentIndex != nil {
				parent := *node.ParentIndex
				next.ParentIndex = &parent
			}
			projected.Nodes = append(projected.Nodes, next)
		}
		inputs, err := projectSavegamePrivateInputs(program.Inputs)
		if err != nil {
			return nil, fmt.Errorf("프로그램 %s 입력: %w", program.ID, err)
		}
		context, count, err := projectSavegameBindingContext(program.Logic, nodes, &inputs)
		if err != nil {
			return nil, fmt.Errorf("프로그램 %s 선언: %w", program.ID, err)
		}
		signalCount += count
		if signalCount > savegameBasisSignalNamesTotal {
			return nil, errors.New("전체 유효 신호 이름 65,536개 한도를 초과했습니다.")
		}
		identity.Programs = append(identity.Programs, projected)
		declarations.Programs = append(declarations.Programs, savegameBindingProgramInput{ID: program.ID, savegameBindingContextInput: context, Inputs: inputs})
	}
	result := &savegameBasisInputs{Version: 1,
		Identity:     savegameIdentityBasisInput{ContentHash: prepared.ContentHash, Levels: []savegameIdentityLevelInput{identity}},
		Declarations: savegameBindingBasisInput{Version: 1, ContentHash: prepared.ContentHash, Levels: []savegameBindingLevelInput{declarations}}}
	for _, value := range []any{result.Identity, result.Declarations} {
		encoded, err := enginewire.PayloadJSON(value)
		if err != nil {
			return nil, err
		}
		if len(encoded) > savegameBasisInputMaxBytes {
			return nil, errors.New("identity/선언 기준 자료는 각각 compact JSON 32 MiB까지입니다.")
		}
	}
	return result, nil
}

// compileSavegameWorldBasisInputs builds source-derived identity and declaration
// bases for the ordered levels referenced by one whole-world checkpoint. The
// caller puts the active level first, followed by visited levels. This is input
// for a private candidate preparation path, not a save format or restore grant.
func compileSavegameWorldBasisInputs(raw json.RawMessage, levelIDs []string) (*savegameBasisInputs, error) {
	if len(levelIDs) == 0 || len(levelIDs) > 256 {
		return nil, errors.New("전체 세계 기준 자료는 1~256개 레벨이 필요합니다.")
	}
	if len(raw) > maxGameFileBytes {
		return nil, errors.New("체크포인트 출처 입력은 전체 프로젝트 파일 32 MiB까지 지원합니다.")
	}
	seen := make(map[string]bool, len(levelIDs))
	result := &savegameBasisInputs{
		Version:      1,
		Identity:     savegameIdentityBasisInput{Levels: make([]savegameIdentityLevelInput, 0, len(levelIDs))},
		Declarations: savegameBindingBasisInput{Version: 1, Levels: make([]savegameBindingLevelInput, 0, len(levelIDs))},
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
	_, resolved, err := project.resolvePrefabProject()
	if err != nil {
		return nil, err
	}
	for _, levelID := range levelIDs {
		if !enginewire.ValidID(levelID) || seen[levelID] {
			return nil, errors.New("전체 세계 기준 자료의 레벨 ID가 잘못되었거나 중복되었습니다.")
		}
		seen[levelID] = true
		view, exists := resolved[levelID]
		if !exists {
			return nil, fmt.Errorf("레벨 %s의 원본 기준 자료를 준비하지 못했습니다: 선택 레벨이 없습니다.", levelID)
		}
		// A level with no authored behavior still needs the empty, checkpointable
		// runtime envelope so its lifecycle and physics state can be restored.
		// This is an execution-only default; the hashed authored document stays
		// untouched and the HTML player installs the same empty logic at runtime.
		if project.UI == nil && view.Scene.Logic == nil && project.Version >= 12 {
			view.Scene.Logic = emptyRuntimeLogic()
		}
		prepared, err := compileSavegameRuntimeFromResolved(project, contentHash, levelID, view)
		if err != nil {
			return nil, fmt.Errorf("레벨 %s의 원본 기준 자료를 준비하지 못했습니다: %w", levelID, err)
		}
		basis, err := compileSavegameBasisInputsFromRuntime(prepared)
		if err != nil {
			return nil, fmt.Errorf("레벨 %s의 원본 기준 자료를 준비하지 못했습니다: %w", levelID, err)
		}
		if result.Identity.ContentHash == "" {
			result.Identity.ContentHash = basis.Identity.ContentHash
			result.Declarations.ContentHash = basis.Declarations.ContentHash
		} else if basis.Identity.ContentHash != result.Identity.ContentHash || basis.Declarations.ContentHash != result.Identity.ContentHash {
			return nil, errors.New("전체 세계 기준 자료의 원본 콘텐츠 지문이 일치하지 않습니다.")
		}
		if len(basis.Identity.Levels) != 1 || len(basis.Declarations.Levels) != 1 ||
			basis.Identity.Levels[0].LevelID != levelID || basis.Declarations.Levels[0].LevelID != levelID ||
			basis.Identity.Levels[0].CatalogHash != basis.Declarations.Levels[0].CatalogHash {
			return nil, errors.New("전체 세계 기준 자료의 identity/선언 레벨 대응이 다릅니다.")
		}
		result.Identity.Levels = append(result.Identity.Levels, basis.Identity.Levels[0])
		result.Declarations.Levels = append(result.Declarations.Levels, basis.Declarations.Levels[0])
	}
	for _, value := range []any{result.Identity, result.Declarations} {
		encoded, err := enginewire.PayloadJSON(value)
		if err != nil {
			return nil, err
		}
		if len(encoded) > savegameBasisInputMaxBytes {
			return nil, errors.New("전체 identity/선언 기준 자료는 각각 compact JSON 32 MiB까지입니다.")
		}
	}
	return result, nil
}

// JS String.trim's whitespace set differs from Go TrimSpace (notably FEFF).
// Validate the projected text without changing its spelling or normalization.
func savegameBasisText(value string, max int) bool {
	const jsSpace = "\t\n\v\f\r \u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff"
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= max && strings.Trim(value, jsSpace) != ""
}

func savegameBasisOptions(kind string, options []string) ([]string, error) {
	if len(options) == 0 {
		return nil, nil
	}
	if kind != "string" || len(options) > 32 {
		return nil, errors.New("문자열 선택지 타입/개수를 확인하세요.")
	}
	seen := map[string]bool{}
	for _, option := range options {
		if !savegameBasisText(option, 160) || seen[option] {
			return nil, errors.New("문자열 선택지의 Unicode/길이/중복을 확인하세요.")
		}
		seen[option] = true
	}
	return slices.Clone(options), nil
}

func projectSavegamePrivateInputs(source PrefabInputs) (savegamePrivateInputs, error) {
	result := savegamePrivateInputs{Variables: []savegameVariableInput{}, Signals: []savegameSignalInput{}}
	if len(source.Variables)+len(source.Signals) > maxPrefabInputs {
		return result, errors.New("변수/신호 입력은 합계 32개까지입니다.")
	}
	ids := map[string]bool{}
	for _, input := range source.Variables {
		if !idPattern.MatchString(input.ID) || ids[input.ID] || !slices.Contains([]string{"boolean", "number", "string", "actor"}, input.Type) {
			return result, errors.New("변수 입력 ID/타입을 확인하세요.")
		}
		ids[input.ID] = true
		options, err := savegameBasisOptions(input.Type, input.Options)
		if err != nil {
			return result, err
		}
		result.Variables = append(result.Variables, savegameVariableInput{input.ID, input.Type, options})
	}
	for _, input := range source.Signals {
		if !idPattern.MatchString(input.ID) || ids[input.ID] || !slices.Contains([]string{"none", "boolean", "number", "string"}, input.Type) {
			return result, errors.New("신호 입력 ID/타입을 확인하세요.")
		}
		ids[input.ID] = true
		result.Signals = append(result.Signals, savegameSignalInput{input.ID, input.Type})
	}
	return result, nil
}

func projectSavegameBindingContext(raw json.RawMessage, owners map[string]bool, inputs *savegamePrivateInputs) (savegameBindingContextInput, int, error) {
	result := savegameBindingContextInput{Variables: []savegameVariableDeclarationInput{}, Signals: []LogicSignal{}, ImplicitSignals: []string{}}
	var source savegameCompiledBasisLogic
	if err := decodeRequired(raw, &source, "version", "variables", "rules"); err != nil {
		return result, 0, err
	}
	if len(source.Variables) > 128 || len(source.Signals) > 32 {
		return result, 0, errors.New("변수/명시 신호 선언 개수 한도를 초과했습니다.")
	}
	keys := map[string]bool{}
	for _, variable := range source.Variables {
		if !idPattern.MatchString(variable.ID) || !slices.Contains([]string{"game", "level", "entity"}, variable.Scope) || !(slices.Contains([]string{"boolean", "number", "string", "actor"}, variable.Type) || logicCompositeType(variable.Type) && variable.TypeSchema != nil && variable.TypeSchema.Root.Kind == variable.Type) || inputs != nil && variable.Scope == "game" || variable.Scope == "entity" && !owners[variable.Owner] {
			return result, 0, errors.New("변수 선언 ID/범위/타입/소유자를 확인하세요.")
		}
		if variable.TypeSchema != nil {
			if !logicCompositeType(variable.Type) || variable.TypeSchema.Root.Kind != variable.Type {
				return result, 0, errors.New("복합 변수 typeSchema를 확인하세요.")
			}
			if err := variable.TypeSchema.Validate(); err != nil {
				return result, 0, err
			}
		} else if logicCompositeType(variable.Type) {
			return result, 0, errors.New("복합 변수에는 typeSchema가 필요합니다.")
		}
		if keys[variable.key()] {
			return result, 0, errors.New("변수 선언 키가 중복되었습니다.")
		}
		keys[variable.key()] = true
		options, err := savegameBasisOptions(variable.Type, variable.Options)
		if err != nil {
			return result, 0, err
		}
		result.Variables = append(result.Variables, savegameVariableDeclarationInput{variable.ID, variable.Scope, variable.Type, variable.TypeSchema, variable.Owner, options})
	}
	effective := map[string]bool{}
	for _, signal := range source.Signals {
		if !savegameBasisText(signal.Name, 80) || !slices.Contains([]string{"boolean", "number", "string"}, signal.Type) || effective[signal.Name] || inputs != nil && strings.HasPrefix(signal.Name, "binding:") {
			return result, 0, errors.New("신호 선언 이름/타입/중복을 확인하세요.")
		}
		effective[signal.Name] = true
		result.Signals = append(result.Signals, signal)
	}
	names, err := savegameImplicitSignalNames(source.Rules, source.Functions)
	if err != nil {
		return result, 0, err
	}
	aliases := map[string]bool{}
	if inputs != nil {
		for _, input := range inputs.Signals {
			aliases["binding:"+input.ID] = true
		}
	}
	for _, name := range names {
		if inputs != nil && strings.HasPrefix(name, "binding:") {
			if !aliases[name] {
				return result, 0, errors.New("선언하지 않은 프로그램 신호 입력 별칭입니다.")
			}
		} else {
			effective[name] = true
		}
	}
	if len(effective) > savegameBasisSignalNamesPerContext {
		return result, 0, errors.New("문맥별 유효 신호 이름 4,096개 한도를 초과했습니다.")
	}
	result.ImplicitSignals = names
	return result, len(effective), nil
}

// This deliberately scans only this logic's rules/functions, matching
// behavior.signalNames. Shared functions, UI bodies and initial values are not
// local declarations. Sorting a set makes map-valued bindings deterministic.
func savegameImplicitSignalNames(roots ...json.RawMessage) ([]string, error) {
	names := map[string]bool{}
	add := func(value any) error {
		name, ok := value.(string)
		if !ok || !savegameBasisText(name, 80) {
			return errors.New("암시적 신호 이름의 Unicode/길이를 확인하세요.")
		}
		names[name] = true
		if len(names) > savegameBasisSignalNamesPerContext+maxPrefabInputs {
			return errors.New("암시적 신호/입력 별칭 개수 한도를 초과했습니다.")
		}
		return nil
	}
	var visit func(any, int) error
	visit = func(value any, depth int) error {
		if depth > 64 {
			return errors.New("컴파일된 신호 투영의 JSON 깊이는 64까지입니다.")
		}
		switch node := value.(type) {
		case []any:
			for _, child := range node {
				if err := visit(child, depth+1); err != nil {
					return err
				}
			}
		case map[string]any:
			if node["type"] == "emit" {
				if err := add(node["name"]); err != nil {
					return err
				}
			}
			if node["type"] == "spawnProgram" {
				if bindings, ok := node["bindings"].(map[string]any); ok {
					if signals, ok := bindings["signals"].(map[string]any); ok {
						for _, name := range signals {
							if err := add(name); err != nil {
								return err
							}
						}
					}
				}
			}
			if event, ok := node["event"].(map[string]any); ok && event["type"] == "signal" {
				if err := add(event["name"]); err != nil {
					return err
				}
			}
			for _, child := range node {
				if err := visit(child, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, raw := range roots {
		if len(raw) == 0 {
			continue
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		var root any
		if err := decoder.Decode(&root); err != nil {
			return nil, err
		}
		if _, ok := root.([]any); !ok {
			return nil, errors.New("컴파일된 규칙/함수 배열이 필요합니다.")
		}
		if err := visit(root, 0); err != nil {
			return nil, err
		}
	}
	result := make([]string, 0, len(names))
	for name := range names {
		result = append(result, name)
	}
	sort.Strings(result)
	return result, nil
}
