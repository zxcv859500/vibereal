package enginechild

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestGenerationOriginsActualEngineVM(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	vm, err := newVM(ctx, os.DirFS("../../web"), "scene/transforms.js", "scene/components.js", "scene/format.js", "scene/runtime_programs.js", "vendor/cannon.min.js", "physics.js", "runtime/actors.js", "runtime/simulation_lifecycle.js", "runtime/behavior.js", "runtime/simulation.js", "runtime/checkpoint_identity.js")
	if err != nil {
		t.Fatal(err)
	}
	_, err = vm.RunString(`(()=>{
      'use strict';
      const check=(ok,message)=>{if(!ok)throw Error(message);};
      const empty=()=>({version:7,variables:[],signals:[],rules:[],functions:[]});
      const source={version:10,name:'history',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[]};
      const prototypes=[{id:'plain',object:{id:'plain',name:'plain',type:'entity',x:0,y:0,z:0,scale:1,components:{}}}];
      const program={id:'pair',nodes:[{id:'root',prototypeId:'plain'},{id:'child',prototypeId:'plain',parentIndex:0}],inputs:{actors:[],variables:[],signals:[],portals:[]},logic:empty()};
      const prepared=VibeRuntimePrograms.validate({version:2,logic:empty(),projectFunctions:[],programs:[program]},[],prototypes);
      const config={session:'run',levelId:'A',catalog:[{id:'plain',controller:false}],actors:[]};
      const world=VibeSimulation.create({...source,logic:prepared.logic},[],[],{config,prototypes,programs:prepared.programs});
      const spawn=()=>world.dispatch([{type:'spawnProgram',programId:'pair',bindings:{actors:{},variables:{},signals:{},portals:{}}}]);
      spawn();const dead=world.reference('rt_1_1');world.destroy(world.reference('rt_1_0'));spawn();
      const history=world.generationOrigins();
      check(history.complete&&history.generations.length===2&&history.generations[0].programId==='pair'&&history.generations[1].generation===2,'committed history not retained');
      check(!world.exists(dead)&&history.initialNextGeneration===1&&history.nextGeneration===3,'history counter or tombstone changed');
      const hash='a'.repeat(64),catalogHash='b'.repeat(64);
      const basis=VibeCheckpointIdentity.createBasis({contentHash:hash,levels:[{levelId:'A',catalogHash,prototypes:config.catalog,seeds:[],programs:[{id:'pair',nodes:program.nodes}]}]});
      const candidate=VibeCheckpointIdentity.prepare(basis,{version:1,sourceSession:'run',contentHash:hash,levels:[{levelId:'A',catalogHash,registry:world.snapshot().registry,generations:history.generations.map(({generation,programId})=>({generation,programId}))}]},'restored');
      check(candidate.classifyReference(dead)==='dead'&&candidate.remapReference(dead).session==='restored','captured witness failed identity preparation');
      const raw=world.spawn({nodes:[{prototypeId:'plain'},{prototypeId:'plain',parentIndex:0}],parent:world.reference('rt_2_0')});
      const afterRaw=world.generationOrigins();check(afterRaw.complete&&afterRaw.generations[2].kind==='raw'&&afterRaw.generations[2].nodes[1].parentIndex===0,'raw allocation misclassified');
      check(history.generations.length===2&&Object.isFrozen(afterRaw.generations[2].nodes[1]),'history ownership or freezing');
      // The adapter joins explicitly supplied registry/history snapshots. It
      // does not supply the trusted original content/catalog transport itself.
      const capture=runtime=>({version:1,contentHash:hash,levels:[{levelId:'A',catalogHash,registry:runtime.snapshot().registry,history:runtime.generationOrigins()}]});
      const rawCandidate=VibeCheckpointIdentity.prepareCaptured(basis,capture(world),'next');
      check(rawCandidate.projection.version===2&&rawCandidate.lookupGeneration('A',3).kind==='raw','raw history acquired a program identity');
      check(rawCandidate.classifyReference(raw.rootRef)==='live'&&rawCandidate.classifyReference(dead)==='dead','mixed capture lost live/dead identities');
      check(rawCandidate.remapReference(raw.added[1]).session==='next'&&rawCandidate.lookupGeneration('A',2).programId==='pair','mixed capture remap or program provenance');
      world.destroy(raw.rootRef);
      const deletedCandidate=VibeCheckpointIdentity.prepareCaptured(basis,capture(world),'later');
      check(deletedCandidate.classifyReference(raw.added[1])==='dead'&&deletedCandidate.remapReference(raw.added[1])!==null,'deleted raw identity lost');
      check(rawCandidate.classifyReference(raw.rootRef)==='live','detached candidate changed with live world');
      const visit=world.visitSnapshot(),frame=world.snapshot();
      check(!Object.hasOwn(frame,'generationOrigins')&&!Object.hasOwn(visit.lifecycle,'generations'),'diagnostic history leaked into existing wire');
      const restored=VibeSimulation.create({...source,logic:prepared.logic,visit},[],[],{config,prototypes,programs:prepared.programs,visit:visit.lifecycle});
      const unknown=restored.generationOrigins();
      check(!unknown.complete&&unknown.initialNextGeneration===4&&unknown.generations.length===0&&unknown.omittedFromGeneration===null,'visit invented deleted history');
      let incompleteRejected=false;const beforeIncomplete=JSON.stringify(restored.snapshot());
      try{VibeCheckpointIdentity.prepareCaptured(basis,capture(restored),'unsupported');}catch(error){incompleteRejected=true;}
      check(incompleteRejected&&JSON.stringify(restored.snapshot())===beforeIncomplete,'incomplete capture accepted or mutated the world');
      restored.dispose();world.dispose();
      let rejected=false;try{world.generationOrigins();}catch(error){rejected=true;}check(rejected,'disposed history is readable');
    })()`)
	if err != nil {
		t.Fatal(err)
	}
}
