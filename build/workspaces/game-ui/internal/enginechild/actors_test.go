package enginechild

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

// These are lifecycle foundation tests in the same VM used by the engine child.
// Start/Frame, simulation, physics and native rendering do not use the registry yet.
func TestActorRegistryEngineVMToWire(t *testing.T) {
	for name, script := range map[string]string{
		"spawn-active-destroy-restore": `
			const config={session:'run_a',levelId:'level_a',catalog:[{id:'plain',controller:false},{id:'hero',controller:true}],actors:[{id:'anchor',prototypeId:'plain',active:true}]};
			let r=VibeActors.create(config);const steps=[],refs=[null,r.reference('anchor')];
			function capture(){steps.push({snapshot:r.snapshot(),references:refs.map(ref=>({ref,exists:r.exists(ref),active:r.isActive(ref)}))});}
			capture();
			for(let i=0;i<48;i++){
				const a=r.commit(r.planSpawn({nodes:[{prototypeId:'plain'},{prototypeId:'hero',parentIndex:2},{prototypeId:'plain',parentIndex:0}],parent:r.reference('anchor')}));
				refs.push(a.rootRef,a.added[1]);capture();
				r.commit(r.planSetActive(a.rootRef,false));capture();
				const b=r.commit(r.planSpawn({nodes:[{prototypeId:'plain'}],parent:a.added[1]}));refs.push(b.rootRef);capture();
				r.commit(r.planSetActive(a.rootRef,true));capture();
				r.commit(r.planDestroy(a.rootRef));capture();
				r=VibeActors.restore(config,r.snapshot());capture();
			}
			r.commit(r.planDestroy(r.reference('anchor')));capture();
			return {config,steps};`,
		"upper-generation-and-revision": `
			const config={session:'upper',levelId:'level_a',catalog:[{id:'plain',controller:false}],actors:[]};
			const max=Number.MAX_SAFE_INTEGER;
			const r=VibeActors.restore(config,{session:config.session,levelId:config.levelId,revision:max-2,nextGeneration:max-1,actors:[]});
			const steps=[{snapshot:r.snapshot(),references:[]}];
			const made=r.commit(r.planSpawn({nodes:[{prototypeId:'plain'}],parent:null}));
			steps.push({snapshot:r.snapshot(),references:[{ref:made.rootRef,exists:true,active:true}]});
			r.commit(r.planDestroy(made.rootRef));
			steps.push({snapshot:r.snapshot(),references:[{ref:made.rootRef,exists:false,active:false}]});
			const before=JSON.stringify(r.snapshot());let rejected=0;
			try{r.planSpawn({nodes:[{prototypeId:'plain'}],parent:null})}catch(e){rejected++}
			try{VibeActors.restore(config)}catch(e){rejected++}
			if(rejected!==2||before!==JSON.stringify(r.snapshot()))throw Error('overflow or missing snapshot accepted');
			r.commit(r.planDestroy(made.rootRef));steps.push({snapshot:r.snapshot(),references:[]});
			return {config,steps};`,
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			vm, err := newVM(ctx, os.DirFS("../../web"), "runtime/actors.js")
			if err != nil {
				t.Fatal(err)
			}
			result, err := vm.RunString("JSON.stringify((()=>{" + script + "})())")
			if err != nil {
				t.Fatal(err)
			}
			var trace struct {
				Config json.RawMessage `json:"config"`
				Steps  []struct {
					Snapshot   json.RawMessage `json:"snapshot"`
					References []struct {
						Ref    json.RawMessage `json:"ref"`
						Exists bool            `json:"exists"`
						Active bool            `json:"active"`
					} `json:"references"`
				} `json:"steps"`
			}
			if err := json.Unmarshal([]byte(result.String()), &trace); err != nil {
				t.Fatal(err)
			}
			context, err := enginewire.ParseActorRegistryContext(trace.Config)
			if err != nil {
				t.Fatal(err)
			}
			var previous, coalesced *enginewire.ActorRegistry
			for i, step := range trace.Steps {
				current, err := enginewire.ParseActorRegistrySnapshot(step.Snapshot, context)
				if err != nil {
					t.Fatalf("step %d: %v", i, err)
				}
				if previous != nil {
					if err := enginewire.ValidateActorRegistryTransition(previous, current); err != nil {
						t.Fatalf("transition %d: %v", i, err)
					}
				}
				if i%7 == 0 || i == len(trace.Steps)-1 {
					if coalesced != nil {
						if err := enginewire.ValidateActorRegistryTransition(coalesced, current); err != nil {
							t.Fatalf("coalesced transition %d: %v", i, err)
						}
					}
					coalesced = current
				}
				for j, query := range step.References {
					ref, err := enginewire.ParseActorRef(query.Ref)
					if err != nil || current.Exists(ref) != query.Exists || current.EffectiveActive(ref) != query.Active {
						t.Fatalf("step %d ref %d: JS/Go mismatch: %v", i, j, err)
					}
				}
				previous = current
			}
			if len(trace.Steps) < 4 {
				t.Fatal("trace did not exercise transitions")
			}
			t.Logf("validated %d engine-VM snapshots, every transition and coalesced transitions", len(trace.Steps))
		})
	}
}
