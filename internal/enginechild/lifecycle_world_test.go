package enginechild

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

// Executes the new world with the actual engine VM and bundled Cannon. The
// production Start/Frame protocol has not negotiated this lifecycle context yet.
func TestLifecycleWorldEngineVM(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	vm, err := newVM(ctx, os.DirFS("../../web"), "scene/transforms.js", "scene/components.js", "scene/format.js", "runtime/actors.js", "vendor/cannon.min.js", "physics.js", "runtime/behavior.js", "runtime/simulation_lifecycle.js", "runtime/simulation.js")
	if err != nil {
		t.Fatal(err)
	}
	value, err := vm.RunString(`JSON.stringify((()=>{
		const hero={id:'hero',name:'hero',type:'entity',x:0,y:0,z:0,scale:1,components:{controller:{speed:4,jump:7}}};
		const box={id:'box',name:'box',type:'entity',x:4,y:3,z:0,scale:1,components:{render:{shape:'box'},collider:{kind:'dynamic',shape:'box',mass:1,friction:.4,bounce:0,size:[1,1,1],offset:[0,.5,0]}}};
		const source=VibeEngine.validate({version:10,name:'world',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[hero]});
		const config={session:'world_run',levelId:'room',catalog:[{id:'hero',controller:true},{id:'box',controller:false}],actors:[{id:'hero',prototypeId:'hero',active:true}]};
		const context={config,prototypes:[{id:'hero',object:hero},{id:'box',object:box}]};
		const before=JSON.stringify({source,context}),r=VibeSimulation.create(source,[],[],context),frames=[];
		const capture=()=>{const s=r.snapshot();frames.push(s);return s};
		capture();
		const made=r.spawn({nodes:[{prototypeId:'box'}],parent:null});capture();
		for(let i=0;i<8;i++)r.advance(.05);
		const falling=capture().poses.find(p=>p.id===made.rootRef.actorId);
		if(!(falling.p[1]<3&&falling.p[1]>0))throw Error('spawned body did not fall');
		r.setActive(made.rootRef,false);const frozen=capture().poses.find(p=>p.id===made.rootRef.actorId).p;
		for(let i=0;i<6;i++)r.advance(.05);
		if(JSON.stringify(capture().poses.find(p=>p.id===made.rootRef.actorId).p)!==JSON.stringify(frozen))throw Error('inactive body moved');
		r.setActive(made.rootRef,true);capture();
		r.input({keys:['KeyW'],jump:0,interact:0});r.advance(.05);const focus=capture().camera.focus;
		r.destroy(r.reference('hero'));const none=capture();
		if(none.camera.controller!==null||JSON.stringify(none.camera.focus)!==JSON.stringify(focus))throw Error('controller removal lost focus');
		r.input({keys:['KeyW','Space','KeyE'],jump:4,interact:4});r.advance(.05);capture();
		const replacement=r.spawn({nodes:[{prototypeId:'hero'}],parent:null});const newHero=capture();
		if(newHero.camera.controller.actorId!==replacement.rootRef.actorId)throw Error('controller did not switch');
		r.advance(.025);if(capture().poses.find(p=>p.id===replacement.rootRef.actorId).p[1]>.1)throw Error('old jump replayed');
		r.destroy(made.rootRef);capture();
		if(r.exists(made.rootRef))throw Error('deleted body reference lives');
		if(before!==JSON.stringify({source,context}))throw Error('source mutated');
		return {config,frames};
	})())`)
	if err != nil {
		t.Fatal(err)
	}
	var trace struct {
		Config json.RawMessage `json:"config"`
		Frames []struct {
			Registry json.RawMessage `json:"registry"`
			Poses    []struct {
				ID string `json:"id"`
			} `json:"poses"`
		} `json:"frames"`
	}
	if err = json.Unmarshal([]byte(value.String()), &trace); err != nil {
		t.Fatal(err)
	}
	config, err := enginewire.ParseActorRegistryContext(trace.Config)
	if err != nil {
		t.Fatal(err)
	}
	var previous *enginewire.ActorRegistry
	for i, frame := range trace.Frames {
		registry, err := enginewire.ParseActorRegistrySnapshot(frame.Registry, config)
		if err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		if previous != nil {
			if err := enginewire.ValidateActorRegistryTransition(previous, registry); err != nil {
				t.Fatalf("frame transition %d: %v", i, err)
			}
		}
		if len(frame.Poses) != len(registry.Snapshot().Actors) {
			t.Fatal("live registry and pose count differ")
		}
		seen := map[string]bool{}
		for _, pose := range frame.Poses {
			if _, found := registry.Actor(pose.ID); !found || seen[pose.ID] {
				t.Fatal("pose missing or duplicated registry identity")
			}
			seen[pose.ID] = true
		}
		previous = registry
	}
	if len(trace.Frames) != 12 {
		t.Fatalf("expected full lifecycle trace, got %d frames", len(trace.Frames))
	}
	t.Logf("validated %d actual Cannon world frames in engine VM", len(trace.Frames))
}

func TestLifecycleBehaviorEngineVM(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	vm, err := newVM(ctx, os.DirFS("../../web"), "scene/transforms.js", "scene/components.js", "scene/format.js", "runtime/actors.js", "vendor/cannon.min.js", "physics.js", "runtime/behavior.js", "runtime/simulation_lifecycle.js", "runtime/simulation.js")
	if err != nil {
		t.Fatal(err)
	}
	result, err := vm.RunString(`JSON.stringify((()=>{
		const collider={kind:'dynamic',shape:'box',mass:1,friction:.4,bounce:0,size:[1,1,1],offset:[0,.5,0]};
		const entity=(id,x,components)=>({id,name:id,type:'entity',x,y:0,z:0,scale:1,components});
		const hero=entity('hero',-4,{controller:{speed:4,jump:7}}),bullet=entity('bullet',3,{collider}),enemy=entity('enemy',3.4,{collider});
		const item=entity('item',5,{render:{shape:'box'}});
		const source=VibeEngine.validate({version:10,name:'contact',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[hero,bullet,enemy]});
		// Internal compiled behavior only; the public authoring validator still rejects this syntax.
		source.logic={version:6,signals:[],functions:[],variables:[
			{id:'victim',name:'victim',scope:'level',type:'actor',initial:null},
			{id:'drop',name:'drop',scope:'level',type:'actor',initial:null},
			{id:'after',name:'after',scope:'level',type:'number',initial:0}
		],rules:[{id:'hit',name:'hit',event:{type:'contactBegin',source:'bullet'},conditions:[],once:false,actions:[
			{type:'set',variable:'level:victim',value:{kind:'event',field:'other'}},
			{type:'destroy',target:{kind:'event',field:'other'}},
			{type:'spawn',nodes:[{prototypeId:'item'}],parent:null,result:'level:drop'},
			{type:'destroy',target:{kind:'event',field:'actor'}},
			{type:'add',variable:'level:after',value:1}
		]}]};
		const prototypes=[hero,bullet,enemy,item].map(object=>({id:object.id,object}));
		const config={session:'contact_run',levelId:'room',catalog:prototypes.map(p=>({id:p.id,controller:p.id==='hero'})),actors:source.objects.map(o=>({id:o.id,prototypeId:o.id,active:true}))};
		const before=JSON.stringify(source),r=VibeSimulation.create(source,[],[],{config,prototypes});
		for(let i=0;i<8;i++)r.advance(.05);
		const snapshot=r.snapshot(),values=snapshot.logic.variables;
		if(values['level:after']!==0)throw Error('self-deleted flow continued');
		if(!values['level:victim']||r.exists(values['level:victim']))throw Error('victim weak reference lost/deletion failed');
		if(!values['level:drop']||!r.exists(values['level:drop']))throw Error('drop did not spawn');
		if(snapshot.registry.actors.length!==2||r.reference('bullet')!==null||r.reference('enemy')!==null)throw Error('ghost membership remains');
		if(JSON.stringify(source)!==before)throw Error('authored source mutated');
		return {config,snapshot,victim:values['level:victim'],drop:values['level:drop']};
	})())`)
	if err != nil {
		t.Fatal(err)
	}
	var value struct {
		Config   json.RawMessage `json:"config"`
		Snapshot struct {
			Registry json.RawMessage `json:"registry"`
		} `json:"snapshot"`
		Victim json.RawMessage `json:"victim"`
		Drop   json.RawMessage `json:"drop"`
	}
	if err := json.Unmarshal([]byte(result.String()), &value); err != nil {
		t.Fatal(err)
	}
	config, err := enginewire.ParseActorRegistryContext(value.Config)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := enginewire.ParseActorRegistrySnapshot(value.Snapshot.Registry, config)
	if err != nil {
		t.Fatal(err)
	}
	victim, err := enginewire.ParseActorRef(value.Victim)
	if err != nil || registry.Exists(victim) {
		t.Fatal("victim reference disagrees with VM", err)
	}
	drop, err := enginewire.ParseActorRef(value.Drop)
	if err != nil || !registry.EffectiveActive(drop) {
		t.Fatal("drop reference disagrees with VM", err)
	}
}
