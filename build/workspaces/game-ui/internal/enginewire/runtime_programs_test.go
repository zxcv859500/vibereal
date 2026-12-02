package enginewire

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func programTestLogic() map[string]any {
	return map[string]any{"version": 7, "variables": []any{}, "signals": []any{}, "functions": []any{}, "rules": []any{}}
}

func programTestVariable(id, kind string, initial any) map[string]any {
	return map[string]any{"id": id, "name": id, "scope": "level", "type": kind, "initial": initial}
}

func programTestStart(t *testing.T) Start {
	t.Helper()
	start := lifecycleTestStart(t)
	context := lifecycleTestMap(t, start.Lifecycle)
	base, private := programTestLogic(), programTestLogic()
	base["variables"] = []any{programTestVariable("score", "number", 0)}
	base["rules"] = []any{map[string]any{"id": "ping", "name": "ping", "event": map[string]any{"type": "signal", "name": "ping"}, "conditions": []any{}, "actions": []any{map[string]any{"type": "message", "text": "ping"}}, "once": false}}
	child := programTestVariable("alive", "boolean", true)
	child["scope"], child["owner"] = "entity", "child"
	private["variables"] = []any{programTestVariable("health", "number", 10), programTestVariable("target", "actor", nil), child}
	private["rules"] = []any{map[string]any{"id": "start", "name": "start", "event": map[string]any{"type": "start"}, "conditions": []any{}, "actions": []any{map[string]any{"type": "message", "text": "ready"}}, "once": true}}
	program := map[string]any{"id": "enemy", "nodes": []any{map[string]any{"id": "root", "prototypeId": "plain"}, map[string]any{"id": "child", "prototypeId": "plain", "parentIndex": 0}},
		"inputs": map[string]any{"actors": []any{map[string]any{"id": "who", "name": "who"}}, "variables": []any{map[string]any{"id": "score", "name": "score", "type": "number"}}, "signals": []any{map[string]any{"id": "ping", "name": "ping", "type": "none"}}, "portals": []any{map[string]any{"id": "exit", "name": "exit"}}}, "logic": private}
	context["behavior"] = map[string]any{"version": 2, "logic": base, "projectFunctions": []any{}, "programs": []any{program}}
	start.Lifecycle = registryJSON(t, context)
	return start
}

func programTestRef(id string, generation int) map[string]any {
	return map[string]any{"session": "game", "levelId": "room", "actorId": id, "generation": generation}
}

func programTestState() map[string]any {
	return map[string]any{"variables": map[string]any{"level:score": 0}, "once": []any{}, "visible": map[string]any{}, "collision": map[string]any{}, "transforms": map[string]any{}, "instances": []any{}}
}

func programTestInstance() map[string]any {
	return map[string]any{"programId": "enemy", "root": programTestRef("rt_1_0", 1), "nodes": []any{map[string]any{"id": "root", "ref": programTestRef("rt_1_0", 1)}, map[string]any{"id": "child", "ref": programTestRef("rt_1_1", 1)}},
		"bindings": map[string]any{"actors": map[string]any{"who": programTestRef("hero", 0)}, "variables": map[string]any{"score": map[string]any{"instance": nil, "key": "level:score"}}, "signals": map[string]any{"ping": map[string]any{"instance": nil, "name": "ping"}}, "portals": map[string]any{"exit": map[string]any{"levelId": "next"}}},
		"started":  true, "variables": map[string]any{"level:health": 10, "level:target": nil, "entity:child:alive": true}, "once": []any{"start"}}
}

func programTestRegistry(t *testing.T, v *FrameValidator) *ActorRegistry {
	t.Helper()
	snapshot := v.previous.Snapshot()
	snapshot.Revision, snapshot.NextGeneration = 1, 2
	snapshot.Actors = append(snapshot.Actors, ActorRegistryActor{"rt_1_0", 1, "plain", "", true}, ActorRegistryActor{"rt_1_1", 1, "plain", "rt_1_0", true})
	return registryParse(t, v.context, snapshot)
}

func programTestFrame(t *testing.T, registry *ActorRegistry) map[string]any {
	t.Helper()
	frame := lifecycleTestFrame(t, registry)
	state := programTestState()
	state["instances"] = []any{programTestInstance()}
	frame["logic"] = state
	return frame
}

func TestRuntimeProgramLibraryStrictWire(t *testing.T) {
	start := programTestStart(t)
	if _, err := ValidateStart(registryJSON(t, start)); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(map[string]any){
		"null library":                      func(b map[string]any) { b["programs"] = nil },
		"version one cannot carry programs": func(b map[string]any) { b["version"] = 1 },
		"unsupported version":               func(b map[string]any) { b["version"] = 3 },
		"raw code":                          func(b map[string]any) { b["programs"].([]any)[0].(map[string]any)["source"] = "eval('x')" },
		"unknown prototype": func(b map[string]any) {
			b["programs"].([]any)[0].(map[string]any)["nodes"].([]any)[0].(map[string]any)["prototypeId"] = "missing"
		},
		"null input": func(b map[string]any) {
			b["programs"].([]any)[0].(map[string]any)["inputs"].(map[string]any)["actors"] = nil
		},
		"duplicate input across kinds": func(b map[string]any) {
			b["programs"].([]any)[0].(map[string]any)["inputs"].(map[string]any)["actors"].([]any)[0].(map[string]any)["id"] = "score"
		},
		"private game variable": func(b map[string]any) {
			b["programs"].([]any)[0].(map[string]any)["logic"].(map[string]any)["variables"].([]any)[0].(map[string]any)["scope"] = "game"
		},
		"template actor cannot capture ref": func(b map[string]any) {
			b["programs"].([]any)[0].(map[string]any)["logic"].(map[string]any)["variables"].([]any)[1].(map[string]any)["initial"] = programTestRef("hero", 0)
		},
		"duplicate program": func(b map[string]any) { b["programs"] = append(b["programs"].([]any), b["programs"].([]any)[0]) },
		"root parent": func(b map[string]any) {
			b["programs"].([]any)[0].(map[string]any)["nodes"].([]any)[0].(map[string]any)["parentIndex"] = 1
		},
		"self parent": func(b map[string]any) {
			b["programs"].([]any)[0].(map[string]any)["nodes"].([]any)[1].(map[string]any)["parentIndex"] = 1
		},
		"raw portal": func(b map[string]any) {
			b["programs"].([]any)[0].(map[string]any)["nodes"].([]any)[0].(map[string]any)["portal"] = map[string]any{"levelId": "next"}
		},
		"portal on nongate": func(b map[string]any) {
			b["programs"].([]any)[0].(map[string]any)["nodes"].([]any)[0].(map[string]any)["portal"] = map[string]any{"levelId": "binding:exit"}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			m := lifecycleTestMap(t, start)
			mutate(m["lifecycle"].(map[string]any)["behavior"].(map[string]any))
			if _, err := ValidateStart(registryJSON(t, m)); err == nil {
				t.Fatal("accepted invalid library")
			}
		})
	}
	// An unused template library does not consume live declaration budgets.
	m := lifecycleTestMap(t, start)
	b := m["lifecycle"].(map[string]any)["behavior"].(map[string]any)
	programs := []any{}
	for index := 0; index < 64; index++ {
		p := lifecycleTestMap(t, b["programs"].([]any)[0])
		p["id"] = fmt.Sprintf("p%d", index)
		programs = append(programs, p)
	}
	b["programs"] = programs
	if _, err := ValidateStart(registryJSON(t, m)); err != nil {
		t.Fatal("template/live budgets conflated", err)
	}
	programs = append(programs, programs[0])
	b["programs"] = programs
	if _, err := ValidateStart(registryJSON(t, m)); err == nil {
		t.Fatal("accepted 65 templates")
	}
}

func TestRuntimeProgramSnapshotStrictAndAtomic(t *testing.T) {
	start := programTestStart(t)
	cases := map[string]func(map[string]any){
		"missing instances":     func(f map[string]any) { delete(f["logic"].(map[string]any), "instances") },
		"null instances":        func(f map[string]any) { f["logic"].(map[string]any)["instances"] = nil },
		"missing logic":         func(f map[string]any) { delete(f, "logic") },
		"unknown program":       func(f map[string]any) { testInstance(f)["programId"] = "unknown" },
		"authored root":         func(f map[string]any) { testInstance(f)["root"] = programTestRef("hero", 0) },
		"wrong root generation": func(f map[string]any) { testInstance(f)["root"] = programTestRef("rt_1_0", 2) },
		"null node ref":         func(f map[string]any) { testInstance(f)["nodes"].([]any)[1].(map[string]any)["ref"] = nil },
		"wrong node index": func(f map[string]any) {
			testInstance(f)["nodes"].([]any)[1].(map[string]any)["ref"] = programTestRef("rt_1_0", 1)
		},
		"wrong node local ID":      func(f map[string]any) { testInstance(f)["nodes"].([]any)[1].(map[string]any)["id"] = "other" },
		"undeclared variable":      func(f map[string]any) { testInstance(f)["variables"].(map[string]any)["level:extra"] = 1 },
		"missing private variable": func(f map[string]any) { delete(testInstance(f)["variables"].(map[string]any), "level:health") },
		"wrong private scalar":     func(f map[string]any) { testInstance(f)["variables"].(map[string]any)["level:health"] = nil },
		"unknown once rule":        func(f map[string]any) { testInstance(f)["once"] = []any{"other"} },
		"duplicate once":           func(f map[string]any) { testInstance(f)["once"] = []any{"start", "start"} },
		"started type":             func(f map[string]any) { testInstance(f)["started"] = 0 },
		"unknown input": func(f map[string]any) {
			testInstance(f)["bindings"].(map[string]any)["actors"].(map[string]any)["other"] = nil
		},
		"missing binding group":      func(f map[string]any) { delete(testInstance(f)["bindings"].(map[string]any), "portals") },
		"local alias":                func(f map[string]any) { testVariableAlias(f)["key"] = "local:score" },
		"binding alias":              func(f map[string]any) { testVariableAlias(f)["key"] = "binding:score" },
		"wrong alias declaration":    func(f map[string]any) { testVariableAlias(f)["key"] = "level:missing" },
		"live raw actor alias owner": func(f map[string]any) { testVariableAlias(f)["instance"] = programTestRef("hero", 0) },
		"future alias":               func(f map[string]any) { testVariableAlias(f)["instance"] = programTestRef("rt_2_0", 2) },
		"foreign alias": func(f map[string]any) {
			ref := programTestRef("rt_1_0", 1)
			ref["levelId"] = "other"
			testVariableAlias(f)["instance"] = ref
		},
		"missing nullable owner field": func(f map[string]any) { delete(testVariableAlias(f), "instance") },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			v, err := NewFrameValidator(start)
			if err != nil {
				t.Fatal(err)
			}
			registry := programTestRegistry(t, v)
			f := programTestFrame(t, registry)
			mutate(f)
			previous, instances := v.previous, v.instances
			if err := v.Validate(registryJSON(t, f)); err == nil {
				t.Fatal("accepted invalid snapshot")
			}
			if v.previous != previous || !reflect.DeepEqual(v.instances, instances) {
				t.Fatal("rejection advanced accepted state")
			}
		})
	}
}

func testInstance(frame map[string]any) map[string]any {
	return frame["logic"].(map[string]any)["instances"].([]any)[0].(map[string]any)
}
func testVariableAlias(frame map[string]any) map[string]any {
	return testInstance(frame)["bindings"].(map[string]any)["variables"].(map[string]any)["score"].(map[string]any)
}

func TestRuntimeProgramRestoreAndTransitions(t *testing.T) {
	start := programTestStart(t)
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	registry := programTestRegistry(t, v)
	frame := programTestFrame(t, registry)
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(map[string]any){
		"remove live instance": func(f map[string]any) { f["logic"].(map[string]any)["instances"] = []any{} },
		"started rollback":     func(f map[string]any) { testInstance(f)["started"] = false },
		"binding mutation": func(f map[string]any) {
			testInstance(f)["bindings"].(map[string]any)["actors"].(map[string]any)["who"] = nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			bad := lifecycleTestMap(t, frame)
			mutate(bad)
			if err := v.Validate(registryJSON(t, bad)); err == nil {
				t.Fatal("accepted invalid instance transition")
			}
		})
	}
	// Destroy a private child, retaining its exact weak node ref; entity state is removed.
	snapshot := registry.Snapshot()
	snapshot.Revision = 2
	snapshot.Actors = snapshot.Actors[:len(snapshot.Actors)-1]
	registry = registryParse(t, v.context, snapshot)
	frame = programTestFrame(t, registry)
	delete(testInstance(frame)["variables"].(map[string]any), "entity:child:alive")
	testInstance(frame)["variables"].(map[string]any)["level:target"] = programTestRef("rt_1_1", 1)
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal("dead child ref should survive", err)
	}
	// Portal snapshots and frame state must describe exactly the same closure.
	frame["portal"] = map[string]any{"levelId": "next"}
	frame["visit"] = map[string]any{"hidden": []any{}, "remaining": nil, "logic": frame["logic"], "lifecycle": lifecycleTestVisit(t, registry)}
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal(err)
	}
	bad := lifecycleTestMap(t, frame)
	bad["visit"].(map[string]any)["logic"].(map[string]any)["variables"].(map[string]any)["level:score"] = 1
	if err := v.Validate(registryJSON(t, bad)); err == nil {
		t.Fatal("accepted divergent portal closure")
	}
	context := lifecycleTestMap(t, start.Lifecycle)
	context["visit"] = lifecycleTestVisit(t, registry)
	start.Lifecycle = registryJSON(t, context)
	scene := lifecycleTestMap(t, start.Scene)
	scene["visit"] = map[string]any{"hidden": []any{}, "remaining": nil, "logic": frame["logic"]}
	start.Scene = registryJSON(t, scene)
	restored, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal("restore failed", err)
	}
	if !reflect.DeepEqual(restored.instances, v.instances) {
		t.Fatal("restored closure identity changed")
	}
	if err := restored.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal("restored first frame failed", err)
	}
	before := registryJSON(t, start)
	bad = lifecycleTestMap(t, start)
	delete(bad["scene"].(map[string]any)["visit"].(map[string]any), "logic")
	if _, err := ValidateStart(registryJSON(t, bad)); err == nil {
		t.Fatal("accepted restore without program state")
	}
	if !bytes.Equal(before, registryJSON(t, start)) {
		t.Fatal("validation mutated caller start")
	}
	for _, owner := range []string{"scene", "lifecycle"} {
		bad = lifecycleTestMap(t, start)
		delete(bad[owner].(map[string]any), "visit")
		if _, err := ValidateStart(registryJSON(t, bad)); err == nil {
			t.Fatal("accepted partial program restore without", owner, "visit")
		}
	}
}

func TestRuntimeProgramWeakBindingsAndLiveBudgets(t *testing.T) {
	start := programTestStart(t)
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	registry := programTestRegistry(t, v)
	frame := programTestFrame(t, registry)
	// Actor values may be foreign or dead. Canonical addresses may only name a
	// root in this visit; a dead owner stays unreadable without inventing its type.
	testInstance(frame)["bindings"].(map[string]any)["actors"].(map[string]any)["who"] = map[string]any{"session": "old", "levelId": "other", "actorId": "gone", "generation": 99}
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal(err)
	}
	m := lifecycleTestMap(t, start)
	b := m["lifecycle"].(map[string]any)["behavior"].(map[string]any)
	private := b["programs"].([]any)[0].(map[string]any)["logic"].(map[string]any)
	variables := []any{}
	for n := 0; n < 128; n++ {
		variables = append(variables, programTestVariable(fmt.Sprintf("v%d", n), "number", 0))
	}
	private["variables"] = variables
	var bounded Start
	_ = json.Unmarshal(registryJSON(t, m), &bounded)
	v, err = NewFrameValidator(bounded)
	if err != nil {
		t.Fatal("unused template must not use live budget", err)
	}
	registry = programTestRegistry(t, v)
	frame = programTestFrame(t, registry)
	values := map[string]any{}
	for n := 0; n < 128; n++ {
		values[fmt.Sprintf("level:v%d", n)] = 0
	}
	testInstance(frame)["variables"] = values
	if err := v.Validate(registryJSON(t, frame)); err == nil {
		t.Fatal("accepted base + live instance variables over 128")
	}
}

func TestRuntimeProgramCanonicalAliasesAndSignalNames(t *testing.T) {
	for _, name := range []string{"ping", "local:ping", "binding:ping"} {
		t.Run(name, func(t *testing.T) {
			start := programTestStart(t)
			context := lifecycleTestMap(t, start.Lifecycle)
			base := context["behavior"].(map[string]any)["logic"].(map[string]any)
			// A payload-free channel can be mentioned only in the binding between
			// two private programs, without a base emit or subscription.
			base["rules"] = []any{map[string]any{"id": "connect", "name": "connect", "event": map[string]any{"type": "start"}, "conditions": []any{}, "actions": []any{map[string]any{"type": "spawnProgram", "programId": "enemy", "bindings": map[string]any{"actors": map[string]any{"who": nil}, "variables": map[string]any{"score": "level:score"}, "signals": map[string]any{"ping": name}, "portals": map[string]any{"exit": map[string]any{"levelId": "next"}}}}}, "once": false}}
			start.Lifecycle = registryJSON(t, context)
			v, err := NewFrameValidator(start)
			if err != nil {
				t.Fatal(err)
			}
			frame := programTestFrame(t, programTestRegistry(t, v))
			testInstance(frame)["bindings"].(map[string]any)["signals"].(map[string]any)["ping"].(map[string]any)["name"] = name
			if err := v.Validate(registryJSON(t, frame)); err != nil {
				t.Fatal("valid base signal name was rejected", err)
			}
		})
	}
	start := programTestStart(t)
	for _, target := range []string{"hero", "anchor", "gone"} {
		t.Run("requires "+target, func(t *testing.T) {
			context := lifecycleTestMap(t, start.Lifecycle)
			context["behavior"].(map[string]any)["programs"].([]any)[0].(map[string]any)["inputs"].(map[string]any)["actors"].([]any)[0].(map[string]any)["requires"] = []any{"controller"}
			configured := start
			configured.Lifecycle = registryJSON(t, context)
			v, err := NewFrameValidator(configured)
			if err != nil {
				t.Fatal(err)
			}
			frame := programTestFrame(t, programTestRegistry(t, v))
			testInstance(frame)["bindings"].(map[string]any)["actors"].(map[string]any)["who"] = programTestRef(target, 0)
			err = v.Validate(registryJSON(t, frame))
			if (err != nil) != (target == "anchor") {
				t.Fatal("live capability / dead weak binding policy", target, err)
			}
		})
	}
	// A dead private owner remains an unreadable canonical address. Its former
	// declarations cannot be reconstructed from a missing live instance.
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := v.previous.Snapshot()
	snapshot.Revision = 3
	snapshot.NextGeneration = 3
	snapshot.Actors = append(snapshot.Actors, ActorRegistryActor{"rt_2_0", 2, "plain", "", true}, ActorRegistryActor{"rt_2_1", 2, "plain", "rt_2_0", true})
	registry := registryParse(t, v.context, snapshot)
	frame := programTestFrame(t, registry)
	instance := testInstance(frame)
	instance["root"] = programTestRef("rt_2_0", 2)
	for index, node := range instance["nodes"].([]any) {
		node.(map[string]any)["ref"] = programTestRef(fmt.Sprintf("rt_2_%d", index), 2)
	}
	testVariableAlias(frame)["instance"] = programTestRef("rt_1_0", 1)
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal("dead owner alias rejected", err)
	}
	bad := lifecycleTestMap(t, frame)
	testVariableAlias(bad)["key"] = "game:score"
	if err := v.programs.validateBindings(registryJSON(t, testInstance(bad)["bindings"]), v.programs.programs["enemy"], registry, v.instances); err == nil {
		t.Fatal("dead private owner cannot own game slots")
	}
}

func TestRuntimeProgramOwnershipCannotBeInventedAfterSpawn(t *testing.T) {
	v, err := NewFrameValidator(programTestStart(t))
	if err != nil {
		t.Fatal(err)
	}
	registry := programTestRegistry(t, v)
	frame := lifecycleTestFrame(t, registry)
	frame["logic"] = programTestState()
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal(err)
	}
	if err := v.Validate(registryJSON(t, programTestFrame(t, registry))); err == nil {
		t.Fatal("existing raw spawn adopted private ownership without a new generation")
	}
	v, err = NewFrameValidator(programTestStart(t))
	if err != nil {
		t.Fatal(err)
	}
	snapshot := programTestRegistry(t, v).Snapshot()
	snapshot.Actors = append(snapshot.Actors, ActorRegistryActor{"rt_1_2", 1, "plain", "rt_1_0", true})
	registry = registryParse(t, v.context, snapshot)
	if err := v.Validate(registryJSON(t, programTestFrame(t, registry))); err == nil {
		t.Fatal("program generation hid extra raw-spawn node")
	}
}

func TestRuntimeProgramRejectsReorderedInstanceSnapshot(t *testing.T) {
	start := programTestStart(t)
	v, err := NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := programTestRegistry(t, v).Snapshot()
	snapshot.Revision, snapshot.NextGeneration = 2, 3
	snapshot.Actors = append(snapshot.Actors, ActorRegistryActor{"rt_2_0", 2, "plain", "", true}, ActorRegistryActor{"rt_2_1", 2, "plain", "rt_2_0", true})
	registry := registryParse(t, v.context, snapshot)
	frame := programTestFrame(t, registry)
	second := lifecycleTestMap(t, programTestInstance())
	second["root"] = programTestRef("rt_2_0", 2)
	for index, node := range second["nodes"].([]any) {
		node.(map[string]any)["ref"] = programTestRef(fmt.Sprintf("rt_2_%d", index), 2)
	}
	frame["logic"].(map[string]any)["instances"] = []any{programTestInstance(), second}
	if err := v.Validate(registryJSON(t, frame)); err != nil {
		t.Fatal("creation-ordered snapshot rejected", err)
	}
	frame["logic"].(map[string]any)["instances"] = []any{second, programTestInstance()}
	t.Run("frame", func(t *testing.T) {
		if err := v.Validate(registryJSON(t, frame)); err == nil {
			t.Fatal("reordered instance frame changed rule execution order")
		}
	})
	t.Run("restore", func(t *testing.T) {
		context := lifecycleTestMap(t, start.Lifecycle)
		context["visit"] = lifecycleTestVisit(t, registry)
		start.Lifecycle = registryJSON(t, context)
		scene := lifecycleTestMap(t, start.Scene)
		scene["visit"] = map[string]any{"hidden": []any{}, "remaining": nil, "logic": frame["logic"]}
		start.Scene = registryJSON(t, scene)
		if _, err := ValidateStart(registryJSON(t, start)); err == nil {
			t.Fatal("reordered restored instances changed rule execution order")
		}
	})
}
