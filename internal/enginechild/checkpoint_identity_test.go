package enginechild

import (
	"context"
	"os"
	"testing"
	"time"
)

// Load the isolated candidate validator in the actual engine VM. This does not
// register a checkpoint protocol or add a production restore entry point.
func TestCheckpointIdentityActualEngineVM(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	vm, err := newVM(ctx, os.DirFS("../../web"), "runtime/actors.js", "runtime/checkpoint_identity.js")
	if err != nil {
		t.Fatal(err)
	}
	_, err = vm.RunString(`(()=>{
      'use strict';
      const check=(condition,message)=>{if(!condition)throw Error(message);};
      const reject=fn=>{let failed=false;try{fn();}catch(e){failed=true;}check(failed,'expected rejection');};
      const hash='a'.repeat(64),catalogHash='b'.repeat(64);
      const prototypes=[{id:'plain',controller:false}],seeds=[{id:'anchor',prototypeId:'plain',active:true}];
      const programs=[{id:'pair',nodes:[{id:'root',prototypeId:'plain'},{id:'child',prototypeId:'plain',parentIndex:0}]}];
      const basis=VibeCheckpointIdentity.createBasis({contentHash:hash,levels:[{levelId:'A',catalogHash,prototypes,seeds,programs}]});
      const live=VibeActors.create({session:'old',levelId:'A',catalog:prototypes,actors:seeds});
      const spawn=()=>live.commit(live.planSpawn({nodes:[{prototypeId:'plain'},{prototypeId:'plain',parentIndex:0}],parent:live.reference('anchor')}));
      const first=spawn();live.commit(live.planDestroy(first.rootRef));const second=spawn();
      const original=JSON.stringify(live.snapshot());
      const projection={version:1,sourceSession:'old',contentHash:hash,levels:[{levelId:'A',catalogHash,registry:live.snapshot(),generations:[{generation:1,programId:'pair'},{generation:2,programId:'pair'}]}]};
      const before=JSON.stringify(projection),candidate=VibeCheckpointIdentity.prepare(basis,projection,'new');
      check(candidate.classifyReference(first.added[1])==='dead','deleted child was revived');
      check(candidate.classifyReference(second.rootRef)==='live','live root lost');
      const remapped=candidate.remapReference(first.added[1]);
      check(remapped!==null&&remapped.session==='new'&&remapped.actorId===first.added[1].actorId&&remapped.generation===1,'weak reference changed identity');
      const foreign={...second.rootRef,session:'foreign',generation:Number.MAX_SAFE_INTEGER};
      check(candidate.classifyReference(foreign)==='foreign-dead','foreign ref accepted as local');
      check(JSON.stringify(candidate.remapReference(foreign))===JSON.stringify(foreign),'foreign ref rewritten');
      reject(()=>candidate.remapReference({...foreign,session:'new'}));
      const broken=JSON.parse(before);broken.levels[0].generations.shift();
      const unproven=VibeCheckpointIdentity.prepare(basis,broken,'next');
      reject(()=>unproven.remapReference(first.rootRef));
      reject(()=>candidate.remapReference({...second.rootRef,actorId:'rt_2_2'}));
      const noLiveWitness=JSON.parse(before);noLiveWitness.levels[0].generations.pop();
      reject(()=>VibeCheckpointIdentity.prepare(basis,noLiveWitness,'next'));
      check(Object.isFrozen(candidate.projection.levels[0].registry.actors),'candidate not frozen');
      reject(()=>{candidate.projection.levels[0].registry.actors[0].active=false;});
      check(candidate.projection.sourceSession==='new'&&candidate.projection.levels[0].registry.session==='new','candidate session not remapped');
      check(JSON.stringify(live.snapshot())===original&&JSON.stringify(projection)===before,'validation changed current state');
      let getters=0;const bad={...projection};Object.defineProperty(bad,'sourceSession',{enumerable:true,get(){getters++;return 'old';}});
      reject(()=>VibeCheckpointIdentity.prepare(basis,bad,'next'));check(getters===0,'untrusted getter executed');
    })()`)
	if err != nil {
		t.Fatal(err)
	}
}
