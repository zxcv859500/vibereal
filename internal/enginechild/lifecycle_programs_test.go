package enginechild

import (
	"bytes"
	"os"
	"testing"

	"github.com/dop251/goja"

	"vibereal.studio/editor/internal/enginewire"
)

func programStartFixture(t *testing.T) enginewire.Start {
	t.Helper()
	raw, err := os.ReadFile("testdata/lifecycle_programs_start.json")
	if err != nil {
		t.Fatal(err)
	}
	start, err := enginewire.ValidateStart(raw)
	if err != nil {
		t.Fatal(err)
	}
	return start
}

func programCompletedFrame(t *testing.T, pipe *lifecyclePipe, validator *enginewire.FrameValidator) map[string]any {
	t.Helper()
	for range 90 {
		raw, frame := lifecycleFrame(t, pipe, validator)
		if bytes.Equal(frame.Logic.Variables["level:complete"], []byte("true")) {
			return lifecycleDocument(t, raw)
		}
	}
	t.Fatal("private program fixture never completed")
	return nil
}

func assertPrivateClosure(t *testing.T, frame map[string]any) {
	t.Helper()
	logic := frame["logic"].(map[string]any)
	variables := logic["variables"].(map[string]any)
	if variables["level:score"] != float64(2) || variables["level:received"] != float64(2) {
		t.Fatal("external variable/signal aliases were not shared:", variables)
	}
	instances := logic["instances"].([]any)
	if len(instances) != 1 {
		t.Fatalf("destroyed closure survived: %v", instances)
	}
	instance := instances[0].(map[string]any)
	private := instance["variables"].(map[string]any)
	if instance["programId"] != "enemy" || instance["started"] != true || private["level:count"] != float64(2) || private["entity:child:alive"] != true {
		t.Fatal("private state or once isolation failed", instance)
	}
	ref := private["level:chosen"].(map[string]any)
	if ref["actorId"] != "rt_2_1" || ref["generation"] != float64(2) {
		t.Fatal("private/project actor return lost instance ownership", ref)
	}
	if len(instance["once"].([]any)) != 1 || instance["once"].([]any)[0] != "start" {
		t.Fatal("private once was not saved", instance)
	}
	if instance["bindings"].(map[string]any)["variables"].(map[string]any)["score"].(map[string]any)["instance"] != nil {
		t.Fatal("base variable alias lost its canonical owner")
	}
}

func TestPrivateProgramsChildPipeClosuresAndRestore(t *testing.T) {
	start := programStartFixture(t)
	before := lifecycleJSON(t, start)
	validator, err := enginewire.NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	pipe := startLifecyclePipe(t, start)
	pipe.ready()
	frame := programCompletedFrame(t, pipe, validator)
	assertPrivateClosure(t, frame)
	visit := frame["visit"].(map[string]any)
	context := lifecycleDocument(t, start.Lifecycle)
	context["visit"] = visit["lifecycle"]
	start.Lifecycle = lifecycleJSON(t, context)
	scene := lifecycleDocument(t, start.Scene)
	scene["visit"] = map[string]any{"hidden": visit["hidden"], "remaining": visit["remaining"], "logic": visit["logic"]}
	start.Scene = lifecycleJSON(t, scene)
	start.VisitEpoch = "visit_again"
	start.ResourceRevision = 2
	restored, err := enginewire.NewFrameValidator(start)
	if err != nil {
		t.Fatal(err)
	}
	second := startLifecyclePipe(t, start)
	second.ready()
	next := programCompletedFrame(t, second, restored)
	assertPrivateClosure(t, next)
	if next["portal"] != nil {
		t.Fatal("base/private start replayed after restore")
	}
	if !bytes.Equal(before, lifecycleJSON(t, programStartFixture(t))) {
		t.Fatal("runtime changed authored fixture")
	}
}

func TestPrivateProgramsChildRejectsExecutableOrUnboundASTBeforeReady(t *testing.T) {
	for name, mutate := range map[string]func(map[string]any){
		"unknown action": func(program map[string]any) {
			program["logic"].(map[string]any)["rules"].([]any)[0].(map[string]any)["actions"] = []any{map[string]any{"type": "eval", "source": "process.exit(0)"}}
		},
		"missing actor binding declaration": func(program map[string]any) {
			program["logic"].(map[string]any)["functions"].([]any)[0].(map[string]any)["actions"] = []any{map[string]any{"type": "return", "value": map[string]any{"kind": "actor", "actor": "binding:missing"}}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			start := programStartFixture(t)
			context := lifecycleDocument(t, start.Lifecycle)
			program := context["behavior"].(map[string]any)["programs"].([]any)[0].(map[string]any)
			mutate(program)
			start.Lifecycle = lifecycleJSON(t, context)
			// Shape validation intentionally does not execute/interpret AST. The actual
			// child validates it before ready, rather than after a partly built world.
			if _, err := enginewire.ValidateStart(lifecycleJSON(t, start)); err != nil {
				t.Fatal("test did not reach semantic boundary", err)
			}
			pipe := startLifecyclePipe(t, start)
			packet, err := enginewire.ParsePacket(pipe.next())
			if err != nil || packet.Type != "error" {
				t.Fatal("invalid AST reached ready", packet, err)
			}
		})
	}
}

func TestPrivateProgramFixtureIsDataOnly(t *testing.T) {
	start := programStartFixture(t)
	vm, err := newVM(t.Context(), os.DirFS("../../web"), "scene/transforms.js", "scene/components.js", "scene/format.js", "scene/runtime_programs.js")
	if err != nil {
		t.Fatal(err)
	}
	check, err := function(vm, `s=>{const start=JSON.parse(s),compiled=start.lifecycle.behavior;
		let rejected=false;try{VibeEngine.validate({...start.scene,logic:compiled.logic},compiled.projectFunctions);}catch(_){rejected=true;}
		if(!rejected)throw new Error('private AST entered the public authoring boundary');
		const result=VibeRuntimePrograms.validate(compiled,start.scene.objects,start.lifecycle.prototypes);
		return result.programs.length===1&&result.logic.version===7;}`)
	if err != nil {
		t.Fatal(err)
	}
	value, err := check(goja.Undefined(), vm.ToValue(string(lifecycleJSON(t, start))))
	if err != nil || !value.ToBoolean() {
		t.Fatal("private compiled data lost its separate validated boundary", err)
	}
}
