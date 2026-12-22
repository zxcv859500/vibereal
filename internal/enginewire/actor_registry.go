package enginewire

// The actor registry is a separately validated lifecycle value. It is not yet
// connected to Start/Frame or any existing protocol/version negotiation.
import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	ActorRegistryMaxSafeInteger uint64 = 1<<53 - 1
	ActorRegistryMaxActors             = 256
	ActorRegistryMaxDepth              = 32 // Root counts as depth one.
	ActorRegistryMaxPrototypes         = 4352
)

// ActorRef is a weak value. A well-formed reference can be foreign or dead;
// parsing it never asserts liveness. A JSON null reference is represented by nil.
type ActorRef struct {
	Session    string `json:"session"`
	LevelID    string `json:"levelId"`
	ActorID    string `json:"actorId"`
	Generation uint64 `json:"generation"`
}

// ActorRegistrySeed records immutable authored identity, before generation zero
// is added. Active is the initial local activity, not effective parent activity.
type ActorRegistrySeed struct {
	ID          string `json:"id"`
	PrototypeID string `json:"prototypeId"`
	ParentID    string `json:"parentId,omitempty"`
	Active      bool   `json:"active"`
}

type ActorRegistryActor struct {
	ID          string `json:"id"`
	Generation  uint64 `json:"generation"`
	PrototypeID string `json:"prototypeId"`
	ParentID    string `json:"parentId,omitempty"`
	Active      bool   `json:"active"`
}

// ActorRegistrySnapshot is complete, so intermediate snapshots may be dropped.
// Actors includes renderless actors and can be an empty (non-null) JSON array.
type ActorRegistrySnapshot struct {
	Session        string               `json:"session"`
	LevelID        string               `json:"levelId"`
	Revision       uint64               `json:"revision"`
	NextGeneration uint64               `json:"nextGeneration"`
	Actors         []ActorRegistryActor `json:"actors"`
}

// ActorRegistryContext owns copies of the authored seed and prototype catalog.
// Catalog values state only whether the prototype has a controller. False also
// covers a renderless trigger/logic actor; rendering is not a registry condition.
type ActorRegistryContext struct {
	session               string
	levelID               string
	seed                  map[string]ActorRegistrySeed
	catalog               map[string]bool
	componentCapabilities map[string]actorComponentCapabilities
}

type actorComponentCapabilities struct {
	render     bool
	body       bool
	controller bool
}

// ActorRegistry can only be constructed by validation. Its accessors return
// copies, so consumers cannot mutate the identity used by transition checks.
type ActorRegistry struct {
	context   *ActorRegistryContext
	snapshot  ActorRegistrySnapshot
	actors    map[string]ActorRegistryActor
	effective map[string]bool
}

func registryError(message string) error {
	return errors.New("실행 액터 목록: " + message)
}

// Wire integers deliberately follow the existing Go JSON integer policy:
// decimal/exponent spellings are rejected. JS object callers use safe integers
// and JSON.stringify produces the corresponding canonical wire representation.
func registryInteger(raw json.RawMessage, min, max uint64) (uint64, error) {
	var value uint64
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, &value) != nil || value < min || value > max {
		return 0, registryError("안전한 정수 범위를 확인하세요.")
	}
	return value, nil
}

func registryID(raw json.RawMessage) (string, error) {
	var value string
	if json.Unmarshal(raw, &value) != nil || !ValidID(value) {
		return "", registryError("ID는 ASCII 영문·숫자·밑줄·하이픈 1~64자여야 합니다.")
	}
	return value, nil
}

func registryBool(raw json.RawMessage) (bool, error) {
	switch string(bytes.TrimSpace(raw)) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, registryError("활성/컨트롤러 값은 참 또는 거짓이어야 합니다.")
	}
}

func registryDocument(raw json.RawMessage) error {
	if len(raw) > MaxFrameBytes || !utf8.Valid(raw) {
		return registryError("JSON 크기 또는 UTF-8을 확인하세요.")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := consume(d, 0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return registryError("JSON 문서 하나만 허용합니다.")
	}
	return nil
}

func registryObject(raw json.RawMessage, allowed, required string) (map[string]json.RawMessage, error) {
	if len(raw) > MaxFrameBytes {
		return nil, registryError("JSON 크기 한도를 넘었습니다.")
	}
	return Object(raw, allowed, required)
}

func ParseActorRef(raw json.RawMessage) (*ActorRef, error) {
	if len(raw) > MaxFrameBytes {
		return nil, registryError("JSON 크기 한도를 넘었습니다.")
	}
	// JSON whitespace is only SP, HT, LF and CR, not Unicode whitespace.
	if bytes.Equal(bytes.Trim(raw, " \t\r\n"), []byte("null")) {
		return nil, nil
	}
	f, err := registryObject(raw, "session levelId actorId generation", "session levelId actorId generation")
	if err != nil {
		return nil, err
	}
	var ref ActorRef
	if ref.Session, err = registryID(f["session"]); err != nil {
		return nil, err
	}
	if ref.LevelID, err = registryID(f["levelId"]); err != nil {
		return nil, err
	}
	if ref.ActorID, err = registryID(f["actorId"]); err != nil {
		return nil, err
	}
	if ref.Generation, err = registryInteger(f["generation"], 0, ActorRegistryMaxSafeInteger); err != nil {
		return nil, err
	}
	return &ref, nil
}

func ParseActorPrototypeCatalog(raw json.RawMessage) (map[string]bool, error) {
	entries, err := registryArray(raw, ActorRegistryMaxPrototypes)
	if err != nil {
		return nil, err
	}
	catalog := make(map[string]bool, len(entries))
	for _, entry := range entries {
		fields, err := registryObject(entry, "id controller", "id controller")
		if err != nil {
			return nil, err
		}
		key, err := registryID(fields["id"])
		if err != nil {
			return nil, err
		}
		if _, duplicate := catalog[key]; duplicate {
			return nil, registryError("원본 ID가 중복됐습니다.")
		}
		controller, err := registryBool(fields["controller"])
		if err != nil {
			return nil, fmt.Errorf("원본 %s: %w", key, err)
		}
		catalog[key] = controller
	}
	return catalog, nil
}

func registryArray(raw json.RawMessage, max int) ([]json.RawMessage, error) {
	if err := registryDocument(raw); err != nil {
		return nil, err
	}
	var values []json.RawMessage
	if json.Unmarshal(raw, &values) != nil || values == nil || len(values) > max {
		return nil, registryError(fmt.Sprintf("배열은 null이 아닌 0~%d개 목록이어야 합니다.", max))
	}
	return values, nil
}

func registrySeedFields(raw json.RawMessage, dynamic bool) (ActorRegistryActor, error) {
	var actor ActorRegistryActor
	allowed, required := "id prototypeId parentId active", "id prototypeId active"
	if dynamic {
		allowed += " generation"
		required += " generation"
	}
	f, err := registryObject(raw, allowed, required)
	if err != nil {
		return actor, err
	}
	if actor.ID, err = registryID(f["id"]); err != nil {
		return actor, err
	}
	if actor.PrototypeID, err = registryID(f["prototypeId"]); err != nil {
		return actor, err
	}
	if parent, exists := f["parentId"]; exists {
		if actor.ParentID, err = registryID(parent); err != nil {
			return actor, err
		}
	}
	if actor.Active, err = registryBool(f["active"]); err != nil {
		return actor, err
	}
	if dynamic {
		actor.Generation, err = registryInteger(f["generation"], 0, ActorRegistryMaxSafeInteger-1)
	}
	return actor, err
}

func ParseActorRegistrySeed(raw json.RawMessage) ([]ActorRegistrySeed, error) {
	entries, err := registryArray(raw, ActorRegistryMaxActors)
	if err != nil {
		return nil, err
	}
	seed := make([]ActorRegistrySeed, 0, len(entries))
	seen := make(map[string]bool)
	for _, entry := range entries {
		actor, err := registrySeedFields(entry, false)
		if err != nil {
			return nil, err
		}
		if seen[actor.ID] {
			return nil, registryError("작성 액터 ID가 중복됐습니다.")
		}
		seen[actor.ID] = true
		seed = append(seed, ActorRegistrySeed{actor.ID, actor.PrototypeID, actor.ParentID, actor.Active})
	}
	return seed, nil
}

func NewActorRegistryContext(session, levelID string, seed []ActorRegistrySeed, catalog map[string]bool) (*ActorRegistryContext, error) {
	if !ValidID(session) || !ValidID(levelID) || len(seed) > ActorRegistryMaxActors || len(catalog) > ActorRegistryMaxPrototypes {
		return nil, registryError("세션·레벨 또는 작성 목록 한도를 확인하세요.")
	}
	context := &ActorRegistryContext{session: session, levelID: levelID, seed: make(map[string]ActorRegistrySeed, len(seed)), catalog: maps.Clone(catalog)}
	for key := range catalog {
		if !ValidID(key) {
			return nil, registryError("원본 ID가 잘못되었습니다.")
		}
	}
	actors := make([]ActorRegistryActor, 0, len(seed))
	for _, entry := range seed {
		if _, found := context.seed[entry.ID]; found {
			return nil, registryError("작성 액터 ID가 중복됐습니다.")
		}
		context.seed[entry.ID] = entry
		actors = append(actors, ActorRegistryActor{entry.ID, 0, entry.PrototypeID, entry.ParentID, entry.Active})
	}
	// Seed structure and initially effective controller count obey exactly the
	// same graph rules as runtime snapshots; generation zero is added here only.
	if _, err := validateActorRegistry(ActorRegistrySnapshot{session, levelID, 0, 1, actors}, context); err != nil {
		return nil, err
	}
	return context, nil
}

// ParseActorRegistryContext accepts the same explicit configuration shape as the
// JS registry. Its catalog wire array becomes an owned lookup map internally.
func ParseActorRegistryContext(raw json.RawMessage) (*ActorRegistryContext, error) {
	f, err := registryObject(raw, "session levelId catalog actors projectVersion", "session levelId catalog actors")
	if err != nil {
		return nil, err
	}
	if version, ok := f["projectVersion"]; ok {
		if _, err := registryInteger(version, 1, MaxAuthoringProjectVersion); err != nil {
			return nil, err
		}
	}
	session, err := registryID(f["session"])
	if err != nil {
		return nil, err
	}
	level, err := registryID(f["levelId"])
	if err != nil {
		return nil, err
	}
	catalog, err := ParseActorPrototypeCatalog(f["catalog"])
	if err != nil {
		return nil, err
	}
	seed, err := ParseActorRegistrySeed(f["actors"])
	if err != nil {
		return nil, err
	}
	return NewActorRegistryContext(session, level, seed, catalog)
}

func (c *ActorRegistryContext) Session() string          { return c.session }
func (c *ActorRegistryContext) LevelID() string          { return c.levelID }
func (c *ActorRegistryContext) Catalog() map[string]bool { return maps.Clone(c.catalog) }
func (c *ActorRegistryContext) Seed() []ActorRegistrySeed {
	result := make([]ActorRegistrySeed, 0, len(c.seed))
	for _, entry := range c.seed {
		result = append(result, entry)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

func ParseActorRegistrySnapshot(raw json.RawMessage, context *ActorRegistryContext) (*ActorRegistry, error) {
	f, err := registryObject(raw, "session levelId revision nextGeneration actors", "session levelId revision nextGeneration actors")
	if err != nil {
		return nil, err
	}
	var snapshot ActorRegistrySnapshot
	if snapshot.Session, err = registryID(f["session"]); err != nil {
		return nil, err
	}
	if snapshot.LevelID, err = registryID(f["levelId"]); err != nil {
		return nil, err
	}
	if snapshot.Revision, err = registryInteger(f["revision"], 0, ActorRegistryMaxSafeInteger); err != nil {
		return nil, err
	}
	if snapshot.NextGeneration, err = registryInteger(f["nextGeneration"], 1, ActorRegistryMaxSafeInteger); err != nil {
		return nil, err
	}
	entries, err := registryArray(f["actors"], ActorRegistryMaxActors)
	if err != nil {
		return nil, err
	}
	snapshot.Actors = make([]ActorRegistryActor, 0, len(entries))
	for _, entry := range entries {
		actor, err := registrySeedFields(entry, true)
		if err != nil {
			return nil, err
		}
		snapshot.Actors = append(snapshot.Actors, actor)
	}
	return validateActorRegistry(snapshot, context)
}

func registryDynamicID(id string, generation uint64) bool {
	parts := strings.Split(id, "_")
	if len(parts) != 3 || parts[0] != "rt" || parts[1] != strconv.FormatUint(generation, 36) {
		return false
	}
	ordinal, err := strconv.ParseUint(parts[2], 36, 64)
	return err == nil && ordinal < ActorRegistryMaxActors && parts[2] == strconv.FormatUint(ordinal, 36)
}

func validateActorRegistry(snapshot ActorRegistrySnapshot, context *ActorRegistryContext) (*ActorRegistry, error) {
	if context == nil || snapshot.Session != context.session || snapshot.LevelID != context.levelID {
		return nil, registryError("세션 또는 레벨 문맥이 다릅니다.")
	}
	if snapshot.Revision > ActorRegistryMaxSafeInteger || snapshot.NextGeneration == 0 || snapshot.NextGeneration > ActorRegistryMaxSafeInteger || len(snapshot.Actors) > ActorRegistryMaxActors {
		return nil, registryError("실행 목록의 순서·생성 번호·개수 한도를 확인하세요.")
	}
	registry := &ActorRegistry{context: context, snapshot: snapshot, actors: make(map[string]ActorRegistryActor), effective: make(map[string]bool)}
	registry.snapshot.Actors = append([]ActorRegistryActor{}, snapshot.Actors...)
	for _, actor := range snapshot.Actors {
		if !ValidID(actor.ID) || !ValidID(actor.PrototypeID) || (actor.ParentID != "" && !ValidID(actor.ParentID)) || actor.Generation >= snapshot.NextGeneration {
			return nil, registryError("액터 ID·부모·생성 번호를 확인하세요.")
		}
		if _, exists := registry.actors[actor.ID]; exists {
			return nil, registryError("액터 ID가 중복됐습니다.")
		}
		if _, known := context.catalog[actor.PrototypeID]; !known {
			return nil, registryError("알 수 없는 액터 원본입니다.")
		}
		seed, authoredID := context.seed[actor.ID]
		if actor.Generation == 0 {
			if !authoredID || seed.PrototypeID != actor.PrototypeID || seed.ParentID != actor.ParentID {
				return nil, registryError("작성 액터의 원본·부모 식별자는 변경할 수 없습니다.")
			}
		} else if authoredID || !registryDynamicID(actor.ID, actor.Generation) {
			return nil, registryError("동적 액터 ID와 생성 번호가 일치하지 않습니다.")
		}
		registry.actors[actor.ID] = actor
	}
	controllers := 0
	for id, actor := range registry.actors {
		if actor.Generation > 0 {
			rootID := "rt_" + strconv.FormatUint(actor.Generation, 36) + "_0"
			root, rootExists := registry.actors[rootID]
			if !rootExists || root.Generation != actor.Generation {
				return nil, registryError("동적 생성 묶음에는 순번 0의 루트가 필요합니다.")
			}
			if id != rootID {
				parent, exists := registry.actors[actor.ParentID]
				if !exists || parent.Generation != actor.Generation {
					return nil, registryError("동적 자손은 같은 생성 묶음의 부모에 연결돼야 합니다.")
				}
			} else if actor.ParentID != "" {
				parent, exists := registry.actors[actor.ParentID]
				if !exists || parent.Generation >= actor.Generation {
					return nil, registryError("생성 묶음의 외부 부모는 더 오래된 세대여야 합니다.")
				}
			}
		}
		active, depth, cursor := true, 0, id
		seen := make(map[string]bool)
		for cursor != "" {
			if seen[cursor] {
				return nil, registryError("부모 계층이 순환합니다.")
			}
			seen[cursor] = true
			parent, exists := registry.actors[cursor]
			if !exists {
				return nil, registryError("현재 목록에 없는 부모 액터입니다.")
			}
			depth++
			if depth > ActorRegistryMaxDepth {
				return nil, registryError("부모 계층은 루트부터 32단계까지입니다.")
			}
			active = active && parent.Active
			cursor = parent.ParentID
		}
		registry.effective[id] = active
		if active && context.catalog[actor.PrototypeID] {
			controllers++
			if controllers > 1 {
				return nil, registryError("실제 활성 컨트롤러는 하나까지입니다.")
			}
		}
	}
	return registry, nil
}

func (r *ActorRegistry) Snapshot() ActorRegistrySnapshot {
	copy := r.snapshot
	copy.Actors = append([]ActorRegistryActor{}, r.snapshot.Actors...)
	return copy
}

func (r *ActorRegistry) Actor(id string) (ActorRegistryActor, bool) {
	actor, found := r.actors[id]
	return actor, found
}

func (r *ActorRegistry) Exists(ref *ActorRef) bool {
	if r == nil || ref == nil || ref.Session != r.snapshot.Session || ref.LevelID != r.snapshot.LevelID {
		return false
	}
	actor, found := r.actors[ref.ActorID]
	return found && actor.Generation == ref.Generation
}

func (r *ActorRegistry) EffectiveActive(ref *ActorRef) bool {
	return r.Exists(ref) && r.effective[ref.ActorID]
}

// ValidateActorRegistryTransition accepts coalesced revision/generation gaps.
// It rejects stale identity resurrection using the previous allocation frontier,
// even when an intermediate spawn and delete were never observed by the host.
func ValidateActorRegistryTransition(previous, next *ActorRegistry) error {
	if previous == nil || next == nil || previous.context == nil || next.context == nil {
		return registryError("검증된 이전·다음 목록이 필요합니다.")
	}
	a, b := previous.snapshot, next.snapshot
	if a.Session != b.Session || a.LevelID != b.LevelID || !maps.Equal(previous.context.seed, next.context.seed) || !maps.Equal(previous.context.catalog, next.context.catalog) {
		return registryError("상태 전이의 세션·레벨·작성 원본 문맥이 다릅니다.")
	}
	if b.Revision < a.Revision || b.NextGeneration < a.NextGeneration {
		return registryError("상태 또는 생성 번호가 역행했습니다.")
	}
	if b.Revision == a.Revision {
		if b.NextGeneration != a.NextGeneration || !maps.Equal(previous.actors, next.actors) {
			return registryError("같은 상태 번호에서 액터 목록이 바뀌었습니다.")
		}
		return nil
	}
	for id, actor := range next.actors {
		if old, found := previous.actors[id]; found {
			if actor.Generation != old.Generation || actor.PrototypeID != old.PrototypeID || actor.ParentID != old.ParentID {
				return registryError("살아 있는 액터의 식별자·원본·부모가 변경됐습니다.")
			}
		} else if actor.Generation == 0 || actor.Generation < a.NextGeneration {
			return registryError("삭제됐거나 과거에 할당된 액터가 다시 나타났습니다.")
		}
	}
	return nil
}
