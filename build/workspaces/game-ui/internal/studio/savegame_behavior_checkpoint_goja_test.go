package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/dop251/goja"
)

// Real Go compiler outputs feed two independent Goja interpreters. The adapter
// has real actor/behavior transactions but no Simulation, physics or UI runtime.
// A successful component continuation is not permission to activate a world.
func TestSavegameBehaviorCheckpointActualCompiledGoja(t *testing.T) {
	t.Run("nested-locals-lossless-values", func(t *testing.T) {
		p := savegameBehaviorProject()
		logic := p.Levels[0].Scene.Logic
		logic.Variables = []LogicVariable{
			{ID: "starts", Name: "Starts", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)},
			{ID: "zero", Name: "Zero", Scope: "level", Type: "number", Initial: json.RawMessage(`1`)},
			{ID: "text", Name: "Text", Scope: "level", Type: "string", Initial: json.RawMessage(`""`)},
			{ID: "result", Name: "Result", Scope: "level", Type: "string", Initial: json.RawMessage(`""`)},
		}
		inner := LogicFunction{ID: "inner", Name: "Inner", ReturnType: "string", Parameters: []LogicParameter{{ID: "text", Name: "Text", Type: "string"}}, Locals: []LogicLocal{{ID: "saved", Name: "Saved", Type: "string", Initial: json.RawMessage(`""`)}}, Actions: []LogicAction{
			{Type: "set", Variable: "local:saved", Value: json.RawMessage(`{"kind":"parameter","parameter":"text"}`)},
			{Type: "wait", Seconds: json.RawMessage(`0`)},
			{Type: "return", Value: json.RawMessage(`{"kind":"variable","variable":"local:saved"}`)},
		}}
		outer := LogicFunction{ID: "outer", Name: "Outer", ReturnType: "string", Parameters: []LogicParameter{{ID: "text", Name: "Text", Type: "string"}}, Locals: []LogicLocal{{ID: "answer", Name: "Answer", Type: "string", Initial: json.RawMessage(`""`)}}, Actions: []LogicAction{
			{Type: "call", Scope: "project", Function: "inner", Arguments: []LogicArgument{{Parameter: "text", Value: json.RawMessage(`{"kind":"parameter","parameter":"text"}`)}}, Result: "local:answer"},
			{Type: "return", Value: json.RawMessage(`{"kind":"variable","variable":"local:answer"}`)},
		}}
		p.ProjectFunctions = []LogicFunction{inner}
		logic.Functions = []LogicFunction{outer}
		start := authoringRule("start",
			LogicAction{Type: "add", Variable: "level:starts", Value: json.RawMessage(`1`)},
			LogicAction{Type: "set", Variable: "level:zero", Value: json.RawMessage(`{"kind":"operation","op":"multiply","args":[0,-1]}`)},
			LogicAction{Type: "set", Variable: "level:text", Value: json.RawMessage(`{"kind":"property","property":"actor.name","target":{"kind":"actor","actor":"a"}}`)},
			LogicAction{Type: "call", Function: "outer", Arguments: []LogicArgument{{Parameter: "text", Value: json.RawMessage(`{"kind":"variable","variable":"level:text"}`)}}, Result: "level:result"},
		)
		start.Once = true
		logic.Rules = []LogicRule{start}
		control, fresh := savegameBehaviorFork(t, p, `env.tick(0); check(Object.is(env.behavior.state.variables['level:zero'],-0),'source negative zero');`)
		savegameBehaviorRun(t, fresh, `check(Object.is(env.behavior.state.variables['level:zero'],-0),'restored negative zero'); check(env.behavior.state.variables['level:result']==='','hydrate resumed zero wait');`)
		savegameBehaviorSameStep(t, control, fresh, `env.tick(0)`)
		savegameBehaviorRun(t, fresh, `check(env.behavior.state.variables['level:result']===strange,'UTF16 local/parameter/return changed'); check(env.behavior.state.variables['level:starts']===1,'start replayed'); check(env.observed.reads===0,'argument property reevaluated');`)
		savegameBehaviorSameStep(t, control, fresh, `env.tick(.2)`)
	})

	t.Run("compiled-program-dead-actor-parameter", func(t *testing.T) {
		p := savegameBehaviorProject()
		program := PrefabDefinition{ID: "worker", Name: "Worker", RootID: "root", Objects: []Object{savegameBehaviorObject("root"), savegameBehaviorObject("child")}, Inputs: authoringInputs(), Logic: emptyRuntimeLogic()}
		program.Objects[1].ParentID = "root"
		program.Logic.Variables = []LogicVariable{
			{ID: "held", Name: "Held", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)},
			{ID: "alive", Name: "Alive", Scope: "level", Type: "boolean", Initial: json.RawMessage(`true`)},
		}
		start := authoringRule("start",
			LogicAction{Type: "call", Scope: "project", Function: "remember", Arguments: []LogicArgument{{Parameter: "who", Value: json.RawMessage(`{"kind":"actor","actor":"child"}`)}}, Result: "level:held"},
			LogicAction{Type: "set", Variable: "level:alive", Value: json.RawMessage(`{"kind":"property","property":"actor.exists","target":{"kind":"variable","variable":"level:held"}}`)},
		)
		start.Once = true
		program.Logic.Rules = []LogicRule{start}
		p.Prefabs = []PrefabDefinition{program}
		p.ProjectFunctions = []LogicFunction{{ID: "remember", Name: "Remember", ReturnType: "actor", Parameters: []LogicParameter{{ID: "who", Name: "Who", Type: "actor"}}, Locals: []LogicLocal{}, Actions: []LogicAction{
			{Type: "wait", Seconds: json.RawMessage(`0.1`)},
			{Type: "return", Value: json.RawMessage(`{"kind":"parameter","parameter":"who"}`)},
		}}}
		spawn := LogicAction{Type: "spawn", PrefabID: "worker", Bindings: authoringBindings()}
		worldStart := authoringRule("start", spawn, spawn)
		worldStart.Once = true
		p.Levels[0].Scene.Logic.Rules = []LogicRule{worldStart}
		control, fresh := savegameBehaviorFork(t, p, `check(program.programs.length===1&&program.logic.rules[0].actions.every(a=>a.type==='spawnProgram'),'Go compiler lowering not exercised'); env.tick(0); env.lifecycle.destroy(env.registry.reference('rt_1_1')); env.tick(.04); check(env.history.length===2,'actual compiled spawns missing');`)
		savegameBehaviorRun(t, fresh, `check(env.registry.snapshot().nextGeneration===3,'hydrate allocated a generation'); check(!env.registry.exists({session:'target',levelId:'a',actorId:'rt_1_1',generation:1}),'dead child resurrected');`)
		savegameBehaviorSameStep(t, control, fresh, `env.tick(.06)`)
		savegameBehaviorRun(t, fresh, `const instances=env.behavior.snapshot().instances; check(instances.length===2,'program instances lost'); check(instances[0].variables['level:alive']===false&&instances[1].variables['level:alive']===true,'captured parameter lifetime changed'); check(instances[0].variables['level:held'].session==='target'&&instances[0].variables['level:held'].generation===1,'dead parameter session/generation changed');`)
		savegameBehaviorSameStep(t, control, fresh, `env.tick(.2)`)
	})

	t.Run("compiled-ui-cancelled-queue-before-start", func(t *testing.T) {
		p := uiCompileProject(t)
		// The button refers to actors and a function owned by this level.
		p.UI.Screens[0].Levels = []string{"a"}
		p.Levels[0].Scene.Objects = []Object{savegameBehaviorObject("a"), savegameBehaviorObject("b")}
		p.Levels[0].Scene.Logic = emptyRuntimeLogic()
		logic := p.Levels[0].Scene.Logic
		logic.Variables = []LogicVariable{{ID: "starts", Name: "Starts", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)}}
		start := authoringRule("start", LogicAction{Type: "add", Variable: "level:starts", Value: json.RawMessage(`1`)})
		start.Once = true
		logic.Rules = []LogicRule{start}
		logic.Functions = []LogicFunction{{ID: "work", Name: "Work", ReturnType: "void", Parameters: []LogicParameter{{ID: "label", Name: "Label", Type: "string"}}, Locals: []LogicLocal{}, Actions: []LogicAction{
			{Type: "message", Text: json.RawMessage(`{"kind":"parameter","parameter":"label"}`)},
			{Type: "wait", Seconds: json.RawMessage(`0`)},
			{Type: "message", Text: json.RawMessage(`"done"`)},
		}}}
		uiActionButton(t, &p.UI.Screens[0]).OnClick.Actions = []LogicAction{
			{Type: "startTask", Name: "job", Target: json.RawMessage(`{"kind":"actor","actor":"a"}`), Function: "work", Arguments: []LogicArgument{{Parameter: "label", Value: json.RawMessage(`"cancelled"`)}}},
			{Type: "startTask", Name: "job", Target: json.RawMessage(`{"kind":"actor","actor":"b"}`), Function: "work", Arguments: []LogicArgument{{Parameter: "label", Value: json.RawMessage(`"live"`)}}},
		}
		control, fresh := savegameBehaviorFork(t, p, `env.dispatch(); env.lifecycle.setActive(env.registry.reference('a'),false); check(env.behavior.state.variables['level:starts']===0,'UI consumed start');`)
		savegameBehaviorRun(t, fresh, `check(env.behavior.state.variables['level:starts']===0,'prepare consumed start'); check(env.behavior.executionOrigins().flows.length===1,'cancelled task revived');`)
		savegameBehaviorSameStep(t, control, fresh, `env.tick(0)`)
		savegameBehaviorRun(t, fresh, `check(JSON.stringify(env.trace.map(a=>a.text))==='["live"]','cancelled queued task ran or FIFO changed');`)
		savegameBehaviorSameStep(t, control, fresh, `env.tick(0)`)
		savegameBehaviorRun(t, fresh, `check(JSON.stringify(env.trace.map(a=>a.text))==='["live","done"]','zero wait/task completion changed'); check(env.behavior.state.variables['level:starts']===1,'world start not exactly once');`)
	})
}

func savegameBehaviorObject(id string) Object {
	return Object{ID: id, Name: id, Type: "entity", Scale: 1, Components: &Components{Render: &RenderComponent{Shape: "box"}}}
}

func savegameBehaviorProject() GameProject {
	p := authoringProject()
	p.Levels[0].Scene.Objects = []Object{savegameBehaviorObject("a"), savegameBehaviorObject("b")}
	p.Levels[0].Scene.Logic = emptyRuntimeLogic()
	p.Prefabs = []PrefabDefinition{}
	return p
}

func savegameBehaviorBundle(t *testing.T, original json.RawMessage) []byte {
	t.Helper()
	basis, err := compileSavegameBasisInputs(original, "a")
	if err != nil {
		t.Fatal("fresh original basis compile:", err)
	}
	current, err := compileSavegameRuntime(original, "a")
	if err != nil {
		t.Fatal("fresh original runtime compile:", err)
	}
	input, err := json.Marshal(fields{"basis": basis, "scene": current.Compiled.Scene, "behavior": current.Compiled.Behavior, "prototypes": current.Compiled.Prototypes, "contentHash": current.ContentHash, "catalogHash": current.Origins.CatalogHash})
	if err != nil {
		t.Fatal(err)
	}
	return input
}

func savegameBehaviorVM(t *testing.T, input, saved []byte) *goja.Runtime {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	t.Cleanup(cancel)
	vm := goja.New()
	context.AfterFunc(ctx, func() { vm.Interrupt(ctx.Err()) })
	vm.Set("encodeUTF8", func(s string) goja.ArrayBuffer { return vm.NewArrayBuffer([]byte(s)) })
	savegameBehaviorRun(t, vm, `globalThis.window=globalThis; globalThis.self=globalThis; globalThis.structuredClone=x=>JSON.parse(JSON.stringify(x)); globalThis.TextEncoder=class {encode(s=""){return new Uint8Array(encodeUTF8(String(s)));}}; if(!Object.hasOwn)Object.hasOwn=(o,k)=>Object.prototype.hasOwnProperty.call(o,k);`)
	for _, name := range []string{"scene/transforms.js", "scene/components.js", "scene/format.js", "scene/runtime_programs.js", "runtime/actors.js", "runtime/checkpoint_identity.js", "runtime/checkpoint_codec.js", "runtime/behavior.js"} {
		source, err := os.ReadFile("../../web/" + name)
		if err != nil {
			t.Fatal(name, err)
		}
		if _, err := vm.RunScript(name, string(source)); err != nil {
			t.Fatal(name, err)
		}
	}
	vm.Set("compiledInputJSON", string(input))
	vm.Set("savedInputJSON", string(saved))
	savegameBehaviorRun(t, vm, savegameBehaviorHarness)
	return vm
}

func savegameBehaviorRun(t *testing.T, vm *goja.Runtime, code string) goja.Value {
	t.Helper()
	value, err := vm.RunString(code)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func savegameBehaviorFork(t *testing.T, p GameProject, prefix string) (*goja.Runtime, *goja.Runtime) {
	t.Helper()
	original := contentProjectBytes(t, p)
	before := bytes.Clone(original)
	input := savegameBehaviorBundle(t, original)
	control := savegameBehaviorVM(t, input, nil)
	source := savegameBehaviorVM(t, input, nil)
	savegameBehaviorRun(t, control, prefix)
	savegameBehaviorRun(t, source, prefix)
	pre := savegameBehaviorRun(t, source, `env.save()`).String()
	if again := savegameBehaviorRun(t, source, `env.save()`).String(); pre != again {
		t.Fatal("capture mutated execution or was nondeterministic")
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal([]byte(pre), &envelope); err != nil {
		t.Fatal(err)
	}
	var checkpoint string
	if err := json.Unmarshal(envelope["checkpoint"], &checkpoint); err != nil {
		t.Fatal(err)
	}
	for _, b := range []byte(checkpoint) {
		if b > 127 {
			t.Fatal("durable checkpoint is not ASCII")
		}
	}
	// Exercise both the tagged value JSON and its outer transport through Go.
	// Lone UTF16 and -0 are inside explicit tags, never ordinary Go string/value
	// slots. No VM-A object or opaque preparation token enters the new VM.
	var tagged any
	if err := json.Unmarshal([]byte(checkpoint), &tagged); err != nil {
		t.Fatal(err)
	}
	canonical, err := json.Marshal(tagged)
	if err != nil {
		t.Fatal(err)
	}
	envelope["checkpoint"], err = json.Marshal(string(canonical))
	if err != nil {
		t.Fatal(err)
	}
	saved, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	freshInput := savegameBehaviorBundle(t, original)
	if !bytes.Equal(input, freshInput) || !bytes.Equal(original, before) {
		t.Fatal("same-original recompilation changed catalog or authored bytes")
	}
	// Explicitly retire VM A. Only the independent uninterrupted control lives on.
	source.Interrupt("captured source retired")
	fresh := savegameBehaviorVM(t, freshInput, saved)
	savegameBehaviorRun(t, fresh, `check(env.observed.reads===0&&env.observed.performs===0&&env.observed.transactions===0,'hydration executed actions or transactions');`)
	savegameBehaviorRun(t, control, `env.trace.length=0`)
	return control, fresh
}

func savegameBehaviorSameStep(t *testing.T, control, fresh *goja.Runtime, code string) {
	t.Helper()
	savegameBehaviorRun(t, control, code)
	savegameBehaviorRun(t, fresh, code)
	want := savegameBehaviorRun(t, control, `env.view()`).String()
	got := savegameBehaviorRun(t, fresh, `env.view()`).String()
	if got != want {
		t.Fatalf("fresh interpreter differs after %s\nwant %s\ngot  %s", code, want, got)
	}
}

const savegameBehaviorHarness = `
'use strict';
const check=(ok,message)=>{if(!ok)throw Error(message);};
const clone=x=>JSON.parse(JSON.stringify(x));
// This controlled property adapter supplies a valid runtime scalar that cannot
// be authored in a strict UTF8 original. The compiled expression still reads,
// validates, captures and returns it through the real interpreter.
const strange=String.fromCharCode(0xd800,0x78,0xdfff,0xd83d,0xde00);
const item=JSON.parse(compiledInputJSON),saved=savedInputJSON?JSON.parse(savedInputJSON):null;
const scene=VibeEngine.validate(item.scene,[]);
const program=VibeRuntimePrograms.validate(item.behavior,scene.objects,item.prototypes);
scene.logic=program.logic;
const api=VibeCheckpointIdentity,basis=api.createBasis(item.basis.identity);
const declarations=api.createBindingBasis(basis,item.basis.declarations);
const identity=saved?api.prepare(basis,saved.projection,'target'):null;
const level=item.basis.identity.levels[0],session=saved?'target':'source';
const config={session,levelId:level.levelId,catalog:level.prototypes,actors:level.seeds};
const registry=saved?VibeActors.restore(config,identity.projection.levels[0].registry):VibeActors.create(config);
const seeds=new Map(scene.objects.map(o=>[o.id,o])),prototypes=new Map(item.prototypes.map(p=>[p.id,p.object]));
const trace=[],observed={reads:0,performs:0,transactions:0},history=saved?clone(saved.projection.levels[0].generations):[];
let behavior;
function object(id,r=registry){const record=r.resolve(r.reference(id));if(!record)return undefined;return {...clone(seeds.get(id)||prototypes.get(record.prototypeId)),id,...(record.parentId?{parentId:record.parentId}:{})};}
function access(r){return {reference:id=>r.reference(id),resolve:ref=>r.resolve(ref),exists:ref=>r.exists(ref),isActive:ref=>r.isActive(ref),snapshot:()=>r.snapshot(),object:id=>object(id,r)};}
function transact(plan,intent,nodes){
  observed.transactions++;
  const change=registry.inspectPlan(plan),candidate=VibeActors.restore(config,change.snapshot);
  const prepared=behavior.prepareChange(change,access(candidate),intent),origin=behavior.planSpawnOrigin(prepared);
  const result=registry.commit(plan),receipt=behavior.commitChange(prepared);
  behavior.finalizeChange(receipt);
  if(result.added.length)history.push(origin?{generation:result.rootRef.generation,...origin}:{generation:result.rootRef.generation,kind:'raw',nodes:nodes.map(({prototypeId,parentIndex})=>({prototypeId,...(parentIndex===undefined?{}:{parentIndex})}))});
  return result;
}
const lifecycle={...access(registry),transactional:true,spawn:(request,intent)=>transact(registry.planSpawn(request),intent,request.nodes),destroy:ref=>transact(registry.planDestroy(ref)),setActive:(ref,enabled)=>transact(registry.planSetActive(ref,enabled))};
const perform=action=>{observed.performs++;trace.push(action);};
const readProperty=(name,id)=>{observed.reads++;if(name==='actor.name'&&id==='a')return strange;throw Error('unexpected property '+name);};
const uiActions={levelId:level.levelId,entries:program.uiActions?.entries||[]};
const options={scene,perform,projectFunctions:program.projectFunctions,readProperty,transforms:{},lifecycle,programs:program.programs,uiActions,identity,declarations,contentHash:item.contentHash,catalogHash:item.catalogHash};
behavior=saved?VibeBehavior.prepareCheckpoint({...options,checkpoint:saved.checkpoint}):VibeBehavior.create(scene,perform,program.projectFunctions,readProperty,{},lifecycle,program.programs);
if(!saved)behavior.bindUIActions(uiActions.levelId,uiActions.entries);
function normalized(value){
  if(value===null||typeof value!=='object')return value;
  if(Array.isArray(value))return value.map(normalized);
  const result={};for(const key of Object.keys(value))result[key]=normalized(value[key]);
  if(Object.keys(value).length===4&&['session','levelId','actorId','generation'].every(k=>Object.hasOwn(value,k))&&['source','target'].includes(value.session))result.session='same';
  return result;
}
const env={behavior,registry,lifecycle,history,trace,observed,
  tick:dt=>behavior.tick(dt),
  dispatch:()=>{check(uiActions.entries.length===1,'fixture requires one original UI root');const e=uiActions.entries[0];behavior.dispatch(e.actions,{levelId:uiActions.levelId,screenId:e.screenId,nodeId:e.nodeId});},
  save:()=>JSON.stringify({checkpoint:behavior.captureCheckpoint({contentHash:item.contentHash,catalogHash:item.catalogHash}),projection:{version:2,sourceSession:session,contentHash:item.contentHash,levels:[{levelId:level.levelId,catalogHash:item.catalogHash,registry:registry.snapshot(),generations:history}]}}),
  view:()=>JSON.stringify(normalized({state:behavior.snapshot(),trace}))
};
`
