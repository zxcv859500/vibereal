package studioapp

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

// Two separately selected levels from one original document feed the actual
// JS identity/declaration/value consumers. This is not a portal/VM restore.
func TestSavegameBasisInputsActualCompiledGoja(t *testing.T) {
	p := authoringProject()
	child := PrefabDefinition{ID: "child", Name: "Child", RootID: "childRoot", Objects: []Object{{ID: "childRoot", Name: "Child", Type: "entity", Scale: 1, Components: &Components{Render: &RenderComponent{Shape: "box"}}}}, Inputs: authoringInputs(), Logic: emptyRuntimeLogic()}
	child.Inputs.Variables = []PrefabVariableInput{{ID: "counter", Name: "Counter", Type: "number"}}
	child.Inputs.Signals = []PrefabSignalInput{{ID: "done", Name: "Done", Type: "none"}}
	child.Logic.Variables = []LogicVariable{{ID: "n", Name: "n", Scope: "level", Type: "number", Initial: json.RawMessage(`20`)}, {ID: "held", Name: "held", Scope: "level", Type: "actor", Initial: json.RawMessage(`null`)}}
	child.Logic.Rules = []LogicRule{authoringRule("start", LogicAction{Type: "add", Variable: "binding:counter", Value: json.RawMessage(`1`)}, LogicAction{Type: "emit", Name: "binding:done"}, LogicAction{Type: "add", Variable: "level:n", Value: json.RawMessage(`2`)}, LogicAction{Type: "set", Variable: "level:held", Value: json.RawMessage(`{"kind":"actor","actor":"childRoot"}`)})}
	bindings := authoringBindings()
	bindings.Variables["counter"] = "level:health"
	bindings.Signals["done"] = "private_done"
	p.Prefabs[0].Logic.Rules = []LogicRule{authoringRule("start", LogicAction{Type: "spawn", PrefabID: "child", Bindings: bindings}), {ID: "done", Name: "Done", Event: LogicEvent{Type: "signal", Name: "private_done"}, Conditions: []LogicCondition{}, Actions: []LogicAction{{Type: "add", Variable: "level:health", Value: json.RawMessage(`3`)}}}}
	p.Prefabs = append(p.Prefabs, child)
	p.Levels = append(p.Levels, Level{ID: "b", Scene: clonePrefabScene(p.Levels[0].Scene)})
	raw := contentProjectBytes(t, p)
	before := bytes.Clone(raw)
	levels := []fields{}
	for _, level := range []string{"a", "b"} {
		basis, err := compileSavegameBasisInputs(raw, level)
		if err != nil {
			t.Fatal(level, err)
		}
		current, err := compileSavegameRuntime(raw, level)
		if err != nil {
			t.Fatal(err)
		}
		scene, err := json.Marshal(current.Compiled.Scene)
		if err != nil {
			t.Fatal(err)
		}
		seed, err := seedRuntimeVisit(scene, json.RawMessage(`[]`), "basis_goja", level, current.Compiled)
		if err != nil {
			t.Fatal(err)
		}
		levels = append(levels, fields{"levelId": level, "basis": basis, "scene": current.Compiled.Scene, "behavior": current.Compiled.Behavior, "prototypes": current.Compiled.Prototypes, "config": seed.config, "contentHash": current.ContentHash, "catalogHash": current.Origins.CatalogHash})
	}
	if !bytes.Equal(raw, before) {
		t.Fatal("basis preparation changed original bytes")
	}
	input, err := json.Marshal(levels)
	if err != nil {
		t.Fatal(err)
	}
	vm := gameUICompileVM(t)
	helper, err := os.ReadFile("../../web/runtime/checkpoint_identity.js")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = vm.RunScript("runtime/checkpoint_identity.js", string(helper)); err != nil {
		t.Fatal(err)
	}
	vm.Set("basisInputJSON", string(input))
	_, err = vm.RunString(`(()=>{
      'use strict';
      const items=JSON.parse(basisInputJSON),api=VibeCheckpointIdentity;
      const check=(ok,message)=>{if(!ok)throw Error(message);};
      const contentHash=items[0].contentHash,identityLevels=[],declarationLevels=[],seen=new Set();
      for(const item of items){
        const bundle=item.basis;
        check(bundle.version===1&&bundle.identity.levels.length===1&&bundle.declarations.levels.length===1,'selected-level projection shape');
        check(item.contentHash===contentHash&&bundle.identity.contentHash===contentHash&&bundle.declarations.contentHash===contentHash,'original source association differs');
        check(!seen.has(item.levelId),'duplicate selected level');seen.add(item.levelId);
        const id=bundle.identity.levels[0],decl=bundle.declarations.levels[0];
        check(id.levelId===item.levelId&&decl.levelId===item.levelId&&id.catalogHash===item.catalogHash&&decl.catalogHash===item.catalogHash,'compiled level/catalog association differs');
        identityLevels.push(id);declarationLevels.push(decl);
      }
      const identity=api.createBasis({contentHash,levels:identityLevels});
      const declarations=api.createBindingBasis(identity,{version:1,contentHash,levels:declarationLevels});
      const worlds=items.map(item=>{
        const scene=VibeEngine.validate(item.scene,[]),program=VibeRuntimePrograms.validate(item.behavior,scene.objects,item.prototypes);
        return VibeSimulation.create({...scene,logic:program.logic},[],program.projectFunctions,{config:item.config,prototypes:item.prototypes,programs:program.programs});
      });
      try{
        const parent=worlds[0].snapshot().logic.instances.find(i=>i.programId==='program_0');
        check(parent.variables['level:health']===14,'compiled nested variable/signal forwarding changed');
        worlds[0].destroy(parent.root);
        const frames=worlds.map(w=>w.snapshot()),capture={version:1,contentHash,levels:items.map((item,i)=>({levelId:item.levelId,catalogHash:item.catalogHash,registry:frames[i].registry,history:worlds[i].generationOrigins()}))};
        const candidate=api.prepareCaptured(identity,capture,'restored'),before=JSON.stringify(frames);
        check(candidate.classifyReference(parent.root)==='dead','deleted compiled parent lost identity');
        const other=frames[1].logic.instances.find(i=>i.programId==='program_0').root;
        check(parent.root.actorId===other.actorId&&candidate.classifyReference(other)==='live','level identity namespaces collapsed');
        for(let i=0;i<items.length;i++){
          const frame=frames[i],levelId=items[i].levelId;
          const values=api.prepareVariableValues(declarations,candidate,{levelId,instance:null},frame.logic.variables);
          check(values['level:last'].session==='restored'&&values['level:last'].levelId===levelId,'compiled world reference not remapped');
          for(const instance of frame.logic.instances){
            const own=api.prepareVariableValues(declarations,candidate,{levelId,instance:instance.root},instance.variables);
            const bound=api.preparePrivateBindings(declarations,candidate,instance.root,{variables:instance.bindings.variables,signals:instance.bindings.signals});
            if(instance.programId==='program_1'){
              check(own['level:n']===22&&own['level:held'].session==='restored','compiled program values differ');
              check(bound.variables.counter.key==='level:health'&&bound.variables.counter.instance.session==='restored'&&bound.signals.done.name==='private_done','compiled declarations failed canonical binding validation');
            }
          }
        }
        check(JSON.stringify(worlds.map(w=>w.snapshot()))===before,'preparation mutated running worlds');
      }finally{worlds.forEach(w=>w.dispose());}
    })()`)
	if err != nil {
		t.Fatal(err)
	}
}
