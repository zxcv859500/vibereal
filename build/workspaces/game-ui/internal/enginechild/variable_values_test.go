package enginechild

import (
	"context"
	"os"
	"testing"
	"time"
)

// Validate real world/program variable snapshots after entity deletion without
// restoring a VM, evaluating initializers or recreating removed entity values.
func TestVariableValuesActualEngineVM(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	vm, err := newVM(ctx, os.DirFS("../../web"), "scene/transforms.js", "scene/components.js", "scene/format.js", "scene/runtime_programs.js", "vendor/cannon.min.js", "physics.js", "runtime/actors.js", "runtime/simulation_lifecycle.js", "runtime/behavior.js", "runtime/simulation.js", "runtime/checkpoint_identity.js")
	if err != nil {
		t.Fatal(err)
	}
	_, err = vm.RunString(`(()=>{
      'use strict';
      const check=(ok,message)=>{if(!ok)throw Error(message);};
      const reject=fn=>{let rejected=false;try{fn();}catch(e){rejected=true;}check(rejected,'invalid variable map accepted');};
      const clone=value=>JSON.parse(JSON.stringify(value));
      const variable=(id,type,initial,scope='level',owner)=>({id,name:id,type,initial,scope,...(owner?{owner}:{})});
      const rule=(id,actions)=>({id,name:id,event:{type:'start'},conditions:[],actions,once:false});
      const logic=(variables=[],rules=[])=>({version:7,variables,rules,signals:[],functions:[]});
      const entity=id=>({id,name:'plain',type:'entity',x:0,y:0,z:0,scale:1,components:{}});
      const program={id:'tree',nodes:[{id:'root',prototypeId:'plain'},{id:'child',prototypeId:'plain',parentIndex:0}],inputs:{actors:[],variables:[],signals:[],portals:[]},logic:logic([
        variable('held','actor',null),variable('label','string','rt_1_1'),variable('hp','number',9,'entity','child')
      ],[rule('remember',[{type:'set',variable:'level:held',value:{kind:'actor',actor:'child'}}])])};
      const worldLogic=logic([variable('program','actor',null,'game'),variable('label','string','rt_1_0'),variable('count','number',7,'entity','seed'),variable('gone','boolean',true,'entity','deleted')],[rule('setup',[{type:'spawnProgram',programId:'tree',bindings:{actors:{},variables:{},signals:{},portals:{}},result:'game:program'}])]);
      const source={version:10,name:'Variable values',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[entity('seed'),entity('deleted')]};
      const prototypes=[{id:'plain',object:entity('plain')}];
      const validated=VibeRuntimePrograms.validate({version:2,logic:worldLogic,projectFunctions:[],programs:[program]},source.objects,prototypes);
      const config={session:'run',levelId:'room',catalog:[{id:'plain',controller:false}],actors:['seed','deleted'].map(id=>({id,prototypeId:'plain',active:true}))};
      const world=VibeSimulation.create({...source,logic:validated.logic},[],[],{config,prototypes,programs:validated.programs});
      try{
        const first=world.snapshot().logic.instances[0],root=first.root,child=first.nodes[1].ref;
        check(first.variables['level:held'].actorId===child.actorId,'interpreter did not retain child reference');
        world.destroy(child);world.destroy(world.reference('deleted'));world.setActive(root,false);
        const frame=world.snapshot(),item=frame.logic.instances[0];
        check(!Object.hasOwn(frame.logic.variables,'entity:deleted:gone')&&!Object.hasOwn(item.variables,'entity:child:hp'),'deleted entity values survived');
        const contentHash='a'.repeat(64),catalogHash='b'.repeat(64),api=VibeCheckpointIdentity;
        const basis=api.createBasis({contentHash,levels:[{levelId:'room',catalogHash,prototypes:config.catalog,seeds:config.actors,programs:[{id:'tree',nodes:program.nodes}]}]});
        const candidate=api.prepareCaptured(basis,{version:1,contentHash,levels:[{levelId:'room',catalogHash,registry:frame.registry,history:world.generationOrigins()}]},'restored');
        const declarations=body=>({variables:body.variables.map(({id,scope,type,owner})=>({id,scope,type,...(owner?{owner}:{})})),signals:[],implicitSignals:[]});
        const token=api.createBindingBasis(basis,{version:1,contentHash,levels:[{levelId:'room',catalogHash,world:declarations(validated.logic),programs:[{id:'tree',...declarations(validated.programs[0].logic),inputs:{variables:[],signals:[]}}]}]});
        const before=JSON.stringify(world.snapshot()),saved=JSON.stringify(frame.logic);
        const worldValues=api.prepareVariableValues(token,candidate,{levelId:'room',instance:null},frame.logic.variables);
        const privateValues=api.prepareVariableValues(token,candidate,{levelId:'room',instance:root},item.variables);
        check(worldValues['game:program'].session==='restored'&&worldValues['entity:seed:count']===7,'world value mapping failed');
        check(privateValues['level:held'].session==='restored'&&privateValues['level:held'].actorId===child.actorId&&candidate.classifyReference(child)==='dead','deleted child reference was lost or revived');
        check(worldValues['level:label']==='rt_1_0'&&privateValues['level:label']==='rt_1_1','ordinary string was rewritten');
        check(!Object.hasOwn(privateValues,'entity:child:hp')&&Object.isFrozen(privateValues['level:held']),'entity value recreated or output not frozen');
        const missing=clone(item.variables);delete missing['level:held'];reject(()=>api.prepareVariableValues(token,candidate,{levelId:'room',instance:root},missing));
        const resurrected={...item.variables,'entity:child:hp':9};reject(()=>api.prepareVariableValues(token,candidate,{levelId:'room',instance:root},resurrected));
        reject(()=>api.prepareVariableValues(token,candidate,{levelId:'room',instance:child},{}));
        const bad=clone(frame.logic.variables);bad['entity:seed:count']='7';reject(()=>api.prepareVariableValues(token,candidate,{levelId:'room',instance:null},bad));
        check(JSON.stringify(world.snapshot())===before&&JSON.stringify(frame.logic)===saved,'preparation changed live or captured values');
        world.destroy(root);
        check(privateValues['level:held'].actorId===child.actorId&&worldValues['game:program'].session==='restored','owned result changed after live deletion');
      }finally{world.dispose();}
    })()`)
	if err != nil {
		t.Fatal(err)
	}
}
