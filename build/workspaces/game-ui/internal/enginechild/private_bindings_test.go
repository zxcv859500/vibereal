package enginechild

import (
	"context"
	"os"
	"testing"
	"time"
)

// Exercise canonical addresses from the actual interpreter after their owner is
// deleted. The pure candidate does not install a restored VM or revive values.
func TestPrivateBindingsActualEngineVM(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	vm, err := newVM(ctx, os.DirFS("../../web"), "scene/transforms.js", "scene/components.js", "scene/format.js", "scene/runtime_programs.js", "vendor/cannon.min.js", "physics.js", "runtime/actors.js", "runtime/simulation_lifecycle.js", "runtime/behavior.js", "runtime/simulation.js", "runtime/checkpoint_identity.js")
	if err != nil {
		t.Fatal(err)
	}
	_, err = vm.RunString(`(()=>{
      'use strict';
      const check=(ok,message)=>{if(!ok)throw Error(message);};
      const reject=fn=>{let rejected=false;try{fn();}catch(e){rejected=true;}check(rejected,'invalid private binding accepted');};
      const clone=value=>JSON.parse(JSON.stringify(value));
      const logic=(variables=[],rules=[])=>({version:7,variables,rules,signals:[],functions:[]});
      const rule=(id,actions,event={type:'start'})=>({id,name:id,event,conditions:[],actions,once:false});
      const inputs=()=>({actors:[],variables:[],signals:[],portals:[]});
      const bindings=()=>({actors:{},variables:{},signals:{},portals:{}});
      const spawn=(programId,values=bindings())=>({type:'spawnProgram',programId,bindings:values});
      const child={id:'child',nodes:[{id:'root',prototypeId:'plain'}],inputs:inputs(),logic:logic([], [rule('start',[{type:'add',variable:'binding:counter',value:1},{type:'emit',name:'binding:done'}])])};
      child.inputs.variables=[{id:'counter',name:'Counter',type:'number'}];child.inputs.signals=[{id:'done',name:'Done',type:'none'}];
      const parent={id:'parent',nodes:[{id:'root',prototypeId:'plain'}],inputs:inputs(),logic:logic([{id:'hp',name:'HP',scope:'level',type:'number',initial:0}], [rule('start',[spawn('child',{...bindings(),variables:{counter:'level:hp'},signals:{done:'pong'}})]),rule('pong',[{type:'add',variable:'level:hp',value:3}],{type:'signal',name:'pong'})])};
      const source={version:10,name:'Private bindings',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[]};
      const prototypes=[{id:'plain',object:{id:'plain',name:'plain',type:'entity',x:0,y:0,z:0,scale:1,components:{}}}];
      const validated=VibeRuntimePrograms.validate({version:2,logic:logic([], [rule('setup',[spawn('parent')])]),projectFunctions:[],programs:[parent,child]},[],prototypes);
      const config={session:'run',levelId:'room',catalog:[{id:'plain',controller:false}],actors:[]};
      const world=VibeSimulation.create({...source,logic:validated.logic},[],[],{config,prototypes,programs:validated.programs});
      try{
        let instances=world.snapshot().logic.instances;
        check(instances.length===2&&instances[0].variables['level:hp']===4,'nested interpreter did not resolve private variable/signal inputs');
        const parentRoot=instances[0].root,childRoot=instances[1].root;
        world.destroy(parentRoot);instances=world.snapshot().logic.instances;
        check(instances.length===1&&!world.exists(parentRoot),'parent was not deleted');
        const saved={variables:instances[0].bindings.variables,signals:instances[0].bindings.signals};
        const contentHash='a'.repeat(64),catalogHash='b'.repeat(64),api=VibeCheckpointIdentity;
        const identityInput={contentHash,levels:[{levelId:'room',catalogHash,prototypes:config.catalog,seeds:[],programs:validated.programs.map(p=>({id:p.id,nodes:p.nodes}))}]};
        const basis=api.createBasis(identityInput);
        const capture={version:1,contentHash,levels:[{levelId:'room',catalogHash,registry:world.snapshot().registry,history:world.generationOrigins()}]};
        const candidate=api.prepareCaptured(basis,capture,'restored');
        // This explicit projection comes from the fixture's validated original
        // AST. The API does not collect or authenticate original declarations.
        const declarations={version:1,contentHash,levels:[{levelId:'room',catalogHash,world:{variables:[],signals:[],implicitSignals:[]},programs:[
          {id:'parent',variables:[{id:'hp',scope:'level',type:'number'}],signals:[],implicitSignals:['pong'],inputs:{variables:[],signals:[]}},
          {id:'child',variables:[],signals:[],implicitSignals:['binding:done'],inputs:{variables:[{id:'counter',type:'number'}],signals:[{id:'done',type:'none'}]}}
        ]}]};
        const declarationBasis=api.createBindingBasis(basis,declarations),before=JSON.stringify(world.snapshot()),savedBefore=JSON.stringify(saved);
        const prepared=api.preparePrivateBindings(declarationBasis,candidate,childRoot,saved);
        check(prepared.variables.counter.instance.session==='restored'&&prepared.variables.counter.instance.generation===parentRoot.generation,'dead variable owner not remapped');
        check(prepared.variables.counter.key==='level:hp'&&prepared.signals.done.name==='pong'&&prepared.signals.done.instance.session==='restored','canonical address changed');
        check(candidate.classifyReference(parentRoot)==='dead'&&Object.isFrozen(prepared.signals.done.instance),'deleted owner revived or output not frozen');
        const bad=clone(saved);bad.variables.counter.key='level:missing';reject(()=>api.preparePrivateBindings(declarationBasis,candidate,childRoot,bad));
        const wrong=clone(declarations);wrong.levels[0].programs[0].variables[0].type='boolean';
        reject(()=>api.preparePrivateBindings(api.createBindingBasis(basis,wrong),candidate,childRoot,saved));
        const wrongSignal=clone(saved);wrongSignal.signals.done.name='binding:done';reject(()=>api.preparePrivateBindings(declarationBasis,candidate,childRoot,wrongSignal));
        let calls=0;const forged={projection:candidate.projection,classifyReference(){calls++;return 'live';},remapReference(ref){calls++;return ref;}};
        reject(()=>api.preparePrivateBindings(declarationBasis,forged,childRoot,saved));check(calls===0,'forged candidate function executed');
        const otherBasis=api.createBasis(identityInput),otherCandidate=api.prepareCaptured(otherBasis,capture,'another');
        reject(()=>api.preparePrivateBindings(declarationBasis,otherCandidate,childRoot,saved));
        check(JSON.stringify(world.snapshot())===before&&JSON.stringify(saved)===savedBefore,'candidate preparation mutated live state or saved addresses');
      }finally{world.dispose();}
    })()`)
	if err != nil {
		t.Fatal(err)
	}
}
