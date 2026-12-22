package enginewire

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func registryJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func registryContext(t *testing.T) *ActorRegistryContext {
	t.Helper()
	context, err := ParseActorRegistryContext([]byte(`{"session":"run_1","levelId":"level-a","catalog":[{"id":"plain","controller":false},{"id":"other","controller":false},{"id":"controller","controller":true}],"actors":[{"id":"anchor","prototypeId":"plain","active":true},{"id":"seed-child","prototypeId":"plain","parentId":"anchor","active":true},{"id":"player","prototypeId":"controller","active":false}]}`))
	if err != nil {
		t.Fatal(err)
	}
	return context
}

func registryInitial(context *ActorRegistryContext) ActorRegistrySnapshot {
	actors := make([]ActorRegistryActor, 0)
	for _, seed := range context.Seed() {
		actors = append(actors, ActorRegistryActor{seed.ID, 0, seed.PrototypeID, seed.ParentID, seed.Active})
	}
	return ActorRegistrySnapshot{context.Session(), context.LevelID(), 0, 1, actors}
}

func registryParse(t *testing.T, context *ActorRegistryContext, snapshot ActorRegistrySnapshot) *ActorRegistry {
	t.Helper()
	registry, err := ParseActorRegistrySnapshot(registryJSON(t, snapshot), context)
	if err != nil {
		t.Fatal(err)
	}
	return registry
}

func registryRef(id string, generation uint64) *ActorRef {
	return &ActorRef{"run_1", "level-a", id, generation}
}

func TestActorRegistryWeakReferencesAndActivity(t *testing.T) {
	context := registryContext(t)
	snapshot := registryInitial(context)
	snapshot.Revision, snapshot.NextGeneration = 3, 2
	snapshot.Actors = append(snapshot.Actors,
		ActorRegistryActor{"rt_1_0", 1, "plain", "anchor", false},
		ActorRegistryActor{"rt_1_1", 1, "controller", "rt_1_0", true},
	)
	r := registryParse(t, context, snapshot)
	for _, tc := range []struct {
		name           string
		ref            *ActorRef
		exists, active bool
	}{
		{"authored active", registryRef("anchor", 0), true, true},
		{"own inactive", registryRef("rt_1_0", 1), true, false},
		{"parent inactive", registryRef("rt_1_1", 1), true, false},
		{"authored inactive", registryRef("player", 0), true, false},
		{"null", nil, false, false},
		{"missing", registryRef("deleted", 0), false, false},
		{"wrong generation", registryRef("rt_1_0", 0), false, false},
		{"old run", &ActorRef{"old_run", "level-a", "anchor", 0}, false, false},
		{"other level", &ActorRef{"run_1", "level-b", "anchor", 0}, false, false},
		{"maximum dead generation", registryRef("anchor", ActorRegistryMaxSafeInteger), false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := ParseActorRef(registryJSON(t, tc.ref))
			if err != nil {
				t.Fatal(err)
			}
			if got := r.Exists(parsed); got != tc.exists {
				t.Fatalf("exists = %v, want %v", got, tc.exists)
			}
			if got := r.EffectiveActive(parsed); got != tc.active {
				t.Fatalf("active = %v, want %v", got, tc.active)
			}
		})
	}
	// Syntax does not couple a weak value's ID spelling to its generation.
	if _, err := ParseActorRef([]byte(`{"session":"foreign","levelId":"foreign","actorId":"ordinary-id","generation":7}`)); err != nil {
		t.Fatal(err)
	}
	if r, err := ParseActorRef([]byte(" \r\nnull\t ")); err != nil || r != nil {
		t.Fatalf("null: %v %v", r, err)
	}
	var absent *ActorRegistry
	if absent.Exists(registryRef("anchor", 0)) || absent.EffectiveActive(nil) {
		t.Fatal("nil registry resolved a reference")
	}
}

func TestActorRegistryStrictRefJSON(t *testing.T) {
	base := `{"session":"run_1","levelId":"level-a","actorId":"anchor","generation":0}`
	bad := map[string]string{
		"not object": `[]`, "unknown": strings.Replace(base, `"generation":0`, `"generation":0,"extra":false`, 1),
		"wrong case":        strings.Replace(base, `"session"`, `"Session"`, 1),
		"duplicate":         strings.Replace(base, `"generation":0`, `"generation":0,"generation":0`, 1),
		"escaped duplicate": strings.Replace(base, `"generation":0`, `"generation":0,"gener\u0061tion":0`, 1),
		"missing":           strings.Replace(base, `,"generation":0`, "", 1), "trailing": base + ` {}`,
		"bad UTF8":             strings.Replace(base, "anchor", string([]byte{0xff}), 1),
		"large null":           strings.Repeat(" ", MaxFrameBytes) + "null",
		"large object":         strings.Repeat(" ", MaxFrameBytes) + base,
		"nonJSON NBSP":         "\u00a0null\u00a0",
		"nonJSON U2000":        "\u2000null\u2000",
		"nonJSON vertical tab": "\vnull\v",
	}
	for _, value := range []string{`null`, `"0"`, `false`, `-1`, `1.0`, `1e0`, `0.5`, `9007199254740992`, `18446744073709551616`} {
		bad["generation "+value] = strings.Replace(base, `"generation":0`, `"generation":`+value, 1)
	}
	for _, field := range []string{"session", "levelId", "actorId"} {
		var value map[string]json.RawMessage
		if err := json.Unmarshal([]byte(base), &value); err != nil {
			t.Fatal(err)
		}
		for _, invalid := range []string{`null`, `true`, `0`, `""`, `"한글"`, `"a.b"`, `"` + strings.Repeat("a", 65) + `"`, `"\ud800"`} {
			value[field] = json.RawMessage(invalid)
			bad[field+" "+invalid] = string(registryJSON(t, value))
		}
	}
	for name, raw := range bad {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseActorRef([]byte(raw)); err == nil {
				t.Fatalf("accepted %s", raw)
			}
		})
	}
	maxID := strings.Repeat("a", 64)
	if _, err := ParseActorRef(registryJSON(t, ActorRef{maxID, maxID, maxID, ActorRegistryMaxSafeInteger})); err != nil {
		t.Fatal(err)
	}
}

func TestActorRegistryStrictConfigurationAndCatalog(t *testing.T) {
	valid := `{"session":"s","levelId":"l","catalog":[],"actors":[]}`
	if _, err := ParseActorRegistryContext([]byte(valid)); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseActorRegistryContext([]byte(`{"session":"s","levelId":"l","projectVersion":37,"catalog":[],"actors":[]}`)); err != nil {
		t.Fatalf("accepted current project version: %v", err)
	}
	for _, raw := range []string{
		`null`, `{}`, strings.Replace(valid, `"catalog":[]`, `"catalog":null`, 1),
		strings.Replace(valid, `"actors":[]`, `"actors":null`, 1),
		strings.Replace(valid, `"catalog":[]`, `"catalog":{}`, 1),
		strings.Replace(valid, `"actors":[]`, `"actors":[],"actors":[]`, 1),
		strings.Replace(valid, `"session":"s"`, `"session":"s","unknown":1`, 1),
		`{"session":"s","levelId":"l","projectVersion":0,"catalog":[],"actors":[]}`,
		`{"session":"s","levelId":"l","projectVersion":38,"catalog":[],"actors":[]}`,
		`{"session":"s","levelId":"l","projectVersion":"37","catalog":[],"actors":[]}`,
	} {
		if _, err := ParseActorRegistryContext([]byte(raw)); err == nil {
			t.Fatalf("accepted config %s", raw)
		}
	}
	for _, raw := range []string{
		`null`, `{}`, `[null]`, `[{"id":"p"}]`, `[{"id":"p","controller":null}]`, `[{"id":"p","controller":0}]`,
		`[{"id":"p","controller":"false"}]`, `[{"id":"p","controller":false,"extra":1}]`,
		`[{"id":"p","controller":false,"controller":true}]`, `[{"id":"p","controller":false},{"id":"p","controller":false}]`,
		`[{"id":"bad.id","controller":false}]`,
	} {
		if _, err := ParseActorPrototypeCatalog([]byte(raw)); err == nil {
			t.Fatalf("accepted catalog %s", raw)
		}
	}
	catalog := make([]map[string]any, ActorRegistryMaxPrototypes)
	for i := range catalog {
		catalog[i] = map[string]any{"id": fmt.Sprintf("p%d", i), "controller": false}
	}
	if got, err := ParseActorPrototypeCatalog(registryJSON(t, catalog)); err != nil || len(got) != ActorRegistryMaxPrototypes {
		t.Fatalf("catalog boundary: %d %v", len(got), err)
	}
	catalog = append(catalog, map[string]any{"id": "overflow", "controller": false})
	if _, err := ParseActorPrototypeCatalog(registryJSON(t, catalog)); err == nil {
		t.Fatal("accepted catalog overflow")
	}
	for _, raw := range []string{
		`null`, `{}`, `[null]`, `[{"id":"a","prototypeId":"p"}]`, `[{"id":"a","prototypeId":"p","active":null}]`,
		`[{"id":"a","prototypeId":"p","active":0}]`, `[{"id":"a","prototypeId":"p","active":true,"generation":0}]`,
		`[{"id":"a","prototypeId":"p","active":true,"parentId":null}]`, `[{"id":"a","prototypeId":"p","active":true,"parentId":""}]`,
		`[{"id":"a","prototypeId":"p","active":true},{"id":"a","prototypeId":"p","active":false}]`,
	} {
		if _, err := ParseActorRegistrySeed([]byte(raw)); err == nil {
			t.Fatalf("accepted seed %s", raw)
		}
	}
}

func TestActorRegistryStrictSnapshotJSON(t *testing.T) {
	context := registryContext(t)
	base := string(registryJSON(t, registryInitial(context)))
	bad := map[string]string{"null": `null`, "empty": `{}`, "trailing": base + ` []`}
	for _, field := range []string{"session", "levelId", "revision", "nextGeneration", "actors"} {
		var object map[string]json.RawMessage
		if err := json.Unmarshal([]byte(base), &object); err != nil {
			t.Fatal(err)
		}
		delete(object, field)
		bad["missing "+field] = string(registryJSON(t, object))
		object[field] = json.RawMessage("null")
		bad["null "+field] = string(registryJSON(t, object))
	}
	for _, value := range []string{`false`, `"0"`, `-1`, `1.0`, `1e0`, `9007199254740992`} {
		bad["revision "+value] = strings.Replace(base, `"revision":0`, `"revision":`+value, 1)
	}
	for _, value := range []string{`0`, `false`, `"1"`, `-1`, `1.0`, `1e0`, `9007199254740992`} {
		bad["next "+value] = strings.Replace(base, `"nextGeneration":1`, `"nextGeneration":`+value, 1)
	}
	for _, value := range []string{`null`, `false`, `"0"`, `-1`, `1.0`, `1e0`, `9007199254740991`, `9007199254740992`} {
		bad["generation "+value] = strings.Replace(base, `"generation":0`, `"generation":`+value, 1)
	}
	bad["unknown top"] = strings.Replace(base, `"revision":0`, `"revision":0,"extra":true`, 1)
	bad["duplicate nested"] = strings.Replace(base, `"active":true`, `"active":true,"active":false`, 1)
	bad["unknown nested"] = strings.Replace(base, `"active":true`, `"active":true,"extra":false`, 1)
	bad["null optional parent"] = strings.Replace(base, `"parentId":"anchor"`, `"parentId":null`, 1)
	bad["empty optional parent"] = strings.Replace(base, `"parentId":"anchor"`, `"parentId":""`, 1)
	bad["numeric active"] = strings.Replace(base, `"active":true`, `"active":1`, 1)
	bad["null actor"] = strings.Replace(base, `"actors":[`, `"actors":[null,`, 1)
	for name, raw := range bad {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseActorRegistrySnapshot([]byte(raw), context); err == nil {
				t.Fatalf("accepted %s", raw)
			}
		})
	}
	if _, err := ParseActorRegistrySnapshot([]byte(base), nil); err == nil {
		t.Fatal("accepted absent context")
	}
	max := ActorRegistrySnapshot{"run_1", "level-a", ActorRegistryMaxSafeInteger, ActorRegistryMaxSafeInteger, []ActorRegistryActor{{"rt_" + strconv.FormatUint(ActorRegistryMaxSafeInteger-1, 36) + "_0", ActorRegistryMaxSafeInteger - 1, "plain", "", true}}}
	registryParse(t, context, max)
}

func TestActorRegistrySeedGraphAndBudgets(t *testing.T) {
	catalog := map[string]bool{"plain": false, "controller": true}
	for _, count := range []int{0, 1, ActorRegistryMaxActors} {
		seed := make([]ActorRegistrySeed, count)
		for i := range seed {
			seed[i] = ActorRegistrySeed{fmt.Sprintf("a%d", i), "plain", "", true}
		}
		context, err := NewActorRegistryContext("s", "l", seed, catalog)
		if err != nil {
			t.Fatal(err)
		}
		registryParse(t, context, registryInitial(context))
	}
	overflow := make([]ActorRegistrySeed, ActorRegistryMaxActors+1)
	if _, err := NewActorRegistryContext("s", "l", overflow, catalog); err == nil {
		t.Fatal("accepted seed count overflow")
	}
	for _, tc := range []struct {
		name  string
		seed  []ActorRegistrySeed
		valid bool
	}{
		{"missing prototype", []ActorRegistrySeed{{"a", "unknown", "", true}}, false},
		{"missing parent", []ActorRegistrySeed{{"a", "plain", "missing", true}}, false},
		{"cycle", []ActorRegistrySeed{{"a", "plain", "b", true}, {"b", "plain", "a", true}}, false},
		{"self parent", []ActorRegistrySeed{{"a", "plain", "a", true}}, false},
		{"duplicate", []ActorRegistrySeed{{"a", "plain", "", true}, {"a", "plain", "", false}}, false},
		{"two active controllers", []ActorRegistrySeed{{"a", "controller", "", true}, {"b", "controller", "", true}}, false},
		{"one active controller", []ActorRegistrySeed{{"a", "controller", "", true}, {"b", "controller", "", false}}, true},
		{"inactive ancestor controllers", []ActorRegistrySeed{{"a", "plain", "", false}, {"b", "controller", "a", true}, {"c", "controller", "a", true}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewActorRegistryContext("s", "l", tc.seed, catalog)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v error=%v", tc.valid, err)
			}
		})
	}
	for _, depth := range []int{32, 33} {
		seed := make([]ActorRegistrySeed, depth)
		for i := range seed {
			parent := ""
			if i > 0 {
				parent = fmt.Sprintf("a%d", i-1)
			}
			seed[i] = ActorRegistrySeed{fmt.Sprintf("a%d", i), "plain", parent, true}
		}
		_, err := NewActorRegistryContext("s", "l", seed, catalog)
		if (err == nil) != (depth == 32) {
			t.Fatalf("depth %d: %v", depth, err)
		}
	}
	for _, context := range []struct {
		session, level string
		catalog        map[string]bool
	}{
		{"", "l", catalog}, {"s", "bad.level", catalog}, {"s", "l", map[string]bool{"bad.proto": false}},
	} {
		if _, err := NewActorRegistryContext(context.session, context.level, nil, context.catalog); err == nil {
			t.Fatal("accepted invalid typed context")
		}
	}
}

func TestActorRegistryDynamicIdentityAndReachability(t *testing.T) {
	context := registryContext(t)
	root := ActorRegistryActor{"rt_1_0", 1, "plain", "", true}
	child := ActorRegistryActor{"rt_1_1", 1, "plain", "rt_1_0", true}
	for _, tc := range []struct {
		name   string
		actors []ActorRegistryActor
		next   uint64
		valid  bool
	}{
		{"root", []ActorRegistryActor{root}, 2, true},
		{"child before root", []ActorRegistryActor{child, root}, 2, true},
		{"deleted ordinal hole", []ActorRegistryActor{root, {"rt_1_73", 1, "plain", "rt_1_0", false}}, 2, true},
		{"external older", []ActorRegistryActor{root, {"rt_3_0", 3, "plain", "rt_1_0", true}}, 4, true},
		{"empty restored", []ActorRegistryActor{}, 4, true},
		{"unknown gen0", []ActorRegistryActor{{"new", 0, "plain", "", true}}, 2, false},
		{"seed prototype changed", []ActorRegistryActor{{"anchor", 0, "other", "", true}}, 2, false},
		{"seed parent changed", []ActorRegistryActor{{"anchor", 0, "plain", "player", true}, {"player", 0, "controller", "", false}}, 2, false},
		{"unknown proto", []ActorRegistryActor{{"rt_1_0", 1, "unknown", "", true}}, 2, false},
		{"future generation", []ActorRegistryActor{root}, 1, false},
		{"zero frontier", []ActorRegistryActor{}, 0, false},
		{"duplicate", []ActorRegistryActor{root, root}, 2, false},
		{"missing root", []ActorRegistryActor{child}, 2, false},
		{"nonroot standalone", []ActorRegistryActor{root, {"rt_1_1", 1, "plain", "", true}}, 2, false},
		{"nonroot cross generation", []ActorRegistryActor{root, {"rt_2_0", 2, "plain", "", true}, {"rt_2_1", 2, "plain", "rt_1_0", true}}, 3, false},
		{"root newer parent", []ActorRegistryActor{{"rt_1_0", 1, "plain", "rt_2_0", true}, {"rt_2_0", 2, "plain", "", true}}, 3, false},
		{"root same generation parent", []ActorRegistryActor{{"rt_1_0", 1, "plain", "rt_1_1", true}, child}, 2, false},
		{"disconnected cycle", []ActorRegistryActor{root, {"rt_1_1", 1, "plain", "rt_1_2", true}, {"rt_1_2", 1, "plain", "rt_1_1", true}}, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseActorRegistrySnapshot(registryJSON(t, ActorRegistrySnapshot{"run_1", "level-a", 1, tc.next, tc.actors}), context)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v error=%v", tc.valid, err)
			}
		})
	}
	for _, id := range []string{"rt_01_0", "rt_1_00", "rt_1_74", "rt_1_A", "rt_1_-1", "rt_1_+1", "rt_2_0", "RT_1_0", "ordinary", "rt_1_1_extra"} {
		snapshot := ActorRegistrySnapshot{"run_1", "level-a", 1, 2, []ActorRegistryActor{root, {id, 1, "plain", "rt_1_0", true}}}
		if _, err := ParseActorRegistrySnapshot(registryJSON(t, snapshot), context); err == nil {
			t.Fatalf("accepted dynamic ID %s", id)
		}
	}
	// A deleted authored spelling remains reserved, even if it looks generated.
	reserved, err := NewActorRegistryContext("s", "l", []ActorRegistrySeed{{"rt_1_0", "plain", "", true}}, map[string]bool{"plain": false})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseActorRegistrySnapshot(registryJSON(t, ActorRegistrySnapshot{"s", "l", 1, 2, []ActorRegistryActor{root}}), reserved); err == nil {
		t.Fatal("reused authored identity")
	}
}

func TestActorRegistryOwnership(t *testing.T) {
	seed := []ActorRegistrySeed{{"a", "plain", "", true}}
	catalog := map[string]bool{"plain": false}
	context, err := NewActorRegistryContext("s", "l", seed, catalog)
	if err != nil {
		t.Fatal(err)
	}
	seed[0].PrototypeID = "mutated"
	catalog["plain"] = true
	context.Seed()[0].ID = "mutated"
	delete(context.Catalog(), "plain")
	if !reflect.DeepEqual(context.Seed(), []ActorRegistrySeed{{"a", "plain", "", true}}) || !maps.Equal(context.Catalog(), map[string]bool{"plain": false}) {
		t.Fatal("context aliases caller or accessor storage")
	}
	r := registryParse(t, context, registryInitial(context))
	copy := r.Snapshot()
	copy.Actors[0].ID = "mutated"
	copy.Actors = append(copy.Actors, ActorRegistryActor{})
	actor, ok := r.Actor("a")
	if !ok {
		t.Fatal("missing actor")
	}
	actor.Active = false
	if !r.EffectiveActive(&ActorRef{"s", "l", "a", 0}) || len(r.Snapshot().Actors) != 1 || r.Snapshot().Actors[0].ID != "a" {
		t.Fatal("registry aliases accessor storage")
	}
}

func TestActorRegistryTransitions(t *testing.T) {
	context := registryContext(t)
	initial := registryInitial(context)
	initial.Revision, initial.NextGeneration = 10, 2
	initial.Actors = append(initial.Actors, ActorRegistryActor{"rt_1_0", 1, "plain", "", true})
	previous := registryParse(t, context, initial)
	for _, tc := range []struct {
		name   string
		mutate func(*ActorRegistrySnapshot)
		valid  bool
	}{
		{"same exact", func(*ActorRegistrySnapshot) {}, true},
		{"same reordered", func(s *ActorRegistrySnapshot) { s.Actors[0], s.Actors[1] = s.Actors[1], s.Actors[0] }, true},
		{"same changed active", func(s *ActorRegistrySnapshot) { s.Actors[0].Active = !s.Actors[0].Active }, false},
		{"same changed counter", func(s *ActorRegistrySnapshot) { s.NextGeneration++ }, false},
		{"revision regression", func(s *ActorRegistrySnapshot) { s.Revision-- }, false},
		{"higher unchanged", func(s *ActorRegistrySnapshot) { s.Revision += 8 }, true},
		{"higher active", func(s *ActorRegistrySnapshot) { s.Revision++; s.Actors[0].Active = false }, true},
		{"higher delete", func(s *ActorRegistrySnapshot) { s.Revision++; s.Actors = s.Actors[:len(s.Actors)-1] }, true},
		{"coalesced spawn delete", func(s *ActorRegistrySnapshot) { s.Revision += 8; s.NextGeneration += 4 }, true},
		{"new dynamic frontier", func(s *ActorRegistrySnapshot) {
			s.Revision += 8
			s.NextGeneration = 8
			s.Actors = append(s.Actors, ActorRegistryActor{"rt_7_0", 7, "plain", "rt_1_0", true})
		}, true},
		{"surviving changed prototype", func(s *ActorRegistrySnapshot) { s.Revision++; s.Actors[len(s.Actors)-1].PrototypeID = "other" }, false},
		{"surviving reparent", func(s *ActorRegistrySnapshot) { s.Revision++; s.Actors[len(s.Actors)-1].ParentID = "anchor" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := previous.Snapshot()
			tc.mutate(&candidate)
			next := registryParse(t, context, candidate)
			err := ValidateActorRegistryTransition(previous, next)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v error=%v", tc.valid, err)
			}
		})
	}
	removed := previous.Snapshot()
	removed.Revision, removed.NextGeneration = 20, 8
	removed.Actors = []ActorRegistryActor{}
	prior := registryParse(t, context, removed)
	for _, tc := range []struct {
		name  string
		actor ActorRegistryActor
		next  uint64
		valid bool
	}{
		{"seed resurrection", ActorRegistryActor{"anchor", 0, "plain", "", true}, 8, false},
		{"old dynamic resurrection", ActorRegistryActor{"rt_1_0", 1, "plain", "", true}, 8, false},
		{"unseen earlier generation", ActorRegistryActor{"rt_7_0", 7, "plain", "", true}, 8, false},
		{"next new generation", ActorRegistryActor{"rt_8_0", 8, "plain", "", true}, 9, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := prior.Snapshot()
			candidate.Revision++
			candidate.NextGeneration = tc.next
			candidate.Actors = []ActorRegistryActor{tc.actor}
			err := ValidateActorRegistryTransition(prior, registryParse(t, context, candidate))
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v error=%v", tc.valid, err)
			}
		})
	}
	regression := prior.Snapshot()
	regression.Revision++
	regression.NextGeneration--
	if err := ValidateActorRegistryTransition(prior, registryParse(t, context, regression)); err == nil {
		t.Fatal("accepted counter regression")
	}
	max := prior.Snapshot()
	max.Revision = ActorRegistryMaxSafeInteger
	maxRegistry := registryParse(t, context, max)
	if err := ValidateActorRegistryTransition(maxRegistry, registryParse(t, context, max)); err != nil {
		t.Fatal(err)
	}
	max.NextGeneration++
	if err := ValidateActorRegistryTransition(maxRegistry, registryParse(t, context, max)); err == nil {
		t.Fatal("maximum revision changed")
	}
	if err := ValidateActorRegistryTransition(nil, previous); err == nil {
		t.Fatal("accepted nil prior")
	}
	if err := ValidateActorRegistryTransition(previous, &ActorRegistry{}); err == nil {
		t.Fatal("accepted unvalidated next")
	}
	// Equal independently constructed contexts are allowed; changing the source
	// config within an epoch must not silently redefine restored identities.
	if err := ValidateActorRegistryTransition(previous, registryParse(t, registryContext(t), previous.Snapshot())); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"session", "level", "seed", "catalog"} {
		session, level, seed, catalog := context.Session(), context.LevelID(), context.Seed(), context.Catalog()
		switch kind {
		case "session":
			session = "other_run"
		case "level":
			level = "other_level"
		case "seed":
			seed[0].Active = false
		case "catalog":
			catalog["extra"] = false
		}
		other, err := NewActorRegistryContext(session, level, seed, catalog)
		if err != nil {
			t.Fatal(err)
		}
		candidate := previous.Snapshot()
		candidate.Session = session
		candidate.LevelID = level
		if err := ValidateActorRegistryTransition(previous, registryParse(t, other, candidate)); err == nil {
			t.Fatalf("accepted changed %s context", kind)
		}
	}
}

func TestActorRegistryCanonicalRuntimeFixtures(t *testing.T) {
	// The JS test replays these operations through the actual transaction API.
	// Go independently parses their canonical wire snapshots and checks both
	// adjacent and deliberately coalesced transitions. Raw lexical JSON edge
	// cases remain in the separate strict-wire tests above.
	raw, err := os.ReadFile("../../tests/fixtures/actor-registry.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures struct {
		Format int `json:"format"`
		Cases  []struct {
			Name            string          `json:"name"`
			Config          json.RawMessage `json:"config"`
			InitialSnapshot json.RawMessage `json:"initialSnapshot"`
			Steps           []struct {
				Snapshot   json.RawMessage `json:"snapshot"`
				References []struct {
					Ref    json.RawMessage `json:"ref"`
					Exists bool            `json:"exists"`
					Active bool            `json:"active"`
				} `json:"references"`
			} `json:"steps"`
			CoalescedTransitions []struct {
				From  int  `json:"from"`
				To    int  `json:"to"`
				Valid bool `json:"valid"`
			} `json:"coalescedTransitions"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	if fixtures.Format != 1 || len(fixtures.Cases) != 4 {
		t.Fatalf("unexpected fixture contract: format %d cases %d", fixtures.Format, len(fixtures.Cases))
	}
	steps, references, gaps := 0, 0, 0
	for _, fixture := range fixtures.Cases {
		t.Run(fixture.Name, func(t *testing.T) {
			context, err := ParseActorRegistryContext(fixture.Config)
			if err != nil {
				t.Fatal(err)
			}
			if len(fixture.Steps) == 0 {
				t.Fatal("fixture has no snapshots")
			}
			var prior *ActorRegistry
			if len(fixture.InitialSnapshot) > 0 {
				prior, err = ParseActorRegistrySnapshot(fixture.InitialSnapshot, context)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				prior = registryParse(t, context, registryInitial(context))
			}
			registries := make([]*ActorRegistry, len(fixture.Steps))
			for i, step := range fixture.Steps {
				current, err := ParseActorRegistrySnapshot(step.Snapshot, context)
				if err != nil {
					t.Fatalf("step %d: %v", i, err)
				}
				if err := ValidateActorRegistryTransition(prior, current); err != nil {
					t.Fatalf("step %d transition: %v", i, err)
				}
				var expected ActorRegistrySnapshot
				if err := json.Unmarshal(step.Snapshot, &expected); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(current.Snapshot(), expected) {
					t.Fatalf("step %d wire data changed", i)
				}
				for j, query := range step.References {
					ref, err := ParseActorRef(query.Ref)
					if err != nil {
						t.Fatalf("step %d reference %d: %v", i, j, err)
					}
					if current.Exists(ref) != query.Exists || current.EffectiveActive(ref) != query.Active {
						t.Fatalf("step %d reference %d query differs", i, j)
					}
					references++
				}
				registries[i], prior = current, current
				steps++
			}
			for _, gap := range fixture.CoalescedTransitions {
				if gap.From < 0 || gap.To < 0 || gap.From >= len(registries) || gap.To >= len(registries) {
					t.Fatal("invalid fixture transition indices")
				}
				err := ValidateActorRegistryTransition(registries[gap.From], registries[gap.To])
				if (err == nil) != gap.Valid {
					t.Fatalf("coalesced %d -> %d valid=%v: %v", gap.From, gap.To, gap.Valid, err)
				}
				gaps++
			}
		})
	}
	if steps != 32 || references == 0 || gaps != 8 {
		t.Fatalf("incomplete shared fixture coverage: %d steps, %d references, %d gaps", steps, references, gaps)
	}
	t.Logf("shared JS/Go fixture: %d snapshots, %d reference queries, %d coalesced transitions", steps, references, gaps)
}
