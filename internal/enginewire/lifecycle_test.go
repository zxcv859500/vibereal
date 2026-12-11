package enginewire

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func lifecycleTestStart(t *testing.T) Start {
	t.Helper()
	hero := map[string]any{"id": "hero", "type": "entity", "components": map[string]any{"controller": map[string]any{"speed": 4, "jump": 7}}}
	anchor := map[string]any{"id": "anchor", "type": "entity", "components": map[string]any{}}
	config := map[string]any{"session": "game", "levelId": "room", "catalog": []any{
		map[string]any{"id": "hero_proto", "controller": true}, map[string]any{"id": "plain", "controller": false}},
		"actors": []any{map[string]any{"id": "hero", "prototypeId": "hero_proto", "active": true}, map[string]any{"id": "anchor", "prototypeId": "plain", "active": true}}}
	lifecycle := map[string]any{"config": config, "prototypes": []any{
		map[string]any{"id": "hero_proto", "object": hero}, map[string]any{"id": "plain", "object": anchor}}}
	return Start{Version: Version, Type: "start", Scene: registryJSON(t, map[string]any{"objects": []any{hero, anchor}}), Colliders: []Collider{},
		Lifecycle: registryJSON(t, lifecycle), VisitEpoch: "visit_one", ResourceRevision: 1}
}

func lifecycleTestMap(t *testing.T, value any) map[string]any {
	t.Helper()
	var result map[string]any
	if err := json.Unmarshal(registryJSON(t, value), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func lifecycleTestFrame(t *testing.T, registry *ActorRegistry) map[string]any {
	t.Helper()
	poses, hidden := []any{}, []string{}
	var controller *ActorRef
	for _, actor := range registry.Snapshot().Actors {
		poses = append(poses, map[string]any{"id": actor.ID, "p": []int{0, 0, 0}, "q": []int{0, 0, 0, 1}, "matrix": []int{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}})
		if !registry.effective[actor.ID] {
			hidden = append(hidden, actor.ID)
		}
		if registry.effective[actor.ID] && registry.context.catalog[actor.PrototypeID] {
			controller = &ActorRef{registry.context.session, registry.context.levelID, actor.ID, actor.Generation}
		}
	}
	return map[string]any{"visitEpoch": "visit_one", "resourceRevision": 1, "registry": registry.Snapshot(),
		"camera": map[string]any{"controller": controller, "focus": []int{0, 0, 0}}, "poses": poses, "hidden": hidden,
		"status": map[string]any{"mode": "play", "collected": 0, "goal": 0, "remaining": nil, "message": ""}, "playTime": 0}
}

func lifecycleTestVisit(t *testing.T, registry *ActorRegistry) map[string]any {
	t.Helper()
	placements := []any{}
	for _, actor := range registry.Snapshot().Actors {
		placements = append(placements, map[string]any{"id": actor.ID, "position": []int{0, 0, 0}, "rotation": []int{0, 0, 0}, "scale": 1, "scale3": []int{1, 1, 1}})
	}
	return map[string]any{"registry": registry.Snapshot(), "camera": lifecycleTestFrame(t, registry)["camera"], "placements": placements, "collected": 0}
}

func TestLifecycleStartStrictEnvelope(t *testing.T) {
	start := lifecycleTestStart(t)
	raw := registryJSON(t, start)
	if _, err := ValidateStart(raw); err != nil {
		t.Fatal(err)
	}
	if Version != 13 || MaxStartBytes != 16<<20 || MaxWorldStartBytes != 8<<20 || MaxFrameBytes != 512<<10 || MeshVersion != 2 || ProjectVersion != 13 || SceneVersion != 13 || RuntimeUIVersion != 1 {
		t.Fatal("unapproved protocol/capability change")
	}
	cases := map[string]func(map[string]any){
		"null context":     func(m map[string]any) { m["lifecycle"] = nil },
		"array context":    func(m map[string]any) { m["lifecycle"] = []any{} },
		"unknown context":  func(m map[string]any) { m["lifecycle"].(map[string]any)["unknown"] = true },
		"null colliders":   func(m map[string]any) { m["colliders"] = nil },
		"object colliders": func(m map[string]any) { m["colliders"] = map[string]any{} },
		"nonempty colliders": func(m map[string]any) {
			m["colliders"] = []any{map[string]any{"id": "hero", "half": []int{1, 1, 1}, "offset": []int{0, 0, 0}}}
		},
		"foreign seed": func(m map[string]any) {
			m["lifecycle"].(map[string]any)["config"].(map[string]any)["actors"].([]any)[0].(map[string]any)["id"] = "elsewhere"
		},
		"null prototypes":   func(m map[string]any) { m["lifecycle"].(map[string]any)["prototypes"] = nil },
		"missing prototype": func(m map[string]any) { m["lifecycle"].(map[string]any)["prototypes"] = []any{} },
		"unknown prototype": func(m map[string]any) {
			m["lifecycle"].(map[string]any)["prototypes"].([]any)[0].(map[string]any)["id"] = "missing"
		},
		"controller mismatch": func(m map[string]any) {
			m["lifecycle"].(map[string]any)["config"].(map[string]any)["catalog"].([]any)[0].(map[string]any)["controller"] = false
		},
		"null component controller": func(m map[string]any) {
			m["lifecycle"].(map[string]any)["prototypes"].([]any)[0].(map[string]any)["object"].(map[string]any)["components"].(map[string]any)["controller"] = nil
		},
		"negative collider": func(m map[string]any) {
			m["lifecycle"].(map[string]any)["prototypes"].([]any)[0].(map[string]any)["collider"] = map[string]any{"half": []int{-1, 1, 1}, "offset": []int{0, 0, 0}}
		},
		"collider null axis": func(m map[string]any) {
			m["lifecycle"].(map[string]any)["prototypes"].([]any)[0].(map[string]any)["collider"] = map[string]any{"half": []any{nil, 1, 1}, "offset": []int{0, 0, 0}}
		},
		"old version":          func(m map[string]any) { m["version"] = 3 },
		"previous engine four": func(m map[string]any) { m["version"] = 4 },
	}
	for _, name := range []string{"lifecycle", "visitEpoch", "resourceRevision"} {
		cases["missing "+name] = func(m map[string]any) { delete(m, name) }
		cases["null "+name] = func(m map[string]any) { m[name] = nil }
	}
	for _, epoch := range []string{"", "한글", strings.Repeat("a", 65)} {
		cases["epoch "+epoch] = func(m map[string]any) { m["visitEpoch"] = epoch }
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			m := lifecycleTestMap(t, start)
			change(m)
			if _, err := ValidateStart(registryJSON(t, m)); err == nil {
				t.Fatal("accepted malformed lifecycle start")
			}
		})
	}
	for _, spelling := range []string{"0", "-1", "1.0", "1e0", "9007199254740992", `"1"`, "false"} {
		t.Run("resource integer "+spelling, func(t *testing.T) {
			bad := bytes.Replace(raw, []byte(`"resourceRevision":1`), []byte(`"resourceRevision":`+spelling), 1)
			if _, err := ValidateStart(bad); err == nil {
				t.Fatal("accepted noncanonical resource integer")
			}
		})
	}
	for _, bad := range [][]byte{
		bytes.Replace(raw, []byte(`"resourceRevision":1`), []byte(`"resourceRevision":1,"resourceRevision":1`), 1),
		bytes.Replace(raw, []byte(`"visitEpoch"`), []byte(`"VisitEpoch"`), 1),
		append(append([]byte{}, raw...), []byte(` {}`)...),
	} {
		if _, err := ValidateStart(bad); err == nil {
			t.Fatal("accepted duplicate/alias/trailing start")
		}
	}
}

func TestLifecycleStartBudgetsAndCompiledShape(t *testing.T) {
	start := lifecycleTestStart(t)
	base := lifecycleTestMap(t, start.Lifecycle)
	prototypes := registryJSON(t, base["prototypes"])
	for _, over := range []bool{false, true} {
		n := MaxPrototypeBytes - len(prototypes)
		if over {
			n++
		}
		padded := append(append(append([]byte{}, prototypes[:len(prototypes)-1]...), bytes.Repeat([]byte(" "), n)...), ']')
		m := lifecycleTestMap(t, start)
		m["lifecycle"].(map[string]any)["prototypes"] = json.RawMessage(padded)
		// json.Marshal compacts RawMessage. Inject the exact raw whitespace to
		// exercise input byte accounting independently of the canonical encoder.
		raw := registryJSON(t, m)
		raw = bytes.Replace(raw, prototypes, padded, 1)
		_, err := ValidateStart(raw)
		if (err != nil) != over {
			t.Fatalf("prototype boundary over=%v: %v", over, err)
		}
	}
	for _, over := range []bool{false, true} {
		n := MaxLifecycleBytes - len(start.Lifecycle)
		if over {
			n++
		}
		context := append(append(append([]byte{}, start.Lifecycle[:len(start.Lifecycle)-1]...), bytes.Repeat([]byte(" "), n)...), '}')
		raw := registryJSON(t, start)
		raw = bytes.Replace(raw, start.Lifecycle, context, 1)
		_, err := ValidateStart(raw)
		if (err != nil) != over {
			t.Fatalf("context boundary over=%v: %v", over, err)
		}
	}
	logic := map[string]any{"version": 7, "variables": []any{}, "signals": []any{}, "functions": []any{}, "rules": []any{}}
	base["behavior"] = map[string]any{"version": 1, "logic": logic, "projectFunctions": []any{}}
	start.Lifecycle = registryJSON(t, base)
	if _, err := ValidateStart(registryJSON(t, start)); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(map[string]any){
		"unknown behavior":   func(b map[string]any) { b["extra"] = true },
		"old behavior":       func(b map[string]any) { b["version"] = 2 },
		"old logic":          func(b map[string]any) { b["logic"].(map[string]any)["version"] = 6 },
		"null variable list": func(b map[string]any) { b["logic"].(map[string]any)["variables"] = nil },
		"too many variables": func(b map[string]any) { b["logic"].(map[string]any)["variables"] = make([]any, 129) },
		"null library":       func(b map[string]any) { b["projectFunctions"] = nil },
		"too many functions": func(b map[string]any) { b["projectFunctions"] = make([]any, 33) },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			m := lifecycleTestMap(t, start)
			change(m["lifecycle"].(map[string]any)["behavior"].(map[string]any))
			if _, err := ValidateStart(registryJSON(t, m)); err == nil {
				t.Fatal("accepted invalid compiled shape")
			}
		})
	}
	for _, top := range []string{"logic", "projectFunctions"} {
		m := lifecycleTestMap(t, start)
		if top == "logic" {
			m["scene"].(map[string]any)["logic"] = nil
		} else {
			m[top] = []any{map[string]any{"id": "f", "name": "f", "parameters": []any{}, "locals": []any{}, "returnType": "void", "actions": []any{}}}
		}
		if _, err := ValidateStart(registryJSON(t, m)); err == nil {
			t.Fatal("accepted conflicting top-level", top)
		}
	}
	start.ProjectFunctions = json.RawMessage(`[]`)
	if _, err := ValidateStart(registryJSON(t, start)); err != nil {
		t.Fatal("empty outer library", err)
	}
}

func TestLifecycleFrameTransitionsAndAtomicRejection(t *testing.T) {
	start := lifecycleTestStart(t)
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	frame := lifecycleTestFrame(t, v.previous)
	frame["ruleTrace"] = map[string]any{"version": 1, "entries": []any{
		map[string]any{"ruleId": "door_rule", "event": map[string]any{"type": "change", "variable": "game:keyCount"},
			"result": "condition-fail", "conditions": []any{map[string]any{"variable": "game:keyCount", "op": "gte", "actual": "1", "expected": "2", "passed": false}}, "truncated": false, "shortCircuited": true},
	}}
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal("valid read-only rule trace rejected", err)
	}
	// Actor/pose array order is not registry revision semantics.
	same := v.previous.Snapshot()
	same.Actors[0], same.Actors[1] = same.Actors[1], same.Actors[0]
	frame["registry"] = same
	frame["playTime"] = 1
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal("reordered same revision", err)
	}
	next := v.previous.Snapshot()
	next.Revision = 4
	next.NextGeneration = 4
	next.Actors = append(next.Actors, ActorRegistryActor{"rt_3_0", 3, "plain", "anchor", true})
	accepted := registryParse(t, v.context, next)
	valid := lifecycleTestFrame(t, accepted)
	bad := lifecycleTestMap(t, valid)
	bad["camera"].(map[string]any)["focus"] = []int{1, 0, 0}
	before := v.previous
	if v.Validate(registryJSON(t, bad)) == nil || v.previous != before {
		t.Fatal("invalid frame advanced registry")
	}
	if err := v.Validate(registryJSON(t, valid)); err != nil {
		t.Fatal("valid retry after rejection", err)
	}
	// A pose may move without changing the registry revision.
	moved := lifecycleTestMap(t, valid)
	for _, item := range moved["poses"].([]any) {
		p := item.(map[string]any)
		if p["id"] == "hero" {
			p["p"] = []int{2, 0, 0}
			p["matrix"].([]any)[12] = 2
		}
	}
	moved["camera"].(map[string]any)["focus"] = []int{2, 0, 0}
	if err := v.Validate(registryJSON(t, moved)); err != nil {
		t.Fatal("pose at same registry revision", err)
	}
	changed := accepted.Snapshot()
	changed.Actors[0].Active = false
	wrong := lifecycleTestMap(t, valid)
	wrong["registry"] = changed
	if v.Validate(registryJSON(t, wrong)) == nil {
		t.Fatal("same revision contents changed")
	}
	deleted := accepted.Snapshot()
	deleted.Revision = 5
	deleted.Actors = []ActorRegistryActor{}
	empty := registryParse(t, v.context, deleted)
	if err := v.Validate(registryJSON(t, lifecycleTestFrame(t, empty))); err != nil {
		t.Fatal("empty world", err)
	}
	resurrected := accepted.Snapshot()
	resurrected.Revision = 6
	if v.Validate(registryJSON(t, lifecycleTestFrame(t, registryParse(t, v.context, resurrected)))) == nil {
		t.Fatal("resurrected old IDs")
	}
	if v.Validate(registryJSON(t, valid)) == nil {
		t.Fatal("revision regression")
	}
}

func TestComponentTraceMatchesFrameAndLifecycleState(t *testing.T) {
	start := lifecycleTestStart(t)
	startFields := lifecycleTestMap(t, start.Lifecycle)
	startFields["prototypes"].([]any)[1].(map[string]any)["collider"] = map[string]any{"half": []int{1, 1, 1}, "offset": []int{0, 0, 0}}
	start.Lifecycle = registryJSON(t, startFields)
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	trace := func(heroActive, anchorActive bool) map[string]any {
		heroBody := map[string]any{"kind": "dynamic", "attached": heroActive, "collisionGroup": 1, "collisionMask": -1,
			"collisionEnabled": heroActive, "linearVelocity": []int{0, 0, 0}, "angularVelocityDegrees": []int{0, 0, 0}}
		var grounded, facing any
		if heroActive {
			grounded, facing = true, 0
		}
		return map[string]any{"version": 1, "entries": []any{
			map[string]any{"id": "hero", "active": heroActive, "renderPresent": false, "visible": false, "body": heroBody,
				"controller": map[string]any{"grounded": grounded, "facingDegrees": facing}},
			map[string]any{"id": "anchor", "active": anchorActive, "renderPresent": false, "visible": false, "body": nil, "controller": nil},
		}, "truncated": false, "omitted": 0}
	}
	active := lifecycleTestFrame(t, v.previous)
	active["componentTrace"] = trace(true, true)
	if err := v.Validate(registryJSON(t, active)); err != nil {
		t.Fatal("valid active lifecycle component trace rejected", err)
	}

	invalidPresence := map[string]func(map[string]any){
		"controller prototype missing body": func(m map[string]any) {
			m["componentTrace"].(map[string]any)["entries"].([]any)[0].(map[string]any)["body"] = nil
		},
		"controller prototype missing controller": func(m map[string]any) {
			m["componentTrace"].(map[string]any)["entries"].([]any)[0].(map[string]any)["controller"] = nil
		},
		"renderless prototype claims render": func(m map[string]any) {
			m["componentTrace"].(map[string]any)["entries"].([]any)[1].(map[string]any)["renderPresent"] = true
		},
		"plain prototype claims body": func(m map[string]any) {
			m["componentTrace"].(map[string]any)["entries"].([]any)[1].(map[string]any)["body"] = map[string]any{
				"kind": "static", "attached": true, "collisionGroup": 1, "collisionMask": -1, "collisionEnabled": true,
				"linearVelocity": []int{0, 0, 0}, "angularVelocityDegrees": []int{0, 0, 0}}
		},
		"plain prototype claims controller": func(m map[string]any) {
			m["componentTrace"].(map[string]any)["entries"].([]any)[1].(map[string]any)["controller"] = map[string]any{"grounded": nil, "facingDegrees": nil}
		},
	}
	for name, change := range invalidPresence {
		t.Run(name, func(t *testing.T) {
			invalid := lifecycleTestMap(t, active)
			change(invalid)
			if err := v.Validate(registryJSON(t, invalid)); err == nil {
				t.Fatal("component trace presence contradicted prototype capability")
			}
		})
	}
	currentControllerWithoutValues := lifecycleTestMap(t, active)
	currentControllerWithoutValues["componentTrace"].(map[string]any)["entries"].([]any)[0].(map[string]any)["controller"].(map[string]any)["grounded"] = nil
	currentControllerWithoutValues["componentTrace"].(map[string]any)["entries"].([]any)[0].(map[string]any)["controller"].(map[string]any)["facingDegrees"] = nil
	if err := v.Validate(registryJSON(t, currentControllerWithoutValues)); err == nil {
		t.Fatal("current camera controller accepted missing live grounded/facing values")
	}

	inactiveSnapshot := v.previous.Snapshot()
	inactiveSnapshot.Revision++
	for index := range inactiveSnapshot.Actors {
		if inactiveSnapshot.Actors[index].ID == "hero" {
			inactiveSnapshot.Actors[index].Active = false
		}
	}
	inactiveRegistry := registryParse(t, v.context, inactiveSnapshot)
	inactive := lifecycleTestFrame(t, inactiveRegistry)
	inactive["componentTrace"] = trace(false, true)
	if err := v.Validate(registryJSON(t, inactive)); err != nil {
		t.Fatal("valid inactive lifecycle component trace rejected", err)
	}

	wrongActivity := lifecycleTestMap(t, inactive)
	wrongActivity["componentTrace"].(map[string]any)["entries"].([]any)[0].(map[string]any)["active"] = true
	if v.Validate(registryJSON(t, wrongActivity)) == nil {
		t.Fatal("component trace active state contradicted lifecycle registry")
	}
	wrongAttachment := lifecycleTestMap(t, inactive)
	wrongAttachment["componentTrace"].(map[string]any)["entries"].([]any)[0].(map[string]any)["body"].(map[string]any)["attached"] = true
	if v.Validate(registryJSON(t, wrongAttachment)) == nil {
		t.Fatal("component trace attachment contradicted effective lifecycle activity")
	}
	wrongVisibility := lifecycleTestMap(t, inactive)
	wrongVisibility["componentTrace"].(map[string]any)["entries"].([]any)[0].(map[string]any)["visible"] = true
	if v.Validate(registryJSON(t, wrongVisibility)) == nil {
		t.Fatal("component trace visibility contradicted frame hidden actors")
	}
}

func TestComponentTraceMatchesNonLifecycleSceneCapabilities(t *testing.T) {
	start := lifecycleTestStart(t)
	start.Lifecycle = nil
	start.VisitEpoch = ""
	start.ResourceRevision = 0
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"kind": "dynamic", "attached": true, "collisionGroup": 1, "collisionMask": -1, "collisionEnabled": true,
		"linearVelocity": []int{0, 0, 0}, "angularVelocityDegrees": []int{0, 0, 0}}
	frame := map[string]any{
		"status":   map[string]any{"mode": "play", "collected": 0, "goal": 0, "remaining": nil, "message": ""},
		"playTime": 0,
		"poses": []any{
			map[string]any{"id": "hero", "p": []int{0, 0, 0}, "q": []int{0, 0, 0, 1}, "matrix": []int{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}},
			map[string]any{"id": "anchor", "p": []int{0, 0, 0}, "q": []int{0, 0, 0, 1}, "matrix": []int{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}},
		},
		"hidden": []string{},
		"componentTrace": map[string]any{"version": 1, "entries": []any{
			map[string]any{"id": "hero", "active": true, "renderPresent": false, "visible": false, "body": nil,
				"controller": map[string]any{"grounded": true, "facingDegrees": 0}},
			map[string]any{"id": "anchor", "active": true, "renderPresent": false, "visible": false, "body": nil, "controller": nil},
		}, "truncated": false, "omitted": 0},
	}
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal("valid legacy non-lifecycle component trace rejected", err)
	}
	invalid := lifecycleTestMap(t, frame)
	invalid["componentTrace"].(map[string]any)["entries"].([]any)[1].(map[string]any)["renderPresent"] = true
	if err := v.Validate(registryJSON(t, invalid)); err == nil {
		t.Fatal("non-lifecycle renderless actor accepted invented render component")
	}
	invalid = lifecycleTestMap(t, frame)
	invalid["componentTrace"].(map[string]any)["entries"].([]any)[1].(map[string]any)["body"] = body
	if err := v.Validate(registryJSON(t, invalid)); err == nil {
		t.Fatal("non-lifecycle bodyless actor accepted invented physics body")
	}
	invalid = lifecycleTestMap(t, frame)
	invalid["componentTrace"].(map[string]any)["entries"].([]any)[1].(map[string]any)["controller"] = map[string]any{"grounded": nil, "facingDegrees": nil}
	if err := v.Validate(registryJSON(t, invalid)); err == nil {
		t.Fatal("non-lifecycle controllerless actor accepted invented controller")
	}
	invalid = lifecycleTestMap(t, frame)
	invalid["componentTrace"].(map[string]any)["entries"].([]any)[0].(map[string]any)["controller"].(map[string]any)["grounded"] = nil
	invalid["componentTrace"].(map[string]any)["entries"].([]any)[0].(map[string]any)["controller"].(map[string]any)["facingDegrees"] = nil
	if err := v.Validate(registryJSON(t, invalid)); err == nil {
		t.Fatal("non-lifecycle current controller accepted missing live values")
	}

	modernStart := start
	modernScene := lifecycleTestMap(t, start.Scene)
	modernScene["version"] = 13
	modernScene["physics"] = map[string]any{"gravity": 9.81}
	modernStart.Scene = registryJSON(t, modernScene)
	modernValidator, err := NewFrameValidator(modernStart)
	if err != nil {
		t.Fatal(err)
	}
	modernFrame := lifecycleTestMap(t, frame)
	modernFrame["componentTrace"].(map[string]any)["entries"].([]any)[0].(map[string]any)["body"] = body
	if err := modernValidator.Validate(registryJSON(t, modernFrame)); err != nil {
		t.Fatal("valid modern non-lifecycle controller body rejected", err)
	}
}

func TestLifecycleFrameStrictFieldsCameraAndWeakState(t *testing.T) {
	start := lifecycleTestStart(t)
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	base := lifecycleTestFrame(t, v.previous)
	weak := map[string]any{"session": "old_game", "levelId": "other", "actorId": "gone", "generation": ActorRegistryMaxSafeInteger}
	state := map[string]any{"variables": map[string]any{"game:dead": weak, "level:none": nil, "entity:hero:n": 1}, "once": []any{}, "visible": map[string]any{}, "collision": map[string]any{}, "transforms": map[string]any{}}
	base["logic"] = state
	if err := v.Validate(registryJSON(t, base)); err != nil {
		t.Fatal("well-formed foreign/dead weak values", err)
	}
	cases := map[string]func(map[string]any){
		"stale epoch":             func(m map[string]any) { m["visitEpoch"] = "old" },
		"different resources":     func(m map[string]any) { m["resourceRevision"] = 2 },
		"unknown":                 func(m map[string]any) { m["extra"] = 1 },
		"null registry":           func(m map[string]any) { m["registry"] = nil },
		"null camera":             func(m map[string]any) { m["camera"] = nil },
		"missing live controller": func(m map[string]any) { m["camera"].(map[string]any)["controller"] = nil },
		"dead camera":             func(m map[string]any) { m["camera"].(map[string]any)["controller"] = weak },
		"camera wrong actor": func(m map[string]any) {
			m["camera"].(map[string]any)["controller"].(map[string]any)["actorId"] = "anchor"
		},
		"null focus coordinate": func(m map[string]any) { m["camera"].(map[string]any)["focus"] = []any{nil, 0, 0} },
		"null poses":            func(m map[string]any) { m["poses"] = nil },
		"missing pose":          func(m map[string]any) { m["poses"] = []any{} },
		"unknown hidden":        func(m map[string]any) { m["hidden"] = []string{"gone"} },
		"non-affine":            func(m map[string]any) { m["poses"].([]any)[0].(map[string]any)["matrix"].([]any)[3] = 1 },
		"singular matrix":       func(m map[string]any) { m["poses"].([]any)[0].(map[string]any)["matrix"].([]any)[0] = 0 },
		"position mismatch":     func(m map[string]any) { m["poses"].([]any)[0].(map[string]any)["p"] = []int{1, 0, 0} },
		"invalid weak ref": func(m map[string]any) {
			m["logic"].(map[string]any)["variables"].(map[string]any)["level:none"] = map[string]any{"actorId": "hero"}
		},
		"dead entity state": func(m map[string]any) { m["logic"].(map[string]any)["variables"].(map[string]any)["entity:gone:x"] = 1 },
	}
	for _, field := range []string{"registry", "camera", "visitEpoch", "resourceRevision"} {
		cases["missing "+field] = func(m map[string]any) { delete(m, field) }
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			m := lifecycleTestMap(t, base)
			change(m)
			before := v.previous
			if v.Validate(registryJSON(t, m)) == nil {
				t.Fatal("invalid frame accepted")
			}
			if v.previous != before {
				t.Fatal("failure advanced state")
			}
		})
	}
	disabled := v.previous.Snapshot()
	disabled.Revision++
	disabled.Actors[0].Active = false
	r := registryParse(t, v.context, disabled)
	hidden := lifecycleTestFrame(t, r)
	hidden["hidden"] = []any{}
	if v.Validate(registryJSON(t, hidden)) == nil {
		t.Fatal("inactive actor not hidden")
	}
	if err := v.Validate(registryJSON(t, lifecycleTestFrame(t, r))); err != nil {
		t.Fatal("disabled controller", err)
	}
}

func TestLifecycleVisitRestoreAndFrameAgreement(t *testing.T) {
	start := lifecycleTestStart(t)
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := v.previous.Snapshot()
	snapshot.Revision = 5
	snapshot.NextGeneration = 3
	snapshot.Actors = snapshot.Actors[:1]
	snapshot.Actors = append(snapshot.Actors, ActorRegistryActor{"rt_2_0", 2, "plain", "", true})
	r := registryParse(t, v.context, snapshot)
	visit := lifecycleTestVisit(t, r)
	context := lifecycleTestMap(t, start.Lifecycle)
	context["visit"] = visit
	start.Lifecycle = registryJSON(t, context)
	restored, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	if !sameRegistry(restored.previous, r) {
		t.Fatal("restore did not become first-frame baseline")
	}
	frame := lifecycleTestFrame(t, r)
	frame["portal"] = map[string]any{"levelId": "next"}
	frame["visit"] = map[string]any{"hidden": []any{}, "remaining": nil, "lifecycle": visit}
	if err := restored.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(map[string]any){
		"missing lifecycle": func(m map[string]any) { delete(m["visit"].(map[string]any), "lifecycle") },
		"different revision": func(m map[string]any) {
			m["visit"].(map[string]any)["lifecycle"].(map[string]any)["registry"].(map[string]any)["revision"] = 6
		},
		"different score": func(m map[string]any) { m["visit"].(map[string]any)["lifecycle"].(map[string]any)["collected"] = 1 },
		"different focus": func(m map[string]any) {
			m["visit"].(map[string]any)["lifecycle"].(map[string]any)["camera"].(map[string]any)["focus"] = []int{1, 0, 0}
		},
		"missing placement": func(m map[string]any) {
			m["visit"].(map[string]any)["lifecycle"].(map[string]any)["placements"] = []any{}
		},
		"null scale": func(m map[string]any) {
			m["visit"].(map[string]any)["lifecycle"].(map[string]any)["placements"].([]any)[0].(map[string]any)["scale"] = nil
		},
		"negative axis": func(m map[string]any) {
			m["visit"].(map[string]any)["lifecycle"].(map[string]any)["placements"].([]any)[0].(map[string]any)["scale3"] = []int{-1, 1, 1}
		},
		"negative root Y": func(m map[string]any) {
			m["visit"].(map[string]any)["lifecycle"].(map[string]any)["placements"].([]any)[0].(map[string]any)["position"] = []int{0, -1, 0}
		},
		"high root Y": func(m map[string]any) {
			m["visit"].(map[string]any)["lifecycle"].(map[string]any)["placements"].([]any)[0].(map[string]any)["position"] = []int{0, 13, 0}
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			m := lifecycleTestMap(t, frame)
			change(m)
			before := restored.previous
			if restored.Validate(registryJSON(t, m)) == nil || before != restored.previous {
				t.Fatal("invalid saved visit accepted or advanced")
			}
		})
	}
	old := lifecycleTestFrame(t, v.previous)
	if restored.Validate(registryJSON(t, old)) == nil {
		t.Fatal("first pre-restore snapshot accepted")
	}
	// Constructor owns parsed copies and cannot be mutated through Start buffers.
	for i := range start.Lifecycle {
		start.Lifecycle[i] = ' '
	}
	if err := restored.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal("start buffer alias", err)
	}
}

func TestLifecycleStartStateAndLegacyIsolation(t *testing.T) {
	start := lifecycleTestStart(t)
	m := lifecycleTestMap(t, start)
	ref := map[string]any{"session": "foreign", "levelId": "other", "actorId": "gone", "generation": ActorRegistryMaxSafeInteger}
	m["scene"].(map[string]any)["gameState"] = map[string]any{"game:ref": ref, "game:none": nil}
	if _, err := ValidateStart(registryJSON(t, m)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []any{map[string]any{"game:ref": map[string]any{"actorId": "gone"}}, map[string]any{"level:x": 1}, []any{}, nil} {
		m["scene"].(map[string]any)["gameState"] = bad
		if _, err := ValidateStart(registryJSON(t, m)); err == nil {
			t.Fatal("invalid initial game state")
		}
	}
	legacy := Start{Version: Version, Type: "start", Scene: start.Scene, Colliders: []Collider{}}
	old, err := NewFrameValidator(legacy)
	if err != nil {
		t.Fatal(err)
	}
	modern, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	frame := lifecycleTestFrame(t, modern.previous)
	if old.Validate(registryJSON(t, frame)) == nil {
		t.Fatal("legacy accepted lifecycle fields")
	}
	for _, key := range []string{"visitEpoch", "resourceRevision", "registry", "camera"} {
		delete(frame, key)
	}
	if err := old.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal("legacy frame changed", err)
	}
	frame["logic"] = map[string]any{"variables": map[string]any{"level:ref": nil}, "once": []any{}, "visible": map[string]any{}, "collision": map[string]any{}, "transforms": map[string]any{}}
	if old.Validate(registryJSON(t, frame)) == nil {
		t.Fatal("legacy accepted null weak state")
	}
	if modern.Validate(registryJSON(t, frame)) == nil {
		t.Fatal("modern accepted missing registry")
	}
	if (*FrameValidator)(nil).Validate(json.RawMessage(`{}`)) == nil {
		t.Fatal("nil validator")
	}
	if old.Validate(bytes.Repeat([]byte(" "), MaxFrameBytes+1)) == nil {
		t.Fatal("frame budget")
	}
	// Empty seeds are valid wire values, not a claim that public authored scenes
	// no longer require their existing initial controller/object constraints.
	empty := lifecycleTestMap(t, start)
	empty["scene"].(map[string]any)["objects"] = []any{}
	empty["lifecycle"].(map[string]any)["config"].(map[string]any)["actors"] = []any{}
	var zero Start
	_ = json.Unmarshal(registryJSON(t, empty), &zero)
	z, err := NewFrameValidator(zero)
	if err != nil {
		t.Fatal(err)
	}
	if err := z.Validate(registryJSON(t, lifecycleTestFrame(t, z.previous))); err != nil {
		t.Fatal(err)
	}
	zeroFrame := lifecycleTestFrame(t, z.previous)
	zeroFrame["poses"] = nil
	if z.Validate(registryJSON(t, zeroFrame)) == nil {
		t.Fatal("zero-actor world accepted null poses")
	}
}

func TestLifecycleFrameSemanticOrderAndLateFailureIsolation(t *testing.T) {
	v, err := NewFrameValidator(lifecycleTestStart(t))
	if err != nil {
		t.Fatal(err)
	}
	before := v.previous.Snapshot()
	for i := 0; i < 20; i++ {
		f := lifecycleTestFrame(t, v.previous)
		actors := before.Actors
		if i%2 == 1 {
			actors = []ActorRegistryActor{before.Actors[1], before.Actors[0]}
		}
		next := before
		next.Actors = actors
		f["registry"] = next
		if err := v.Validate(registryJSON(t, f)); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(v.previous.actors, registryParse(t, v.context, before).actors) {
		t.Fatal("semantic actor map changed")
	}
	// Distinct visitation tokens reject a previous A visit even when its
	// registry revision is larger than the current visit.
	f := lifecycleTestFrame(t, v.previous)
	next := before
	next.Revision = 100
	f["registry"] = next
	f["visitEpoch"] = "previous_A"
	if err := v.Validate(registryJSON(t, f)); err == nil {
		t.Fatal("old visit accepted")
	}
	if v.previous.snapshot.Revision != 0 {
		t.Fatal("old visit changed accepted state")
	}
	// Match the authored affine determinant boundary exactly, not <= 1e-12.
	small := lifecycleTestMap(t, lifecycleTestFrame(t, v.previous))
	for _, pose := range small["poses"].([]any) {
		matrix := pose.(map[string]any)["matrix"].([]any)
		matrix[0], matrix[5], matrix[10] = 1e-4, 1e-4, 1e-4
	}
	if err := v.Validate(registryJSON(t, small)); err != nil {
		t.Fatal("exact determinant boundary", err)
	}
	for _, spelling := range []string{"1.0", "1e0", "0", "9007199254740992"} {
		raw := bytes.Replace(registryJSON(t, lifecycleTestFrame(t, v.previous)), []byte(`"resourceRevision":1`), []byte(fmt.Sprintf(`"resourceRevision":%s`, spelling)), 1)
		if v.Validate(raw) == nil {
			t.Fatal("noncanonical frame resource number")
		}
	}
}
