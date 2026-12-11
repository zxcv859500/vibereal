package studioapp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"github.com/dop251/goja"
	"vibereal.studio/editor/internal/enginechild"
	"vibereal.studio/editor/internal/enginehost"
	"vibereal.studio/editor/internal/enginewire"
	"vibereal.studio/editor/internal/gameidentity"
	"vibereal.studio/editor/internal/savegame"
)

// TestSavegameRestoreEngineSubprocess is launched by the host integration
// check below so the restore start crosses the supervised OS-process boundary.
func TestSavegameRestoreEngineSubprocess(t *testing.T) {
	if os.Getenv("VIBEREAL_TEST_SAVEGAME_RESTORE_CHILD") != "1" {
		return
	}
	if err := enginechild.Run(os.DirFS("../../web"), os.Stdin, os.Stdout); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

// The host compiler emits the actual scene, behavior, identity basis, and
// actor catalog. A checkpoint is transported through Go into a fresh Goja VM;
// both VMs then advance the same next frame and compare their real snapshots.
func TestSavegameWorldCheckpointActualCompiledGoja(t *testing.T) {
	p := authoringProject()
	p.Version = 13
	p.Levels[0].Scene.Version = 12
	p.Levels[0].Scene.Logic.Version = 8
	questLogType := LogicTypeDescriptor{Version: logicTypeSchemaVersion, Root: LogicValueType{Kind: "array", Items: &LogicValueType{Kind: "string"}}}
	p.Levels[0].Scene.Logic.Variables = append(p.Levels[0].Scene.Logic.Variables,
		LogicVariable{ID: "questLog", Name: "퀘스트 일지", Scope: "game", Type: "array", TypeSchema: &questLogType, Initial: json.RawMessage(`["Find the key"]`)})
	p.Levels[0].Scene.Rules = &Rules{Mode: "race", Seconds: 60}
	p.Levels[0].Scene.Objects = append(p.Levels[0].Scene.Objects,
		Object{ID: "support", Name: "Support", Type: "entity", X: 4, Scale: 1, Components: &Components{
			Render:   &RenderComponent{Shape: "box"},
			Collider: &ColliderComponent{Kind: "static", Shape: "box", Mass: 1, Friction: .5, Bounce: 0, Size: Vector3{2, 1, 2}, Offset: Vector3{0, .5, 0}},
		}},
		Object{ID: "resting", Name: "Resting", Type: "entity", X: 4, Y: 1, Scale: 1, Components: &Components{
			Render:   &RenderComponent{Shape: "box"},
			Collider: &ColliderComponent{Kind: "dynamic", Shape: "box", Mass: 1, Friction: .5, Bounce: 0, Size: Vector3{1, 1, 1}, Offset: Vector3{0, .5, 0}},
		}},
		Object{ID: "floorBox", Name: "Floor Box", Type: "entity", X: 8, Y: .5, Scale: 1, Components: &Components{
			Render:   &RenderComponent{Shape: "box"},
			Collider: &ColliderComponent{Kind: "dynamic", Shape: "box", Mass: 1, Friction: .5, Bounce: 0, Size: Vector3{1, 1, 1}},
		}},
	)
	raw := contentProjectBytes(t, p)
	current, err := compileSavegameRuntime(raw, "a")
	if err != nil {
		t.Fatal("compile original runtime:", err)
	}
	basis, err := compileSavegameBasisInputs(raw, "a")
	if err != nil {
		t.Fatal("compile original checkpoint basis:", err)
	}
	scene, err := json.Marshal(current.Compiled.Scene)
	if err != nil {
		t.Fatal(err)
	}
	seed, err := seedRuntimeVisit(scene, json.RawMessage(`[]`), "source", "a", current.Compiled)
	if err != nil {
		t.Fatal("seed actual runtime:", err)
	}
	input, err := json.Marshal(fields{
		"basis": basis, "scene": current.Compiled.Scene, "behavior": current.Compiled.Behavior,
		"prototypes": current.Compiled.Prototypes, "config": seed.config,
		"contentHash": current.ContentHash, "catalogHash": current.Origins.CatalogHash,
	})
	if err != nil {
		t.Fatal(err)
	}

	control := savegameWorldVM(t, string(input), true)
	source := savegameWorldVM(t, string(input), true)
	for _, vm := range []*goja.Runtime{control, source} {
		savegameWorldRun(t, vm, `let supportContact=false,floorBoxContact=false;
		  for(let i=0;i<80&&(!supportContact||!floorBoxContact);i++){
		    world.advance(.05);
		    supportContact=physicsWorlds[0].raw.contacts.some(e=>
		      [physicsWorlds[0].raw.bodies.indexOf(e.bi),physicsWorlds[0].raw.bodies.indexOf(e.bj)].sort().join(',')==='2,3');
		    floorBoxContact=physicsWorlds[0].raw.contacts.some(e=>
		      [physicsWorlds[0].raw.bodies.indexOf(e.bi),physicsWorlds[0].raw.bodies.indexOf(e.bj)].sort().join(',')==='0,4');
		  }
		  if(!supportContact||!floorBoxContact)throw Error('dynamic support or ground-box fixture never contacted its support');
		  const journalUpdate=world.validateActions([{type:'set',variable:'game:questLog',value:{kind:'operation',op:'append',args:[{kind:'variable',variable:'game:questLog'},'Return to the keeper']}}]);
		  world.dispatch(journalUpdate);
		  if(JSON.stringify(world.snapshot().logic.variables['game:questLog'])!==JSON.stringify(['Find the key','Return to the keeper']))throw Error('live quest journal did not update before capture');
		  globalThis.initialContactPhysics=physicsObservation(physicsWorlds[0]);
		  const rotate=world.validateActions([{type:'rotate',target:{kind:'actor',actor:'support'},value:[0,45,0]}]);
		  world.dispatch(rotate);
		  const reshape=world.validateActions([
		    {type:'rotate',target:{kind:'actor',actor:'resting'},value:[0,30,0]},
		    {type:'move',target:{kind:'actor',actor:'resting'},value:[4,2,0]},
		    {type:'move',target:{kind:'actor',actor:'resting'},value:[4,1,0]}]);
		  world.dispatch(reshape);
		  world.advance(.05);
		  globalThis.convexContactPhysics=physicsObservation(physicsWorlds[0]);
		  const retireContactShape=world.validateActions([{type:'move',target:{kind:'actor',actor:'resting'},value:[4,2,0]}]);
		  world.dispatch(retireContactShape);
			world.input({keys:[],jump:1,interact:0,paused:false,blocked:false});
			world.advance(1/480);
			const contact=physicsWorlds[0].raw.contacts.find(e=>[physicsWorlds[0].raw.bodies.indexOf(e.bi),physicsWorlds[0].raw.bodies.indexOf(e.bj)].sort().join(',')==='2,3');
			if(!contact)throw Error('retired contact fixture disappeared before capture');
			physicsWorlds[0].raw.bodies[3].velocity.x=-0;contact.ri.x=-0`)
	}
	captured := savegameWorldRun(t, source, `JSON.stringify((()=>{
	  const before=JSON.stringify(world.snapshot());
	  const options={world,contentHash:item.contentHash,catalogHash:item.catalogHash};
	  const checkpoint=VibeWorldCheckpoint.capture(options);
	  const again=VibeWorldCheckpoint.capture(options);
	  if(checkpoint!==again)throw Error('world capture was nondeterministic');
	  if(JSON.stringify(world.snapshot())!==before)throw Error('capture mutated the source world');
	  if(/[^\x00-\x7f]/.test(checkpoint))throw Error('checkpoint is not ASCII');
	  const frame=world.snapshot();
	  return {checkpoint,physics:physicsObservation(physicsWorlds[0]),initialPhysics:initialContactPhysics,convexPhysics:convexContactPhysics,projection:{version:1,contentHash:item.contentHash,levels:[{
	    levelId:'a',catalogHash:item.catalogHash,registry:frame.registry,history:world.generationOrigins()
	  }]}};
	})())`).String()
	var saved struct {
		Checkpoint     string          `json:"checkpoint"`
		Physics        json.RawMessage `json:"physics"`
		InitialPhysics json.RawMessage `json:"initialPhysics"`
		ConvexPhysics  json.RawMessage `json:"convexPhysics"`
		Projection     json.RawMessage `json:"projection"`
	}
	if err := json.Unmarshal([]byte(captured), &saved); err != nil {
		t.Fatal("decode captured world:", err)
	}
	if saved.Checkpoint == "" || len(saved.Projection) == 0 {
		t.Fatal("world capture omitted checkpoint or identity history")
	}
	if identity, err := savegameCheckpointIdentity([]byte(saved.Checkpoint)); err != nil || len(identity.LevelIDs) != 1 || identity.LevelIDs[0] != "a" || identity.ContentHash != current.ContentHash {
		t.Fatal("host could not recover the actual checkpoint identity section:", identity, err)
	}
	var sourcePhysics struct {
		Accumulator float64 `json:"accumulator"`
		Time        float64 `json:"time"`
		Step        int     `json:"stepnumber"`
		Bodies      []struct {
			Type       int `json:"type"`
			SleepState int `json:"sleepState"`
		} `json:"bodies"`
		Contacts []any `json:"contacts"`
		Friction []any `json:"friction"`
	}
	if err := json.Unmarshal(saved.Physics, &sourcePhysics); err != nil {
		t.Fatal("decode captured raw physics:", err)
	}
	if sourcePhysics.Time <= 0 || sourcePhysics.Step == 0 || len(sourcePhysics.Bodies) < 5 {
		t.Fatalf("fixture did not execute actual Cannon physics: steps=%d bodies=%d", sourcePhysics.Step, len(sourcePhysics.Bodies))
	}
	if sourcePhysics.Accumulator <= 0 || sourcePhysics.Accumulator >= 1.0/120.0 {
		t.Fatalf("fixture did not capture a fractional fixed-step remainder: %.17g", sourcePhysics.Accumulator)
	}
	if len(sourcePhysics.Contacts) == 0 {
		t.Fatal("fixture did not produce a real Cannon contact")
	}
	var contactShapes []struct {
		ShapeA []any `json:"shapeA"`
		ShapeB []any `json:"shapeB"`
	}
	if err := json.Unmarshal(saved.Physics, &struct {
		Contacts *[]struct {
			ShapeA []any `json:"shapeA"`
			ShapeB []any `json:"shapeB"`
		} `json:"contacts"`
	}{Contacts: &contactShapes}); err != nil {
		t.Fatal("decode source contact shapes:", err)
	}
	reshapedSupportContact := false
	for _, contact := range contactShapes {
		if len(contact.ShapeA) >= 2 && len(contact.ShapeB) >= 2 &&
			((contact.ShapeA[0] == float64(2) && contact.ShapeB[0] == float64(3)) ||
				(contact.ShapeA[0] == float64(3) && contact.ShapeB[0] == float64(2))) {
			reshapedSupportContact = true
		}
	}
	if !reshapedSupportContact {
		t.Fatalf("committed affine reshape did not retain its real Cannon support contact: %+v", contactShapes)
	}
	retiredSupportContact := false
	for _, contact := range contactShapes {
		if len(contact.ShapeA) >= 3 && len(contact.ShapeB) >= 3 &&
			((contact.ShapeA[0] == float64(2) && contact.ShapeB[0] == float64(3)) ||
				(contact.ShapeA[0] == float64(3) && contact.ShapeB[0] == float64(2))) &&
			(contact.ShapeA[2] == "retired" || contact.ShapeB[2] == "retired") {
			retiredSupportContact = true
		}
	}
	if !retiredSupportContact {
		t.Fatalf("committed actor reshape did not retain a real contact to a retired source shape: %+v", contactShapes)
	}
	var initialPhysics, convexPhysics struct {
		Contacts []struct {
			A      int   `json:"a"`
			B      int   `json:"b"`
			ShapeA []any `json:"shapeA"`
			ShapeB []any `json:"shapeB"`
		} `json:"contacts"`
	}
	if err := json.Unmarshal(saved.InitialPhysics, &initialPhysics); err != nil {
		t.Fatal("decode initial source contacts:", err)
	}
	if err := json.Unmarshal(saved.ConvexPhysics, &convexPhysics); err != nil {
		t.Fatal("decode equal-convex contacts:", err)
	}
	equalConvexContact := false
	for _, contact := range convexPhysics.Contacts {
		if (contact.A == 2 && contact.B == 3 || contact.A == 3 && contact.B == 2) &&
			len(contact.ShapeA) >= 3 && len(contact.ShapeB) >= 3 && contact.ShapeA[2] == "live" && contact.ShapeB[2] == "live" {
			equalConvexContact = true
		}
	}
	if !equalConvexContact {
		t.Fatalf("fixture did not step real equal-Convex contact equations: %+v", convexPhysics.Contacts)
	}
	if sourcePhysics.Bodies[3].Type != 1 || sourcePhysics.Bodies[3].SleepState == 2 {
		t.Fatalf("affine-contact fixture was not captured at an awake dynamic boundary: %+v", sourcePhysics.Bodies[3])
	}
	controlPhysics := savegameWorldRun(t, control, `JSON.stringify(physicsObservation(physicsWorlds[0]))`).String()
	if got, want := savegameWorldNormalize(t, string(saved.Physics)), savegameWorldNormalize(t, controlPhysics); got != want {
		t.Fatalf("capture changed raw Cannon state\nwant %s\ngot  %s", want, got)
	}
	source.Interrupt("captured source retired")

	freshInput, err := json.Marshal(fields{"compiled": json.RawMessage(input), "checkpoint": saved.Checkpoint, "projection": saved.Projection})
	if err != nil {
		t.Fatal(err)
	}
	fresh := savegameWorldVM(t, string(freshInput), false)
	fresh.Set("freshInputJSON", string(freshInput))
	result, err := fresh.RunString(`JSON.stringify((()=>{
	  const saved=JSON.parse(freshInputJSON),item=saved.compiled;
	  const basis=VibeCheckpointIdentity.createBasis(item.basis.identity);
	  const declarations=VibeCheckpointIdentity.createBindingBasis(basis,item.basis.declarations);
	  const scene=VibeEngine.validate(item.scene,[]);
	  const program=VibeRuntimePrograms.validate(item.behavior,scene.objects,item.prototypes);
	  const source={...scene,logic:program.logic};
	  const context={config:{...item.config,session:'target'},prototypes:item.prototypes,programs:program.programs};
	  const prepareOptions={source,context,basis,declarations,targetSession:'target',portalCatalog:[],projectFunctions:program.projectFunctions};
	  const names=['metadata','identity','simulation','physics','behavior','ui'],magic='VIBE-WORLD-CHECKPOINT/1\n';
	  function partsOf(checkpoint){let at=magic.length;const parts={};for(const name of names){const colon=checkpoint.indexOf(':',at),length=Number(checkpoint.slice(at,colon)),start=colon+1,end=start+length;parts[name]=checkpoint.slice(start,end);at=end+1;}if(at!==checkpoint.length)throw Error('bad test bundle framing');return parts;}
	  const physicsData=VibeCheckpointCodec.decode(partsOf(saved.checkpoint).physics),restingBody=physicsData.bodies.find(value=>value.key.kind==='actor'&&value.key.ref.actorId==='resting');
	  if(!restingBody||JSON.stringify(restingBody.inertiaBasis.position)===JSON.stringify(restingBody.vectors.position)&&
	    JSON.stringify(restingBody.inertiaBasis.quaternion)===JSON.stringify(restingBody.quaternions.quaternion))
	    throw Error('fixture does not separate the last mass-property basis from current dynamic pose');
	  function bundleOf(parts){return magic+names.map(name=>String(parts[name].length)+':'+parts[name]+'\n').join('');}
	  function rejectWithRollback(label,mutate,reservation){
	    const parts=partsOf(saved.checkpoint),data=VibeCheckpointCodec.decode(parts.physics);mutate(data);
	    parts.physics=VibeCheckpointCodec.encode(data);
	    const budget=VibeCheckpointCodec.createBudget({maxBytes:VibeWorldCheckpoint.limits.aggregateBytes,usedBytes:reservation});
	    let token=null,rejected=false;try{token=VibeWorldCheckpoint.prepare({...prepareOptions,checkpoint:bundleOf(parts),budget});}catch{rejected=true;}
	    if(token){VibeWorldCheckpoint.disposeCandidate(token);throw Error(label+' tamper was accepted');}
	    if(!rejected||VibeCheckpointCodec.getBudget(budget).usedBytes!==reservation)throw Error(label+' failure did not roll back the shared budget');
	  }
	  rejectWithRollback('inertia',data=>{const body=data.bodies.find(value=>value.key.kind==='actor'&&value.key.ref.actorId==='resting');
	    if(!body||body.vectors.inertia[0]<=0)throw Error('dynamic source inertia fixture missing');
	    body.vectors.inertia[0]*=2;body.vectors.invInertia[0]=1/body.vectors.inertia[0];},73);
	  rejectWithRollback('negative-zero shape ordinal',data=>{if(!data.contacts.length)throw Error('contact equation fixture missing');data.contacts[0].shapeA.ordinal=-0;},91);
	  const token=VibeWorldCheckpoint.prepare({...prepareOptions,checkpoint:saved.checkpoint});
	  const resumed=VibeWorldCheckpoint.consumeCandidate(token);
	  let secondConsumeRejected=false;
	  try{VibeWorldCheckpoint.consumeCandidate(token);}catch{secondConsumeRejected=true;}
	  if(!secondConsumeRejected)throw Error('whole-world candidate was consumed twice');
	  const world=resumed.world;
	  if(!world.isStarted())throw Error('restored world is not runnable');
	  if(JSON.stringify(world.snapshot().logic.variables['game:questLog'])!==JSON.stringify(['Find the key','Return to the keeper']))throw Error('checkpoint did not restore the quest journal');
	  const restoredResting=physicsWorlds[0].raw.bodies[3],restoredContact=physicsWorlds[0].raw.contacts.find(e=>
	    [physicsWorlds[0].raw.bodies.indexOf(e.bi),physicsWorlds[0].raw.bodies.indexOf(e.bj)].sort().join(',')==='2,3');
	  if(!Object.is(restoredResting.velocity.x,-0)||!restoredContact||!Object.is(restoredContact.ri.x,-0))
	    throw Error('actual Cannon Vec3 hydration lost negative zero');
		const beforePartial=physicsObservation(physicsWorlds[0]);
		world.advance(1/480);
		const partialPhysics=physicsObservation(physicsWorlds[0]);
		if(partialPhysics.stepnumber!==beforePartial.stepnumber)throw Error('fractional continuation invented a physics step');
		world.advance(1/240);
		const firstPhysics=physicsObservation(physicsWorlds[0]);
		if(firstPhysics.stepnumber!==beforePartial.stepnumber+1)throw Error('fractional continuation lost its next physics step');
	  for(let i=0;i<24;i++)world.advance(.05);
	  const settledPhysics=physicsObservation(physicsWorlds[0]);
	  world.input({keys:[],jump:1,interact:0,paused:false,blocked:false});
	  world.advance(.05);
	  const resting=world.reference('resting');
	  world.setActive(resting,false);world.advance(.05);world.setActive(resting,true);world.advance(.05);
		const beforeLong=world.snapshot(),beforeLongPhysics=physicsObservation(physicsWorlds[0]);
		world.advance(1.3);
		const afterLong=world.snapshot(),afterLongPhysics=physicsObservation(physicsWorlds[0]);
		return {frame:afterLong,physics:afterLongPhysics,firstPhysics,partialPhysics,settledPhysics,inputBaseline:resumed.inputBaseline,
		  longClock:{playTimeDelta:afterLong.playTime-beforeLong.playTime,remainingDelta:beforeLong.status.remaining-afterLong.status.remaining,
		    physicsTimeDelta:afterLongPhysics.time-beforeLongPhysics.time,physicsStepsDelta:afterLongPhysics.stepnumber-beforeLongPhysics.stepnumber}};
	})())`)
	if err != nil {
		t.Fatal("prepare and continue captured world:", err)
	}
	controlSnapshot := savegameWorldRun(t, control, `const beforePartial=physicsObservation(physicsWorlds[0]);
	  world.advance(1/480);const partialPhysics=physicsObservation(physicsWorlds[0]);
	  if(partialPhysics.stepnumber!==beforePartial.stepnumber)throw Error('control fractional step advanced early');
	  world.advance(1/240);const firstPhysics=physicsObservation(physicsWorlds[0]);
	  if(firstPhysics.stepnumber!==beforePartial.stepnumber+1)throw Error('control fractional step was lost');
	  for(let i=0;i<24;i++)world.advance(.05);
	  const settledPhysics=physicsObservation(physicsWorlds[0]);
	  world.input({keys:[],jump:1,interact:0,paused:false,blocked:false});world.advance(.05);
	  const resting=world.reference('resting');world.setActive(resting,false);world.advance(.05);world.setActive(resting,true);world.advance(.05);
	  const beforeLong=world.snapshot(),beforeLongPhysics=physicsObservation(physicsWorlds[0]);
	  world.advance(1.3);const afterLong=world.snapshot(),afterLongPhysics=physicsObservation(physicsWorlds[0]);
	  JSON.stringify({frame:afterLong,physics:afterLongPhysics,firstPhysics,partialPhysics,settledPhysics,
	    longClock:{playTimeDelta:afterLong.playTime-beforeLong.playTime,remainingDelta:beforeLong.status.remaining-afterLong.status.remaining,
	      physicsTimeDelta:afterLongPhysics.time-beforeLongPhysics.time,physicsStepsDelta:afterLongPhysics.stepnumber-beforeLongPhysics.stepnumber}})`).String()
	var resumed, uninterrupted struct {
		Frame          json.RawMessage `json:"frame"`
		Physics        json.RawMessage `json:"physics"`
		FirstPhysics   json.RawMessage `json:"firstPhysics"`
		PartialPhysics json.RawMessage `json:"partialPhysics"`
		SettledPhysics json.RawMessage `json:"settledPhysics"`
		LongClock      struct {
			PlayTimeDelta     float64 `json:"playTimeDelta"`
			RemainingDelta    int     `json:"remainingDelta"`
			PhysicsTimeDelta  float64 `json:"physicsTimeDelta"`
			PhysicsStepsDelta int     `json:"physicsStepsDelta"`
		} `json:"longClock"`
		InputBaseline struct {
			Jump     int `json:"jump"`
			Interact int `json:"interact"`
		} `json:"inputBaseline"`
	}
	if err := json.Unmarshal([]byte(result.String()), &resumed); err != nil {
		t.Fatal("decode restored simulation:", err)
	}
	if err := json.Unmarshal([]byte(controlSnapshot), &uninterrupted); err != nil {
		t.Fatal("decode uninterrupted simulation:", err)
	}
	if resumed.InputBaseline.Jump != 1 || resumed.InputBaseline.Interact != 0 {
		t.Fatalf("accepted input edge baseline changed during restore: %+v", resumed.InputBaseline)
	}
	var firstPhysics struct {
		Bodies []struct {
			Velocity []float64 `json:"velocity"`
		} `json:"bodies"`
	}
	if err := json.Unmarshal(resumed.FirstPhysics, &firstPhysics); err != nil {
		t.Fatal("decode first restored physical step:", err)
	}
	if len(firstPhysics.Bodies) < 2 || len(firstPhysics.Bodies[1].Velocity) != 3 || firstPhysics.Bodies[1].Velocity[1] < 1 {
		t.Fatalf("captured jump edge did not produce its one physical jump: %+v", firstPhysics.Bodies)
	}
	var finalPhysics struct {
		Bodies []struct {
			Velocity   []float64 `json:"velocity"`
			SleepState int       `json:"sleepState"`
		} `json:"bodies"`
	}
	if err := json.Unmarshal(resumed.Physics, &finalPhysics); err != nil {
		t.Fatal("decode continued physical state:", err)
	}
	if len(finalPhysics.Bodies) < 2 || len(finalPhysics.Bodies[1].Velocity) != 3 || finalPhysics.Bodies[1].Velocity[1] > 1 {
		t.Fatalf("repeated accepted input counter triggered another jump: %+v", finalPhysics.Bodies)
	}
	var settledPhysics struct {
		Bodies []struct {
			SleepState int `json:"sleepState"`
		} `json:"bodies"`
	}
	if err := json.Unmarshal(resumed.SettledPhysics, &settledPhysics); err != nil {
		t.Fatal("decode settled physical state:", err)
	}
	if len(settledPhysics.Bodies) < 4 || settledPhysics.Bodies[3].SleepState != 2 {
		t.Fatalf("resting dynamic actor did not enter Cannon sleep during continued play: %+v", settledPhysics.Bodies)
	}
	if resumed.LongClock.RemainingDelta != 1 || resumed.LongClock.PlayTimeDelta < 0.099999999 || resumed.LongClock.PlayTimeDelta > 0.100000001 ||
		resumed.LongClock.PhysicsTimeDelta < 0.199999999 || resumed.LongClock.PhysicsTimeDelta > 0.200000001 || resumed.LongClock.PhysicsStepsDelta != 12 {
		t.Fatalf("long elapsed did not preserve the timer/full-elapsed and physics/clamped-elapsed split: %+v", resumed.LongClock)
	}
	if got, want := savegameWorldNormalize(t, string(resumed.Frame)), savegameWorldNormalize(t, string(uninterrupted.Frame)); got != want {
		t.Fatalf("fresh compiled world differs after its next frame\nwant %s\ngot  %s", want, got)
	}
	if got, want := savegameWorldNormalize(t, string(resumed.Physics)), savegameWorldNormalize(t, string(uninterrupted.Physics)); got != want {
		t.Fatalf("restored raw Cannon state differs after its next frame\nwant %s\ngot  %s", want, got)
	}
}

// A previous data version is captured by a real compiled runtime, then
// transformed and prepared against the new source in an independent Goja VM.
func TestSavegameWorldCheckpointMigrationActualCompiledGoja(t *testing.T) {
	testSavegameWorldCheckpointMigrationActualCompiledGoja(t, "a")
}

func TestSavegameWorldCheckpointMigrationFallbackLevelActualCompiledGoja(t *testing.T) {
	testSavegameWorldCheckpointMigrationActualCompiledGoja(t, "b")
}

func testSavegameWorldCheckpointMigrationActualCompiledGoja(t *testing.T, newLevelID string) {
	oldProject := authoringProject()
	oldProject.StartLevelID, oldProject.ActiveLevelID = "a", "a"
	oldProject.Levels[0].ID = "a"
	oldProject.Levels[0].Scene.Logic.Variables = append(oldProject.Levels[0].Scene.Logic.Variables,
		LogicVariable{ID: "score", Name: "Score", Scope: "game", Type: "number", Initial: json.RawMessage(`7`)})
	oldIdentity := saveIdentityFixture(t)
	oldIdentity.DataVersion = 1
	oldProject.Identity = oldIdentity
	oldRaw := contentProjectBytes(t, oldProject)
	oldRuntime, err := compileSavegameRuntime(oldRaw, "a")
	if err != nil {
		t.Fatal("compile version-one runtime:", err)
	}
	oldBasis, err := compileSavegameBasisInputs(oldRaw, "a")
	if err != nil {
		t.Fatal("compile version-one checkpoint basis:", err)
	}
	oldScene, err := json.Marshal(oldRuntime.Compiled.Scene)
	if err != nil {
		t.Fatal(err)
	}
	oldVisit, err := seedRuntimeVisit(oldScene, json.RawMessage(`[]`), "migration_source", "a", oldRuntime.Compiled)
	if err != nil {
		t.Fatal("seed version-one runtime:", err)
	}
	oldInput, err := json.Marshal(fields{
		"basis": oldBasis, "scene": oldRuntime.Compiled.Scene, "behavior": oldRuntime.Compiled.Behavior,
		"prototypes": oldRuntime.Compiled.Prototypes, "config": oldVisit.config,
		"contentHash": oldRuntime.ContentHash, "catalogHash": oldRuntime.Origins.CatalogHash,
	})
	if err != nil {
		t.Fatal(err)
	}
	oldVM := savegameWorldVM(t, string(oldInput), true)
	checkpoint := savegameWorldRun(t, oldVM, `VibeWorldCheckpoint.capture({world,contentHash:item.contentHash,catalogHash:item.catalogHash})`).String()

	newProject := oldProject.editable()
	newProject.Levels[0].ID = newLevelID
	newProject.StartLevelID, newProject.ActiveLevelID = newLevelID, newLevelID
	newProject.Levels[0].Scene.Logic.Variables = []LogicVariable{
		newProject.Levels[0].Scene.Logic.Variables[0],
		{ID: "points", Name: "Points", Scope: "game", Type: "number", Initial: json.RawMessage(`0`)},
		{ID: "lives", Name: "Lives", Scope: "game", Type: "number", Initial: json.RawMessage(`3`)},
	}
	newIdentity := *oldIdentity
	newIdentity.Version = gameidentity.MigrationSettingsVersion
	newIdentity.DataVersion = 2
	fallbacks := []gameidentity.LevelFallback{}
	if newLevelID != "a" {
		fallbacks = append(fallbacks, gameidentity.LevelFallback{From: "a", To: newLevelID})
	}
	newIdentity.Migrations = &gameidentity.MigrationPlan{Steps: []gameidentity.MigrationStep{{
		FromVersion: 1, ToVersion: 2,
		VariableRenames:    []gameidentity.VariableRename{{From: "game:score", To: "game:points"}},
		VariableDefaults:   []gameidentity.VariableDefault{{Key: "game:lives", Value: json.RawMessage(`4`)}},
		EnumMappings:       []gameidentity.EnumMapping{},
		LevelFallbacks:     fallbacks,
		ContinuationPolicy: "preserve-compatible",
	}}}
	newProject.Identity = &newIdentity
	newRaw, err := newProject.portable()
	if err != nil {
		t.Fatal("encode version-two project:", err)
	}
	document := savegame.Document{
		Metadata: savegame.Metadata{
			GameID: oldIdentity.GameID, Slot: "manual-1", SavedAt: "2026-12-05T00:00:00Z",
			LevelID: "a", ContentHash: oldRuntime.ContentHash, DataVersion: 1,
			RuntimeVersion: currentSavegameRuntimeVersion,
		},
		Checkpoint: []byte(checkpoint),
	}
	prepared, err := prepareSavegameRestoreCandidateInputFromDocument(newRaw, document, "manual-1", "migration_target")
	if err != nil {
		t.Fatal("prepare migrated restore candidate:", err)
	}
	freshInput, err := json.Marshal(fields{
		"compiled": fields{
			"basis": prepared.Basis, "scene": prepared.Source, "behavior": prepared.Behavior,
			"prototypes": prepared.Prototypes, "config": json.RawMessage(prepared.Config),
			"targetSession": prepared.TargetSession,
		},
		"checkpoint": prepared.Checkpoint, "portalCatalog": prepared.PortalCatalog,
		"migrationPlan":   json.RawMessage(prepared.MigrationPlan),
		"fromDataVersion": prepared.FromDataVersion, "toDataVersion": prepared.ToDataVersion,
	})
	if err != nil {
		t.Fatal("encode migrated restore candidate:", err)
	}
	fresh := savegameWorldVM(t, string(freshInput), false)
	fresh.Set("migrationInputJSON", string(freshInput))
	result := savegameWorldRun(t, fresh, `JSON.stringify((()=>{
	  const saved=JSON.parse(migrationInputJSON),item=saved.compiled;
	  const basis=VibeCheckpointIdentity.createBasis(item.basis.identity);
	  const declarations=VibeCheckpointIdentity.createBindingBasis(basis,item.basis.declarations);
	  const scene=VibeEngine.validate(item.scene,[]);
	  const program=VibeRuntimePrograms.validate(item.behavior,scene.objects,item.prototypes);
	  const source={...scene,logic:program.logic};
	  const context={config:item.config,prototypes:item.prototypes,programs:program.programs};
	  const token=VibeWorldCheckpoint.prepare({checkpoint:saved.checkpoint,source,context,basis,declarations,
	    targetSession:item.targetSession,portalCatalog:saved.portalCatalog,projectFunctions:program.projectFunctions,
	    migrationPlan:saved.migrationPlan,fromDataVersion:saved.fromDataVersion,toDataVersion:saved.toDataVersion});
	  const restored=VibeWorldCheckpoint.consumeCandidate(token),values=restored.world.snapshot().logic.variables;
	  return {started:restored.world.isStarted(),levelId:restored.world.snapshot().registry.levelId,score:values['game:points'],old:values['game:score'],lives:values['game:lives']};
	})())`).String()
	var got struct {
		Started bool     `json:"started"`
		LevelID string   `json:"levelId"`
		Score   *float64 `json:"score"`
		Old     *float64 `json:"old"`
		Lives   *float64 `json:"lives"`
	}
	if err := json.Unmarshal([]byte(result), &got); err != nil {
		t.Fatal("decode migrated world:", err)
	}
	if !got.Started || got.LevelID != newLevelID || got.Score == nil || *got.Score != 7 || got.Old != nil || got.Lives == nil || *got.Lives != 4 {
		t.Fatalf("restored world did not apply the declared version migration: %+v", got)
	}
	assertCapturedWorldCheckpointChildStartTestAtLevel(t, newRaw, prepared, newLevelID)
}

func TestSavegamePhysicsCheckpointPlaneBoxProxyActualCompiledGoja(t *testing.T) {
	source := savegameWorldVM(t, `{}`, false)
	fixture := savegameWorldRun(t, source, `JSON.stringify((()=>{
	  const world=new VibePhysics.World({gravity:9.81}),spec={kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0};
	  const body=world.add(spec,{x:0,y:.5,z:0},{x:.5,y:.5,z:.5}),ref={session:'source',levelId:'a',actorId:'box',generation:1};
	  let contact=false;
	  for(let i=0;i<30&&!contact;i++){world.advance(.05);contact=world.raw.contacts.some(e=>e.bi===body||e.bj===body);}
	  if(!contact)throw Error('direct Box never contacted the default Plane');
	  const before=physicsObservation(world),proxy=before.contacts.some(e=>(e.a===0&&e.b===1||e.a===1&&e.b===0)&&
	    (e.shapeA[2]==='box-proxy'||e.shapeB[2]==='box-proxy'));
	  if(!proxy)throw Error('Plane/Box narrowphase did not use the source-owned convex proxy');
	  const checkpoint=world.captureCheckpoint({bodies:[{body,ref}]});
	  world.advance(.05);
	  return {checkpoint,next:physicsObservation(world)};
	})())`).String()
	var saved struct {
		Checkpoint string          `json:"checkpoint"`
		Next       json.RawMessage `json:"next"`
	}
	if err := json.Unmarshal([]byte(fixture), &saved); err != nil || saved.Checkpoint == "" {
		t.Fatal("capture actual Plane/Box physics:", err)
	}
	source.Interrupt("captured Plane/Box source retired")

	target := savegameWorldVM(t, `{}`, false)
	target.Set("boxCheckpoint", saved.Checkpoint)
	resumed := savegameWorldRun(t, target, `JSON.stringify((()=>{
	  const sourceRef={session:'source',levelId:'a',actorId:'box',generation:1},targetRef={...sourceRef,session:'target'};
	  const identity={sourceSession:'source',classifyReference(ref){return JSON.stringify(ref)===JSON.stringify(sourceRef)?'live':'foreign';},remapReference(){return targetRef;}};
	  const actors={exists(ref){return JSON.stringify(ref)===JSON.stringify(targetRef);},reference(id){if(id!=='box')throw Error('unexpected box actor');return targetRef;},isActive(){return true;}};
	  const prepared=VibePhysics.prepareCheckpoint({checkpoint:boxCheckpoint,gravity:9.81,extent:null,actors,identity,bindings:[{
	    ref:targetRef,spec:{kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0},half:{x:.5,y:.5,z:.5},shapeMatrix:null,fixedRotation:false,attachedExpected:true}]});
	  prepared.world.advance(.05);
	  return physicsObservation(prepared.world);
	})())`).String()
	if got, want := savegameWorldNormalize(t, resumed), savegameWorldNormalize(t, string(saved.Next)); got != want {
		t.Fatalf("fresh Plane/Box proxy candidate differs after its next step\nwant %s\ngot  %s", want, got)
	}
}

func TestSavegameWorldCheckpointActualCompiledGojaUI(t *testing.T) {
	p := authoringProject()
	p.Version = 13
	oldIdentity := saveIdentityFixture(t)
	oldIdentity.DataVersion = 1
	p.Identity = oldIdentity
	p.Levels[0].Scene.Logic.Variables = append(p.Levels[0].Scene.Logic.Variables,
		LogicVariable{ID: "starts", Name: "Starts", Scope: "level", Type: "number", Initial: json.RawMessage(`0`)})
	p.Levels[0].Scene.Logic.Rules[0].Actions = append(p.Levels[0].Scene.Logic.Rules[0].Actions,
		LogicAction{Type: "add", Variable: "level:starts", Value: json.RawMessage(`1`)})
	p.UI = cloneGameUI(gameUITestProject(t).UI)
	p.UI.Version = 2
	p.UI.Images = []GameUIImage{}
	for screenIndex := range p.UI.Screens {
		screen := &p.UI.Screens[screenIndex]
		screen.Levels = []string{"a"}
		nodes := make([]GameUINode, 0, len(screen.Nodes))
		for _, node := range screen.Nodes {
			if node.Type != "image" {
				node.Bindings = nil
				nodes = append(nodes, node)
			}
		}
		screen.Nodes = nodes
		if screen.Role == "hud" {
			// A modal gameplay screen must keep consuming input after a whole-world
			// checkpoint is prepared in a fresh UI runtime.
			screen.Modal = true
			uiActionButton(t, screen).OnClick = &GameUIOnClick{Kind: "actions", Actions: []LogicAction{{
				Type: "add", Variable: "level:starts", Value: json.RawMessage(`1`),
			}}}
			for nodeIndex := range screen.Nodes {
				if screen.Nodes[nodeIndex].ID == "coins" {
					screen.Nodes[nodeIndex].Bindings = &GameUIBindings{Text: &GameUIBinding{
						Variable: "level:starts", Type: "number", Fallback: json.RawMessage(`0`),
					}}
				}
			}
		}
	}
	p.Levels = append(p.Levels, Level{ID: "b", Scene: clonePrefabScene(p.Levels[0].Scene)})
	raw, err := p.portable()
	if err != nil {
		t.Fatal("encode version-one UI checkpoint project:", err)
	}
	current, err := compileSavegameRuntime(raw, "a")
	if err != nil {
		t.Fatal("compile original runtime:", err)
	}
	basis, err := compileSavegameBasisInputs(raw, "a")
	if err != nil {
		t.Fatal("compile original checkpoint basis:", err)
	}
	other, err := compileSavegameRuntime(raw, "b")
	if err != nil {
		t.Fatal("compile visited-level runtime:", err)
	}
	otherBasis, err := compileSavegameBasisInputs(raw, "b")
	if err != nil {
		t.Fatal("compile visited-level checkpoint basis:", err)
	}
	basis.Identity.Levels = append(basis.Identity.Levels, otherBasis.Identity.Levels...)
	basis.Declarations.Levels = append(basis.Declarations.Levels, otherBasis.Declarations.Levels...)
	scene, err := json.Marshal(current.Compiled.Scene)
	if err != nil {
		t.Fatal(err)
	}
	seed, err := seedRuntimeVisit(scene, json.RawMessage(`[]`), "source", "a", current.Compiled)
	if err != nil {
		t.Fatal("seed actual runtime:", err)
	}
	var behavior struct {
		UIActions json.RawMessage `json:"uiActions"`
	}
	if err := json.Unmarshal(current.Compiled.Behavior, &behavior); err != nil {
		t.Fatal("decode compiled UI actions:", err)
	}
	otherScene, err := json.Marshal(other.Compiled.Scene)
	if err != nil {
		t.Fatal("encode visited-level scene:", err)
	}
	otherSeed, err := seedRuntimeVisit(otherScene, json.RawMessage(`[]`), "source", "b", other.Compiled)
	if err != nil {
		t.Fatal("seed visited-level runtime:", err)
	}
	otherInput, err := json.Marshal(fields{
		"scene": other.Compiled.Scene, "behavior": other.Compiled.Behavior,
		"prototypes": other.Compiled.Prototypes, "config": otherSeed.config,
		"catalogHash": other.Origins.CatalogHash,
	})
	if err != nil {
		t.Fatal("encode visited-level inputs:", err)
	}
	uiConfig := fields{
		"ui": p.UI, "imageSizes": fields{}, "levelId": "a", "visitEpoch": "source_visit",
		"resourceRevision": 1, "phase": "playing", "compiledActions": behavior.UIActions,
	}
	input, err := json.Marshal(fields{
		"basis": basis, "scene": current.Compiled.Scene, "behavior": current.Compiled.Behavior,
		"prototypes": current.Compiled.Prototypes, "config": seed.config, "uiConfig": uiConfig,
		"other":       json.RawMessage(otherInput),
		"contentHash": current.ContentHash, "catalogHash": current.Origins.CatalogHash,
	})
	if err != nil {
		t.Fatal(err)
	}
	control := savegameWorldVM(t, string(input), true)
	source := savegameWorldVM(t, string(input), true)
	for _, vm := range []*goja.Runtime{control, source} {
		savegameWorldRun(t, vm, `(()=>{
		  const before=world.snapshot(),controller=before.camera.controller?.actorId,pose=before.poses.find(p=>p.id===controller);
		  if(!pose)throw Error('modal input fixture has no controller');
		  uiRuntime.input({keys:['KeyD','Space'],jump:1,interact:0,paused:false});uiRuntime.advance(.05);
		  const after=world.snapshot(),next=after.poses.find(p=>p.id===controller);
		  if(after.playTime<=before.playTime||!next||next.p[0]!==pose.p[0]||next.p[2]!==pose.p[2])
		    throw Error('modal gameplay input either stopped time or leaked movement');
		})()`)
		savegameWorldRun(t, vm, savegameWorldClick(1, "source_visit", 1, ""))
		savegameWorldRun(t, vm, `uiRuntime.advance(.35);`)
		savegameWorldRun(t, vm, savegameWorldIntent(2, "source_visit", 1, "pause"))
	}
	captured := savegameWorldRun(t, source, `JSON.stringify((()=>{
	  const frame=uiRuntime.snapshot(1280,720,1);
	  const options={world,runtime:uiRuntime,contentHash:item.contentHash,catalogHash:item.catalogHash};
	  const other=item.other,otherScene=VibeEngine.validate(other.scene,[]),otherProgram=VibeRuntimePrograms.validate(other.behavior,otherScene.objects,other.prototypes);
	  const otherWorld=VibeSimulation.create({...otherScene,logic:otherProgram.logic},[],otherProgram.projectFunctions,
	    {config:other.config,prototypes:other.prototypes,programs:otherProgram.programs},{deferStart:true});
	  const otherFrame=otherWorld.snapshot(),identityLevels=[{levelId:'b',catalogHash:other.catalogHash,registry:otherFrame.registry,history:otherWorld.generationOrigins()}];
	  const checkpoint=VibeWorldCheckpoint.capture({...options,identityLevels});otherWorld.dispose();
	  const savedFrame=world.snapshot();
	  return {checkpoint,projection:{version:1,contentHash:item.contentHash,levels:[{
	    levelId:'a',catalogHash:item.catalogHash,registry:savedFrame.registry,history:world.generationOrigins()
	  },...identityLevels]},uiProjections:frame.ui.projections};
	})())`).String()
	var saved struct {
		Checkpoint    string          `json:"checkpoint"`
		Projection    json.RawMessage `json:"projection"`
		UIProjections json.RawMessage `json:"uiProjections"`
	}
	if err := json.Unmarshal([]byte(captured), &saved); err != nil {
		t.Fatal("decode captured UI world:", err)
	}
	if saved.Checkpoint == "" || len(saved.Projection) == 0 || len(saved.UIProjections) == 0 {
		t.Fatal("world/UI capture omitted required state")
	}
	preparedRestore, err := prepareSavegameRestoreCandidateInput(raw, saved.Checkpoint, []string{"a", "b"}, "ipc_ui_candidate")
	if err != nil {
		t.Fatal("prepare host inputs for UI child restore:", err)
	}
	uiJSON, err := json.Marshal(p.UI)
	if err != nil {
		t.Fatal("encode UI child restore catalog:", err)
	}
	uiStart := &enginewire.GameUIStart{Version: enginewire.RuntimeUIVersion, UI: uiJSON, ImageSizes: map[string]enginewire.GameUIImageSize{},
		Phase: "playing", Viewport: enginewire.GameUIViewport{Width: float64(p.UI.ReferenceSize[0]), Height: float64(p.UI.ReferenceSize[1]), Revision: 1},
		GameState: map[string]json.RawMessage{}}
	assertCapturedWorldCheckpointChildStartTest(t, raw, preparedRestore, uiStart)
	source.Interrupt("captured UI world retired")
	freshInput, err := json.Marshal(fields{
		"compiled": json.RawMessage(input), "checkpoint": saved.Checkpoint,
		"projection": saved.Projection,
	})
	if err != nil {
		t.Fatal(err)
	}
	fresh := savegameWorldVM(t, string(freshInput), false)
	fresh.Set("freshInputJSON", string(freshInput))
	result, err := fresh.RunString(`JSON.stringify((()=>{
	  const saved=JSON.parse(freshInputJSON),item=saved.compiled;
	  const basis=VibeCheckpointIdentity.createBasis(item.basis.identity);
	  const declarations=VibeCheckpointIdentity.createBindingBasis(basis,item.basis.declarations);
	  const scene=VibeEngine.validate(item.scene,[]);
	  const program=VibeRuntimePrograms.validate(item.behavior,scene.objects,item.prototypes);
	  const source={...scene,logic:program.logic};
	  const context={config:{...item.config,session:'target'},prototypes:item.prototypes,programs:program.programs};
	  const owner={visitEpoch:'fresh_visit',resourceRevision:2,viewport:{width:1280,height:720,revision:1}};
		const common={checkpoint:saved.checkpoint,source,context,basis,declarations,targetSession:'target',portalCatalog:[],projectFunctions:program.projectFunctions};
		const failedBudget=VibeCheckpointCodec.createBudget({maxBytes:VibeWorldCheckpoint.limits.aggregateBytes,usedBytes:137});
		let failedMessage='';
		try{VibeWorldCheckpoint.prepare({...common,budget:failedBudget,ui:{config:item.uiConfig,owner:{...owner,viewport:{width:0,height:720,revision:1}}}});}
		catch(error){failedMessage=String(error.message);}
		const releasedPhysics=physicsWorlds[physicsWorlds.length-1];
		if(!failedMessage.includes('invalid checkpoint viewport')||VibeCheckpointCodec.getBudget(failedBudget).usedBytes!==137||
		  !releasedPhysics||releasedPhysics.raw.bodies.length!==0)
		  throw Error('UI preparation failure did not roll back budget and staged simulation physics');
	  const token=VibeWorldCheckpoint.prepare({checkpoint:saved.checkpoint,source,context,basis,declarations,
	    targetSession:'target',portalCatalog:[],projectFunctions:program.projectFunctions,
	    ui:{config:item.uiConfig,owner}});
	  const resumed=VibeWorldCheckpoint.consumeCandidate(token),world=resumed.world,runtime=resumed.runtime;
	  if(!runtime||!world.isStarted())throw Error('restored playing UI/world is not runnable');
	  const staged=resumed.preview;
	  if(staged.ui.phase!=='paused')throw Error('UI pause phase was not restored');
	  if(world.snapshot().logic.variables['level:starts']!==2)throw Error('restore replayed start/UI actions');
	  const hud=staged.ui.projections.find(p=>p.screenId==='hud');
	  if(hud.nodes.find(n=>n.id==='coins').resolvedText!=='2')throw Error('staged HUD projection did not restore captured values');
	  const oldButton=hud.nodes.find(n=>n.id==='increment'),old=runtime.apply({seq:1,kind:'activate',visitEpoch:'source_visit',resourceRevision:1,
	    frame:staged.ui.frame,viewportRevision:1,screenId:'hud',nodeId:'increment',x:oldButton.rect[0]+1,y:oldButton.rect[1]+1});
	  if(old.status!=='rejected'||old.reason!=='staleVisit'||world.snapshot().logic.variables['level:starts']!==2)
	    throw Error('old UI epoch executed during the fresh visit');
	  const frame=runtime.snapshot(1280,720,1),button=frame.ui.projections.find(p=>p.screenId==='hud').nodes.find(n=>n.id==='increment');
	  const current=runtime.apply({seq:2,kind:'activate',visitEpoch:'fresh_visit',resourceRevision:2,frame:frame.ui.frame,
	    viewportRevision:1,screenId:'hud',nodeId:'increment',x:button.rect[0]+1,y:button.rect[1]+1});
	  if(current.status!=='applied'||world.snapshot().logic.variables['level:starts']!==3)
	    throw Error('fresh UI action failed after restored visit');
	  const resumeFrame=runtime.snapshot(1280,720,1),resume=runtime.apply({seq:3,kind:'intent',intent:'resume',visitEpoch:'fresh_visit',resourceRevision:2,
	    frame:resumeFrame.ui.frame,viewportRevision:1});
	  if(resume.status!=='applied'||resume.phase!=='playing')throw Error('fresh UI visit did not resume explicitly');
	  const beforeModal=world.snapshot(),controller=beforeModal.camera.controller?.actorId,pose=beforeModal.poses.find(p=>p.id===controller);
	  const baseline=world.checkpointInputBaseline();runtime.input({keys:['KeyD','Space'],jump:baseline.jump+1,interact:baseline.interact,paused:false});
	  runtime.advance(.05);
	  const afterModal=world.snapshot(),nextPose=afterModal.poses.find(p=>p.id===controller);
	  if(afterModal.playTime<=beforeModal.playTime||!nextPose||nextPose.p[0]!==pose.p[0]||nextPose.p[2]!==pose.p[2])
	    throw Error('restored modal UI either stopped time or leaked fresh input into gameplay');
	  const after=runtime.snapshot(1280,720,1);
	  return {world:world.snapshot(),uiProjections:after.ui.projections};
	})())`)
	if err != nil {
		t.Fatal("prepare and continue compiled UI world:", err)
	}
	savegameWorldRun(t, control, savegameWorldClick(3, "source_visit", 1, ""))
	savegameWorldRun(t, control, savegameWorldIntent(4, "source_visit", 1, "resume"))
	savegameWorldRun(t, control, `(()=>{const baseline=world.checkpointInputBaseline();uiRuntime.input({keys:['KeyD','Space'],jump:baseline.jump+1,interact:baseline.interact,paused:false});uiRuntime.advance(.05);})()`)
	var controlResult struct {
		World         json.RawMessage `json:"world"`
		UIProjections json.RawMessage `json:"uiProjections"`
	}
	controlResultJSON := savegameWorldRun(t, control, `JSON.stringify({world:world.snapshot(),uiProjections:uiRuntime.snapshot(1280,720,1).ui.projections})`).String()
	if err := json.Unmarshal([]byte(controlResultJSON), &controlResult); err != nil {
		t.Fatal("decode uninterrupted UI world:", err)
	}
	var resumedResult struct {
		World         json.RawMessage `json:"world"`
		UIProjections json.RawMessage `json:"uiProjections"`
	}
	if err := json.Unmarshal([]byte(result.String()), &resumedResult); err != nil {
		t.Fatal("decode resumed UI world:", err)
	}
	if got, want := savegameWorldNormalize(t, string(resumedResult.World)), savegameWorldNormalize(t, string(controlResult.World)); got != want {
		t.Fatalf("restored UI world differs after continued action\nwant %s\ngot  %s", want, got)
	}
	if string(resumedResult.UIProjections) != string(controlResult.UIProjections) {
		t.Fatalf("restored UI projection differs after continued action\nwant %s\ngot  %s", controlResult.UIProjections, resumedResult.UIProjections)
	}
	var savedProjection, stagedProjection []any
	if err := json.Unmarshal(saved.UIProjections, &savedProjection); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(resumedResult.UIProjections, &stagedProjection); err != nil {
		t.Fatal(err)
	}
	if len(savedProjection) != len(stagedProjection) || len(savedProjection) != 1 {
		t.Fatalf("restored UI projection count differs: saved %d, staged %d", len(savedProjection), len(stagedProjection))
	}

	titleInput, err := json.Marshal(fields{
		"basis": basis, "scene": current.Compiled.Scene, "behavior": current.Compiled.Behavior,
		"prototypes": current.Compiled.Prototypes, "config": seed.config,
		"uiConfig": fields{"ui": p.UI, "imageSizes": fields{}, "levelId": "a", "visitEpoch": "title_visit",
			"resourceRevision": 3, "phase": "title", "compiledActions": behavior.UIActions},
		"contentHash": current.ContentHash, "catalogHash": current.Origins.CatalogHash,
	})
	if err != nil {
		t.Fatal("encode title checkpoint fixture:", err)
	}
	titleSource := savegameWorldVM(t, string(titleInput), true)
	titleCapture := savegameWorldRun(t, titleSource, `JSON.stringify((()=>{
	  if(world.isStarted())throw Error('title source started before an authorized start');
	  const checkpoint=VibeWorldCheckpoint.capture({world,runtime:uiRuntime,contentHash:item.contentHash,catalogHash:item.catalogHash});
	  const frame=world.snapshot();
	  return {checkpoint,projection:{version:1,contentHash:item.contentHash,levels:[{levelId:'a',catalogHash:item.catalogHash,
	    registry:frame.registry,history:world.generationOrigins()}]}};
	})())`).String()
	titleSource.Interrupt("captured title world retired")
	var savedTitle struct {
		Checkpoint string          `json:"checkpoint"`
		Projection json.RawMessage `json:"projection"`
	}
	if err := json.Unmarshal([]byte(titleCapture), &savedTitle); err != nil {
		t.Fatal("decode captured title world:", err)
	}
	titleFreshInput, err := json.Marshal(fields{"compiled": json.RawMessage(titleInput), "checkpoint": savedTitle.Checkpoint, "projection": savedTitle.Projection})
	if err != nil {
		t.Fatal("encode fresh title input:", err)
	}
	titleFresh := savegameWorldVM(t, string(titleFreshInput), false)
	titleFresh.Set("freshInputJSON", string(titleFreshInput))
	titleResult, err := titleFresh.RunString(`JSON.stringify((()=>{
	  const saved=JSON.parse(freshInputJSON),item=saved.compiled;
	  const basis=VibeCheckpointIdentity.createBasis(item.basis.identity);
	  const declarations=VibeCheckpointIdentity.createBindingBasis(basis,item.basis.declarations);
	  const scene=VibeEngine.validate(item.scene,[]),program=VibeRuntimePrograms.validate(item.behavior,scene.objects,item.prototypes);
	  const source={...scene,logic:program.logic},context={config:{...item.config,session:'title_target'},prototypes:item.prototypes,programs:program.programs};
	  const owner={visitEpoch:'title_target_visit',resourceRevision:4,viewport:{width:1280,height:720,revision:1}};
	  const token=VibeWorldCheckpoint.prepare({checkpoint:saved.checkpoint,source,context,basis,declarations,targetSession:'title_target',portalCatalog:[],
	    projectFunctions:program.projectFunctions,ui:{config:item.uiConfig,owner}});
	  const resumed=VibeWorldCheckpoint.consumeCandidate(token),world=resumed.world;
	  if(world.isStarted()||resumed.preview.ui.phase!=='title'||world.snapshot().logic.variables['level:starts']!==0)
	    throw Error('title candidate replayed or authorized a world start');
	  world.start();
	  if(!world.isStarted()||world.snapshot().logic.variables['level:starts']!==1)
	    throw Error('explicit title start did not run exactly once');
	  return {started:world.isStarted(),starts:world.snapshot().logic.variables['level:starts'],phase:resumed.runtime.snapshot(1280,720,1).ui.phase};
	})())`)
	if err != nil {
		t.Fatal("prepare and explicitly start title candidate:", err)
	}
	var titleResultValue struct {
		Started bool   `json:"started"`
		Starts  int    `json:"starts"`
		Phase   string `json:"phase"`
	}
	if err := json.Unmarshal([]byte(titleResult.String()), &titleResultValue); err != nil {
		t.Fatal("decode resumed title world:", err)
	}
	if !titleResultValue.Started || titleResultValue.Starts != 1 || titleResultValue.Phase != "title" {
		t.Fatalf("title candidate start boundary differs: %+v", titleResultValue)
	}

	fallbackProject := p.editable()
	fallbackProject.Levels[0].ID = "c"
	fallbackProject.StartLevelID, fallbackProject.ActiveLevelID = "c", "c"
	for index := range fallbackProject.UI.Screens {
		fallbackProject.UI.Screens[index].Levels = []string{"c"}
	}
	fallbackIdentity := gameidentity.CloneSettings(oldIdentity)
	fallbackIdentity.Version = gameidentity.MigrationSettingsVersion
	fallbackIdentity.DataVersion = 2
	fallbackIdentity.Migrations = &gameidentity.MigrationPlan{Steps: []gameidentity.MigrationStep{{
		FromVersion: 1, ToVersion: 2,
		VariableRenames:    []gameidentity.VariableRename{},
		VariableDefaults:   []gameidentity.VariableDefault{},
		EnumMappings:       []gameidentity.EnumMapping{},
		LevelFallbacks:     []gameidentity.LevelFallback{{From: "a", To: "c"}},
		ContinuationPolicy: "preserve-compatible",
	}}}
	fallbackProject.Identity = fallbackIdentity
	fallbackRaw, err := fallbackProject.portable()
	if err != nil {
		t.Fatal("encode fallback UI project:", err)
	}
	document := savegame.Document{Metadata: savegame.Metadata{
		GameID: oldIdentity.GameID, Slot: "manual-1", SavedAt: "2026-12-05T00:00:00Z",
		LevelID: "a", ContentHash: current.ContentHash, DataVersion: 1, RuntimeVersion: currentSavegameRuntimeVersion,
	}, Checkpoint: []byte(saved.Checkpoint)}
	fallbackPrepared, err := prepareSavegameRestoreCandidateInputFromDocument(fallbackRaw, document, "manual-1", "migration_ui_target")
	if err != nil {
		t.Fatal("prepare fallback UI checkpoint:", err)
	}
	var fallbackBehavior struct {
		UIActions json.RawMessage `json:"uiActions"`
	}
	if err := json.Unmarshal(fallbackPrepared.Behavior, &fallbackBehavior); err != nil {
		t.Fatal("decode fallback UI actions:", err)
	}
	fallbackUIConfig := fields{
		"ui": fallbackProject.UI, "imageSizes": fields{}, "levelId": "c", "visitEpoch": "migration_ui_source",
		"resourceRevision": 1, "phase": "playing", "compiledActions": fallbackBehavior.UIActions,
	}
	fallbackInput, err := json.Marshal(fields{
		"scene": fallbackPrepared.Source, "behavior": fallbackPrepared.Behavior,
		"prototypes": fallbackPrepared.Prototypes, "config": json.RawMessage(fallbackPrepared.Config),
		"uiConfig": fallbackUIConfig, "basis": fallbackPrepared.Basis,
		"targetSession": fallbackPrepared.TargetSession, "checkpoint": saved.Checkpoint,
		"portalCatalog": fallbackPrepared.PortalCatalog, "projectFunctions": fallbackPrepared.ProjectFunctions,
		"migrationPlan":   json.RawMessage(fallbackPrepared.MigrationPlan),
		"fromDataVersion": fallbackPrepared.FromDataVersion, "toDataVersion": fallbackPrepared.ToDataVersion,
	})
	if err != nil {
		t.Fatal("encode fallback UI restore input:", err)
	}
	fallbackVM := savegameWorldVM(t, string(fallbackInput), false)
	fallbackVM.Set("fallbackInputJSON", string(fallbackInput))
	fallbackResult, err := fallbackVM.RunString(`JSON.stringify((()=>{
	  const input=JSON.parse(fallbackInputJSON),basis=VibeCheckpointIdentity.createBasis(input.basis.identity);
	  const declarations=VibeCheckpointIdentity.createBindingBasis(basis,input.basis.declarations);
	  const scene=VibeEngine.validate(input.scene,[]),program=VibeRuntimePrograms.validate(input.behavior,scene.objects,input.prototypes);
	  const source={...scene,logic:program.logic},context={config:input.config,prototypes:input.prototypes,programs:program.programs};
	  const owner={visitEpoch:'migration_ui_restored',resourceRevision:2,viewport:{width:1280,height:720,revision:1}};
	  const token=VibeWorldCheckpoint.prepare({checkpoint:input.checkpoint,source,context,basis,declarations,targetSession:input.targetSession,
	    portalCatalog:input.portalCatalog,projectFunctions:program.projectFunctions,migrationPlan:input.migrationPlan,
	    fromDataVersion:input.fromDataVersion,toDataVersion:input.toDataVersion,ui:{config:input.uiConfig,owner}});
	  const restored=VibeWorldCheckpoint.consumeCandidate(token),snapshot=restored.world.snapshot(),frame=restored.runtime.snapshot(1280,720,1);
	  const hud=frame.ui.projections.find(value=>value.screenId==='hud');
	  return {levelId:snapshot.registry.levelId,phase:frame.ui.phase,starts:snapshot.logic.variables['level:starts'],coins:hud.nodes.find(value=>value.id==='coins').resolvedText};
	})())`)
	if err != nil {
		t.Fatal("prepare migrated UI/world checkpoint:", err)
	}
	var fallbackState struct {
		LevelID string  `json:"levelId"`
		Phase   string  `json:"phase"`
		Starts  float64 `json:"starts"`
		Coins   string  `json:"coins"`
	}
	if err := json.Unmarshal([]byte(fallbackResult.String()), &fallbackState); err != nil {
		t.Fatal("decode migrated UI/world checkpoint:", err)
	}
	if fallbackState.LevelID != "c" || fallbackState.Phase != "paused" || fallbackState.Starts != 2 || fallbackState.Coins != "2" {
		t.Fatalf("level fallback did not preserve UI/world state: %+v", fallbackState)
	}
}

func savegameWorldClick(seq int, visitEpoch string, revision int, after string) string {
	return `(()=>{
	  const frame=uiRuntime.snapshot(1280,720,1),projection=frame.ui.projections.find(p=>p.screenId==='hud');
	  const button=projection.nodes.find(n=>n.id==='increment');
	  const receipt=uiRuntime.apply({seq:` + strconv.Itoa(seq) + `,kind:'activate',visitEpoch:'` + visitEpoch + `',resourceRevision:` + strconv.Itoa(revision) + `,
	    frame:frame.ui.frame,viewportRevision:1,screenId:'hud',nodeId:'increment',x:button.rect[0]+1,y:button.rect[1]+1});
	  if(receipt.status!=='applied')throw Error('source UI action was not applied');
	  ` + after + `
	})()`
}

// Consume the exact checkpoint returned by the real host/child IPC test in a
// separately initialized Goja runtime compiled from the same original project.
// This remains CPU candidate preparation; it does not swap live native assets.
func assertCapturedWorldCheckpointFreshGojaTest(t *testing.T, project GameProject, checkpoint string) {
	t.Helper()
	raw := contentProjectBytes(t, project)
	prepared, err := prepareSavegameRestoreCandidateInput(raw, checkpoint, []string{"a", "b"}, "ipc_candidate")
	if err != nil {
		t.Fatal("prepare host side of actual IPC restore candidate:", err)
	}
	input, err := json.Marshal(fields{
		"compiled": fields{
			"basis": prepared.Basis, "scene": prepared.Source, "behavior": prepared.Behavior,
			"prototypes": prepared.Prototypes, "config": json.RawMessage(prepared.Config),
			"targetSession": prepared.TargetSession,
		},
		"checkpoint": prepared.Checkpoint, "portalCatalog": prepared.PortalCatalog,
	})
	if err != nil {
		t.Fatal(err)
	}
	vm := savegameWorldVM(t, string(input), false)
	vm.Set("ipcCandidateInputJSON", string(input))
	result := savegameWorldRun(t, vm, `JSON.stringify((()=>{
	  const input=JSON.parse(ipcCandidateInputJSON),item=input.compiled;
	  const basis=VibeCheckpointIdentity.createBasis(item.basis.identity);
	  const declarations=VibeCheckpointIdentity.createBindingBasis(basis,item.basis.declarations);
	  const scene=VibeEngine.validate(item.scene,[]);
	  const program=VibeRuntimePrograms.validate(item.behavior,scene.objects,item.prototypes);
	  const source={...scene,logic:program.logic};
	  const context={config:item.config,prototypes:item.prototypes,programs:program.programs};
	  const token=VibeWorldCheckpoint.prepare({checkpoint:input.checkpoint,source,context,basis,declarations,
	    targetSession:item.targetSession,portalCatalog:input.portalCatalog,projectFunctions:program.projectFunctions});
	  const world=VibeWorldCheckpoint.consumeCandidate(token),snapshot=world.world.snapshot();
	  return {started:world.world.isStarted(),session:snapshot.registry.session,levelId:snapshot.registry.levelId,
	    nextGeneration:snapshot.registry.nextGeneration,phase:snapshot.logic.variables['game:phase']};
	})())`)
	var got struct {
		Started        bool    `json:"started"`
		Session        string  `json:"session"`
		LevelID        string  `json:"levelId"`
		NextGeneration uint64  `json:"nextGeneration"`
		Phase          float64 `json:"phase"`
	}
	if err := json.Unmarshal([]byte(result.String()), &got); err != nil {
		t.Fatal("decode fresh IPC candidate:", err)
	}
	if !got.Started || got.Session != "ipc_candidate" || got.LevelID != "a" || got.NextGeneration != 3 || got.Phase != 2 {
		t.Fatal("actual IPC checkpoint did not prepare the expected fresh world", got)
	}
	assertCapturedWorldCheckpointChildStartTest(t, raw, prepared)
}

func assertCapturedWorldCheckpointChildStartTest(t *testing.T, raw json.RawMessage, prepared *savegameRestoreCandidateInput, uiStart ...*enginewire.GameUIStart) {
	assertCapturedWorldCheckpointChildStartTestAtLevel(t, raw, prepared, "a", uiStart...)
}

func assertCapturedWorldCheckpointChildStartTestAtLevel(t *testing.T, raw json.RawMessage, prepared *savegameRestoreCandidateInput, levelID string, uiStart ...*enginewire.GameUIStart) {
	t.Helper()
	candidate, err := prepared.enginewireCandidate()
	if err != nil {
		t.Fatal("build bounded engine child restore request:", err)
	}
	compiled, err := compileSavegameRuntime(raw, levelID)
	if err != nil {
		t.Fatal("compile engine child source:", err)
	}
	scene, err := json.Marshal(compiled.Compiled.Scene)
	if err != nil {
		t.Fatal("encode engine child scene:", err)
	}
	visit, err := seedRuntimeVisit(scene, json.RawMessage(`[]`), prepared.TargetSession, levelID, compiled.Compiled)
	if err != nil {
		t.Fatal("seed engine child target session:", err)
	}
	lifecycle, err := json.Marshal(fields{"config": json.RawMessage(visit.config), "prototypes": visit.prototypes, "behavior": visit.behavior})
	if err != nil {
		t.Fatal("encode engine child lifecycle:", err)
	}
	start := enginewire.Start{
		Version: enginewire.Version, Type: "start", Scene: visit.scene, Colliders: []enginewire.Collider{},
		ProjectFunctions: visit.library, Lifecycle: lifecycle, VisitEpoch: "ipc_restore_visit", ResourceRevision: 2,
		CheckpointBasis:  &enginewire.CheckpointBasis{Version: 1, ContentHash: prepared.ContentHash, CatalogHash: prepared.CatalogHash},
		RestoreCandidate: candidate,
	}
	if len(uiStart) > 0 {
		start.UI = uiStart[0]
	}
	encoded, err := enginewire.Marshal(start, enginewire.MaxStartWithRestoreBytes-1)
	if err != nil {
		t.Fatal("marshal engine child restore start:", err)
	}
	if start, err = enginewire.ValidateStart(encoded); err != nil {
		t.Fatal("validate engine child restore start:", err)
	}
	in, send := io.Pipe()
	receive, out := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- enginechild.Run(os.DirFS("../../web"), in, out)
		_ = out.Close()
	}()
	if err := enginewire.Write(send, start, enginewire.MaxStartWithRestoreBytes); err != nil {
		_ = send.Close()
		_ = receive.Close()
		t.Fatal("write engine child restore start:", err)
	}
	reader := bufio.NewReader(receive)
	read := func(limit int) []byte {
		t.Helper()
		result := make(chan struct {
			line []byte
			err  error
		}, 1)
		go func() {
			line, err := enginewire.ReadLine(reader, limit)
			result <- struct {
				line []byte
				err  error
			}{line, err}
		}()
		select {
		case got := <-result:
			if got.err != nil {
				t.Fatal("read engine child restore output:", got.err)
			}
			return got.line
		case <-time.After(2 * time.Minute):
			_ = send.Close()
			_ = receive.Close()
			t.Fatal("engine child restore output timed out")
			return nil
		}
	}
	if line := read(enginewire.MaxFrameBytes); enginewire.ValidateReady(line) != nil {
		_ = send.Close()
		t.Fatalf("engine child rejected the restore candidate before ready: %s", line)
	}
	packetLine := read(enginewire.MaxRuntimePacketBytes)
	packet, err := enginewire.ParsePacket(packetLine)
	if err != nil || packet.Type != "frame" {
		_ = send.Close()
		t.Fatalf("engine child did not publish the restored first frame: %s (%v)", packetLine, err)
	}
	validator, err := enginewire.NewFrameValidator(start)
	if err != nil {
		_ = send.Close()
		t.Fatal(err)
	}
	if err := validator.Validate(packet.Frame); err != nil {
		_ = send.Close()
		t.Fatal("validate restored engine child frame:", err)
	}
	var frame struct {
		Registry enginewire.ActorRegistrySnapshot `json:"registry"`
		Logic    struct {
			Variables map[string]json.RawMessage `json:"variables"`
		} `json:"logic"`
		UI struct {
			Phase string `json:"phase"`
		} `json:"ui"`
	}
	if err := json.Unmarshal(packet.Frame, &frame); err != nil {
		_ = send.Close()
		t.Fatal("decode restored engine child frame:", err)
	}
	if frame.Registry.Session != prepared.TargetSession || frame.Registry.LevelID != levelID {
		_ = send.Close()
		t.Fatalf("engine child did not consume the checkpoint into the target session: registry=%+v", frame.Registry)
	}
	if len(prepared.MigrationPlan) > 0 {
		var points, lives float64
		if json.Unmarshal(frame.Logic.Variables["game:points"], &points) != nil ||
			json.Unmarshal(frame.Logic.Variables["game:lives"], &lives) != nil || points != 7 || lives != 4 {
			_ = send.Close()
			t.Fatalf("engine child did not apply the declared migration values: points=%v lives=%v", points, lives)
		}
	} else if start.UI != nil {
		var starts float64
		if json.Unmarshal(frame.Logic.Variables["level:starts"], &starts) != nil || frame.UI.Phase != "paused" || starts != 2 {
			_ = send.Close()
			t.Fatalf("engine child did not restore UI phase/state: phase=%q starts=%v", frame.UI.Phase, starts)
		}
	} else {
		var phase float64
		if json.Unmarshal(frame.Logic.Variables["game:phase"], &phase) != nil || frame.Registry.NextGeneration != 3 || phase != 2 {
			_ = send.Close()
			t.Fatalf("engine child did not consume the checkpoint state: registry=%+v phase=%v", frame.Registry, phase)
		}
	}
	_ = send.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal("stop restored engine child after first frame:", err)
		}
	case <-time.After(10 * time.Second):
		_ = receive.Close()
		t.Fatal("restored engine child did not stop after EOF")
	}
	_ = receive.Close()

	// Exercise the public host API and its supervised child process with the
	// same candidate. This covers start-envelope sizing, process startup,
	// restored first-frame validation, and reliable delivery through Stream.
	host := enginehost.New(enginehost.Config{
		Command: func(ctx context.Context) (*exec.Cmd, error) {
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSavegameRestoreEngineSubprocess$")
			cmd.Env = append(os.Environ(), "VIBEREAL_TEST_SAVEGAME_RESTORE_CHILD=1")
			return cmd, nil
		},
		StartupTimeout: 90 * time.Second,
		FrameTimeout:   60 * time.Second,
		ReconnectGrace: 5 * time.Second,
		MaxSessions:    1,
	})
	defer host.Close()
	runID, err := host.StartLifecycle(start.Scene, []enginehost.Collider{}, start.ProjectFunctions, enginehost.LifecycleOptions{
		Context: start.Lifecycle, VisitEpoch: start.VisitEpoch, ResourceRevision: start.ResourceRevision,
		UI: start.UI, CheckpointBasis: start.CheckpointBasis, RestoreCandidate: candidate,
	})
	if err != nil {
		t.Fatal("start supervised restore candidate:", err)
	}
	stream, err := host.Subscribe(runID)
	if err != nil {
		t.Fatal("subscribe to supervised restore candidate:", err)
	}
	defer stream.Close()
	streamCtx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	line, err := stream.Next(streamCtx)
	if err != nil {
		t.Fatal("read supervised restored frame:", err)
	}
	packet, err = enginewire.ParsePacket(line)
	if err != nil || packet.Type != "frame" {
		t.Fatalf("supervised host did not deliver restored frame: %s (%v)", line, err)
	}
	validator, err = enginewire.NewFrameValidator(start) // Each supervised child starts a new frame/UI sequence.
	if err != nil {
		t.Fatal("create supervised restore frame validator:", err)
	}
	if err := validator.Validate(packet.Frame); err != nil {
		t.Fatal("validate supervised restored frame:", err)
	}
	if err := json.Unmarshal(packet.Frame, &frame); err != nil {
		t.Fatal("decode supervised restored frame:", err)
	}
	if frame.Registry.Session != prepared.TargetSession || frame.Registry.LevelID != levelID {
		t.Fatalf("supervised host delivered wrong restore session: registry=%+v", frame.Registry)
	}
	if len(prepared.MigrationPlan) > 0 {
		var points, lives float64
		if json.Unmarshal(frame.Logic.Variables["game:points"], &points) != nil ||
			json.Unmarshal(frame.Logic.Variables["game:lives"], &lives) != nil || points != 7 || lives != 4 {
			t.Fatalf("supervised host lost migrated world state: points=%v lives=%v", points, lives)
		}
	} else if start.UI != nil {
		var starts float64
		if json.Unmarshal(frame.Logic.Variables["level:starts"], &starts) != nil || frame.UI.Phase != "paused" || starts != 2 {
			t.Fatalf("supervised host lost restored UI state: phase=%q starts=%v", frame.UI.Phase, starts)
		}
	} else {
		var phase float64
		if json.Unmarshal(frame.Logic.Variables["game:phase"], &phase) != nil || frame.Registry.NextGeneration != 3 || phase != 2 {
			t.Fatalf("supervised host lost restored world state: registry=%+v phase=%v", frame.Registry, phase)
		}
	}
}

func savegameWorldIntent(seq int, visitEpoch string, revision int, intent string) string {
	return `(()=>{
	  const frame=uiRuntime.snapshot(1280,720,1);
	  const receipt=uiRuntime.apply({seq:` + strconv.Itoa(seq) + `,kind:'intent',intent:'` + intent + `',visitEpoch:'` + visitEpoch + `',resourceRevision:` + strconv.Itoa(revision) + `,
	    frame:frame.ui.frame,viewportRevision:1});
	  if(receipt.status!=='applied')throw Error('source UI intent was not applied');
	})()`
}

func savegameWorldVM(t *testing.T, input string, startWorld bool) *goja.Runtime {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	t.Cleanup(cancel)
	vm := goja.New()
	context.AfterFunc(ctx, func() { vm.Interrupt(ctx.Err()) })
	vm.Set("encodeUTF8", func(s string) goja.ArrayBuffer { return vm.NewArrayBuffer([]byte(s)) })
	savegameWorldRun(t, vm, `globalThis.window=globalThis;globalThis.self=globalThis;
	  globalThis.structuredClone=x=>JSON.parse(JSON.stringify(x));
	  globalThis.TextEncoder=class {encode(s=""){return new Uint8Array(encodeUTF8(String(s)));}};
	  globalThis.console={log(){},warn(){},error(){},info(){},debug(){}};
	  if(!Object.hasOwn)Object.hasOwn=(o,k)=>Object.prototype.hasOwnProperty.call(o,k);`)
	for _, name := range []string{
		"scene/transforms.js", "scene/value_types.js", "scene/components.js", "scene/format.js", "scene/runtime_programs.js",
		"vendor/cannon.min.js", "physics.js", "runtime/actors.js", "runtime/simulation_lifecycle.js",
		"runtime/behavior.js", "runtime/simulation.js", "game-ui/layout.js", "game-ui/runtime.js",
		"runtime/checkpoint_identity.js", "runtime/checkpoint_codec.js", "runtime/checkpoint_bundle.js",
	} {
		source, err := os.ReadFile("../../web/" + name)
		if err != nil {
			t.Fatal(name, err)
		}
		if _, err := vm.RunScript(name, string(source)); err != nil {
			t.Fatal(name, err)
		}
		if name == "physics.js" {
			savegameWorldRun(t, vm, `globalThis.physicsWorlds=[];
			  globalThis.physicsShapeOwners=new WeakMap();
			  const RealPhysicsWorld=VibePhysics.World;
			  const preparePhysicsCheckpoint=VibePhysics.prepareCheckpoint;
			  const observeBody=(body,C)=>{for(const shape of body.shapes){physicsShapeOwners.set(shape,body);if(shape instanceof C.Box)physicsShapeOwners.set(shape.convexPolyhedronRepresentation,body);}};
			  const originalPrepare=RealPhysicsWorld.prototype.prepare,originalReshape=RealPhysicsWorld.prototype.reshapeAffine;
			  RealPhysicsWorld.prototype.prepare=function(...args){const body=originalPrepare.apply(this,args);observeBody(body,this.C);return body;};
			  RealPhysicsWorld.prototype.reshapeAffine=function(body,...args){observeBody(body,this.C);const result=originalReshape.call(this,body,...args);observeBody(body,this.C);return result;};
			  function ObservedPhysicsWorld(...args){const value=new RealPhysicsWorld(...args);observeBody(value.raw.bodies[0],value.C);physicsWorlds.push(value);return value;}
			  ObservedPhysicsWorld.prototype=RealPhysicsWorld.prototype;
			  Object.assign(ObservedPhysicsWorld,RealPhysicsWorld);
			  VibePhysics.World=ObservedPhysicsWorld;
			  VibePhysics.prepareCheckpoint=input=>{const value=preparePhysicsCheckpoint(input);for(const body of value.world.raw.bodies)observeBody(body,value.world.C);physicsWorlds.push(value.world);return value;};
			  globalThis.physicsObservation=value=>{
			    const raw=value.raw,index=body=>raw.bodies.indexOf(body);
			    const shapeKey=shape=>{const owner=physicsShapeOwners.get(shape);if(!owner)return [-1,-1,'unknown'];
			      const bodyIndex=raw.bodies.indexOf(owner);for(let ordinal=0;ordinal<owner.shapes.length;ordinal++){
			        const current=owner.shapes[ordinal];if(current===shape)return [bodyIndex,ordinal,'live'];
			        if(current.convexPolyhedronRepresentation===shape)return [bodyIndex,ordinal,'box-proxy'];
			      }return [bodyIndex,-1,'retired'];};
			    const vector=v=>v?.toArray?.()??null,matrix=m=>m?.elements?.slice?.()??null;
			    const equation=e=>({a:index(e.bi),b:index(e.bj),enabled:e.enabled,minForce:e.minForce,maxForce:e.maxForce,
			      spook:[e.a,e.b,e.eps],jacobianA:[vector(e.jacobianElementA.spatial),vector(e.jacobianElementA.rotational)],
			      jacobianB:[vector(e.jacobianElementB.spatial),vector(e.jacobianElementB.rotational)],ri:vector(e.ri),rj:vector(e.rj)});
			    return {accumulator:value.accumulator,time:raw.time,stepnumber:raw.stepnumber,dt:raw.dt,
			      bodies:raw.bodies.map(body=>({type:body.type,mass:body.mass,sleepState:body.sleepState,timeLastSleepy:body.timeLastSleepy,
			        position:vector(body.position),quaternion:vector(body.quaternion),velocity:vector(body.velocity),angularVelocity:vector(body.angularVelocity),
			        force:vector(body.force),torque:vector(body.torque),previousPosition:vector(body.previousPosition),interpolatedPosition:vector(body.interpolatedPosition),
			        interpolatedQuaternion:vector(body.interpolatedQuaternion),inertia:vector(body.inertia),invInertia:vector(body.invInertia),
			        invInertiaWorld:matrix(body.invInertiaWorld),invInertiaWorldSolve:matrix(body.invInertiaWorldSolve),shapes:body.shapes.map(s=>s.type)})),
			      sap:{order:raw.broadphase.axisList.map(index),axisIndex:raw.broadphase.axisIndex,dirty:raw.broadphase.dirty,useBoundingBoxes:raw.broadphase.useBoundingBoxes},
			      collisions:raw.bodies.flatMap((a,i)=>raw.bodies.slice(i+1).map(b=>[!!raw.collisionMatrix.get(a,b),!!raw.collisionMatrixPrevious.get(a,b)])),
			      contacts:raw.contacts.map(e=>({...equation(e),shapeA:shapeKey(e.si),shapeB:shapeKey(e.sj),normal:vector(e.ni),restitution:e.restitution})),
			      friction:raw.frictionEquations.map(e=>({...equation(e),tangent:vector(e.t)}))};
			  };`)
		}
	}
	vm.Set("compiledInputJSON", input)
	if startWorld {
		savegameWorldRun(t, vm, `globalThis.item=JSON.parse(compiledInputJSON);
		  const scene=VibeEngine.validate(item.scene,[]);
		  const program=VibeRuntimePrograms.validate(item.behavior,scene.objects,item.prototypes);
		  globalThis.source={...scene,logic:program.logic};
		  globalThis.context={config:item.config,prototypes:item.prototypes,programs:program.programs};
		  globalThis.world=VibeSimulation.create(source,[],program.projectFunctions,context,item.uiConfig?{deferStart:true}:{});
		  globalThis.uiRuntime=item.uiConfig?VibeGameUIRuntime.create(item.uiConfig,world):null;`)
	}
	return vm
}

func savegameWorldRun(t *testing.T, vm *goja.Runtime, code string) goja.Value {
	t.Helper()
	value, err := vm.RunString(code)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func savegameWorldNormalize(t *testing.T, input string) string {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(input), &value); err != nil {
		t.Fatal("decode world frame:", err)
	}
	var normalize func(any) any
	normalize = func(value any) any {
		switch item := value.(type) {
		case []any:
			for i := range item {
				item[i] = normalize(item[i])
			}
			return item
		case map[string]any:
			for key, child := range item {
				if key == "debuggerTrace" || key == "functionTrace" || key == "ruleTrace" || key == "componentTrace" {
					delete(item, key)
				} else if key == "session" && (child == "source" || child == "target") {
					item[key] = "same"
				} else {
					item[key] = normalize(child)
				}
			}
			return item
		default:
			return value
		}
	}
	canonical, err := json.Marshal(normalize(value))
	if err != nil {
		t.Fatal("normalize world frame:", err)
	}
	return string(canonical)
}
