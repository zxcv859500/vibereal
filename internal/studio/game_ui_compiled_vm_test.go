package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/dop251/goja"
)

// The actual Go compiler feeds the bundled validator/interpreter/Cannon code.
// This is a CPU integration boundary, not native wire5, a renderer, or an app.
func gameUICompileVM(t *testing.T) *goja.Runtime {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	vm := goja.New()
	context.AfterFunc(ctx, func() { vm.Interrupt(ctx.Err()) })
	vm.Set("encodeUTF8", func(s string) goja.ArrayBuffer { return vm.NewArrayBuffer([]byte(s)) })
	if _, err := vm.RunString(`globalThis.window=globalThis;globalThis.self=globalThis;
		globalThis.structuredClone=x=>JSON.parse(JSON.stringify(x));
		globalThis.TextEncoder=class {encode(s=""){return new Uint8Array(encodeUTF8(String(s)));}};
		globalThis.console={log(){},warn(){},error(){},info(){},debug(){}};
		if(!Object.hasOwn)Object.hasOwn=(o,k)=>Object.prototype.hasOwnProperty.call(o,k);`); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"scene/transforms.js", "scene/value_types.js", "scene/components.js", "scene/format.js", "scene/runtime_programs.js", "vendor/cannon.min.js", "physics.js", "runtime/actors.js", "runtime/simulation_lifecycle.js", "runtime/behavior.js", "runtime/simulation.js", "game-ui/layout.js", "game-ui/runtime.js"} {
		source, err := os.ReadFile("../../web/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := vm.RunScript(name, string(source)); err != nil {
			t.Fatal(name, err)
		}
	}
	return vm
}

func TestGameUICompiledGojaVisit(t *testing.T) {
	for _, version := range []int{0, 1, 2} {
		for _, terminal := range []bool{false, true} {
			if version == 0 && terminal {
				continue
			}
			t.Run(fmt.Sprintf("world%d_terminal%t", version, terminal), func(t *testing.T) {
				p := uiCompileProject(t)
				p.UI.Images = []GameUIImage{}
				screen := &p.UI.Screens[0]
				nodes := make([]GameUINode, 0, len(screen.Nodes))
				for _, node := range screen.Nodes {
					if node.Type != "image" {
						nodes = append(nodes, node)
					}
				}
				screen.Nodes = nodes
				p.ProjectFunctions = []LogicFunction{{ID: "create", Name: "Create", Parameters: []LogicParameter{}, Locals: []LogicLocal{}, ReturnType: "void", Actions: []LogicAction{{Type: "spawn", PrefabID: "enemy", Bindings: authoringBindings()}}}}
				uiActionButton(t, screen).OnClick.Actions = []LogicAction{{Type: "call", Scope: "project", Function: "create", Arguments: []LogicArgument{}}, {Type: "message", Text: json.RawMessage(`{"kind":"operation","op":"concat","args":["UI ","executed"]}`)}}
				if version != 0 {
					value := json.RawMessage(`3`)
					if version == 2 {
						value = json.RawMessage(`{"kind":"operation","op":"add","args":[1,2]}`)
					}
					actions := []LogicAction{{Type: "add", Variable: "level:n", Value: value}}
					if terminal {
						actions = []LogicAction{{Type: "win", Text: json.RawMessage(`"world won"`)}, {Type: "message", Text: json.RawMessage(`"world continued"`)}}
					}
					p.Levels[0].Scene.Logic = &GameplayLogic{Version: version, Variables: []LogicVariable{{ID: "n", Name: "n", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)}}, Rules: []LogicRule{authoringRule("worldStart", actions...)}}
					if version == 2 {
						p.Levels[0].Scene.Logic.Signals = []LogicSignal{}
					}
				}
				before := gameUITestJSON(t, p)
				compiled, _ := uiCompileRead(t, p, "a")
				if !bytes.Equal(before, gameUITestJSON(t, p)) {
					t.Fatal("compiler changed authored project")
				}
				scene, err := json.Marshal(compiled.Scene)
				if err != nil {
					t.Fatal(err)
				}
				seed, err := seedRuntimeVisit(scene, json.RawMessage(`[]`), "ui-goja", "a", compiled)
				if err != nil {
					t.Fatal(err)
				}
				input, err := json.Marshal(fields{"scene": compiled.Scene, "behavior": compiled.Behavior, "prototypes": compiled.Prototypes, "config": seed.config, "ui": p.UI})
				if err != nil {
					t.Fatal(err)
				}
				vm := gameUICompileVM(t)
				vm.Set("inputJSON", string(input))
				output, err := vm.RunString(`JSON.stringify((()=>{
  const input=JSON.parse(inputJSON),scene=VibeEngine.validate(input.scene,[]);
  const program=VibeRuntimePrograms.validate(input.behavior,scene.objects,input.prototypes);
  const make=visit=>VibeSimulation.create({...scene,logic:program.logic,...(visit?{visit}:{})},[],program.projectFunctions,
    {config:input.config,prototypes:input.prototypes,programs:program.programs,...(visit?{visit:visit.lifecycle}:{})},{deferStart:true});
  const first=make(),ui=VibeGameUIRuntime.create({ui:input.ui,imageSizes:{},levelId:'a',visitEpoch:'goja-visit',resourceRevision:1,phase:'title',compiledActions:program.uiActions},first);
  let second,third;
  try{
    const frame=ui.snapshot(1280,720,1),projection=frame.ui.projections[0],button=projection.nodes.find(n=>n.type==='button');
    const command={seq:1,kind:'activate',visitEpoch:'goja-visit',resourceRevision:1,frame:frame.ui.frame,viewportRevision:1,screenId:projection.screenId,nodeId:button.id,x:button.rect[0]+1,y:button.rect[1]+1};
    const ack=ui.apply(command),retry=ui.apply(command),paused=first.snapshot();
    if(ack.status!=='applied'||JSON.stringify(ack)!==JSON.stringify(retry)||first.isStarted()||paused.logic.instances.length!==1||paused.logic.instances[0].started||paused.logic.instances[0].variables['level:health']!==10||paused.status.message!=='UI executed')throw Error('compiled UI/deferred execution boundary');
    const saved=first.visitSnapshot();ui.dispose();second=make(saved);
    if(JSON.stringify(second.snapshot().logic)!==JSON.stringify(saved.logic))throw Error('legacy/program visit restore');
    second.start();const after=second.snapshot(),again=second.visitSnapshot();second.dispose();third=make(again);third.start();
    return {dialect:program.logic.version,instances:after.logic.instances.length,health:after.logic.instances[0].variables['level:health'],restoredHealth:third.snapshot().logic.instances[0].variables['level:health'],worldStarts:after.logic.variables['level:n']||0,message:after.status.message};
  }finally{third?.dispose();second?.dispose();ui.dispose();}
})())`)
				if err != nil {
					t.Fatal(err)
				}
				var result struct {
					Dialect, Instances, Health, RestoredHealth, WorldStarts int
					Message                                                 string
				}
				if err := json.Unmarshal([]byte(output.String()), &result); err != nil {
					t.Fatal(err)
				}
				wantDialect, wantStarts := version, 0
				if version == 0 {
					wantDialect = 1
				} else if !terminal {
					wantStarts = 3
				}
				if result.Dialect != wantDialect || result.Instances != 1 || result.Health != 9 || result.RestoredHealth != 9 || result.WorldStarts != wantStarts || terminal && result.Message != "world continued" {
					t.Fatalf("compiler3/runtime UI/visit result: %+v", result)
				}
			})
		}
	}
}
