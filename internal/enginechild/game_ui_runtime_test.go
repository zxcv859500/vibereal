package enginechild

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"vibereal.studio/editor/internal/enginewire"
)

// This is the real embedded JS VM and physics implementation, not the new
// engine wire protocol: host/child transport still needs explicit negotiation.
func TestGameUIRuntimeActualEngineVM(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	vm, err := newVM(ctx, os.DirFS("../../web"), "scene/transforms.js", "scene/components.js", "scene/format.js", "vendor/cannon.min.js", "physics.js", "runtime/behavior.js", "runtime/simulation.js", "game-ui/layout.js", "game-ui/runtime.js")
	if err != nil {
		t.Fatal(err)
	}
	value, err := vm.RunString(`JSON.stringify((()=>{
      const add=(variable,value=1)=>({type:'add',variable,value});
      const source=VibeEngine.validate({version:10,name:'UI VM',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},
        objects:[{id:'hero',name:'hero',type:'player',x:0,y:0,z:0,scale:1},{id:'gate',name:'gate',type:'gate',x:5,y:0,z:0,scale:1}],
        logic:{version:6,variables:[{id:'n',name:'n',scope:'level',type:'number',initial:0}],signals:[],functions:[],
        rules:[{id:'start',name:'start',event:{type:'start'},conditions:[],once:false,actions:[add('level:n',10),{type:'wait',seconds:0},add('level:n',100)]}]}});
      const rect={anchor:[0,0],pivot:[0,0],position:[0,0],size:[100,100]};
      const root={id:'root',name:'root',type:'container',parent:'',rect,visible:true,enabled:true,hitTest:'none',layout:'canvas',gap:0,padding:[0,0,0,0],clip:false,background:'#00000000'};
      const button={id:'button',name:'button',type:'button',parent:'root',rect:{...rect,size:[50,30]},visible:true,enabled:true,hitTest:'auto',text:'시작',fontSize:16,color:'#ffffffff',align:'left',wrap:false,background:'#000000ff',bindings:{text:{variable:'game:coins',type:'number',fallback:0}},onClick:{kind:'actions',actions:[add('level:n')]}};
      const screens=['title','hud','pause'].map(role=>({id:role,name:role,role,modal:role!=='hud',levels:['A'],root:'root',nodes:[root,button]}));
      const ui={version:2,referenceSize:[100,100],images:[],screens};
      const make=phase=>{
        const world=VibeSimulation.create(source,[],[],undefined,{deferStart:true});
        return {world,runtime:VibeGameUIRuntime.create({ui,imageSizes:{},levelId:'A',visitEpoch:'vm-visit',resourceRevision:1,phase,gameState:{'game:coins':42}},world)};
      };
      const snap=r=>r.snapshot(100,100,1);
      const command=(f,seq,screen)=>({seq,kind:'activate',visitEpoch:'vm-visit',resourceRevision:1,frame:f.ui.frame,viewportRevision:1,screenId:screen,nodeId:'button',x:5,y:5});
      const intent=(f,seq,intent)=>({seq,kind:'intent',intent,visitEpoch:'vm-visit',resourceRevision:1,frame:f.ui.frame,viewportRevision:1});
      const title=make('title'),f=snap(title.runtime),c=command(f,1,'title');
      if(f.ui.projections[0].nodes[1].resolvedText!=='42'||f.ui.projections[0].nodes[1].onClick!==undefined)throw Error('projection payload');
      const ack=title.runtime.apply(c);title.runtime.apply(c);title.runtime.advance(1);
      const titleCount=title.world.snapshot().logic.variables['level:n'];
      if(titleCount!==1||title.world.isStarted())throw Error('title started or click replayed');
      const transition=title.runtime.apply(intent(snap(title.runtime),2,'newGame'));
      if(transition.status!=='transition'||title.world.isStarted())throw Error('reset ownership');
      title.runtime.dispose();
      const playing=make('playing');playing.runtime.apply(intent(snap(playing.runtime),1,'pause'));
      playing.runtime.apply(command(snap(playing.runtime),2,'pause'));playing.runtime.advance(1);
      if(playing.world.snapshot().logic.variables['level:n']!==11)throw Error('paused wait resumed');
      playing.runtime.apply(intent(snap(playing.runtime),3,'resume'));playing.runtime.advance(.05);
      const final=playing.world.snapshot();playing.runtime.dispose();
      const failed=make('playing');failed.world.dispatch=()=>{throw Error('x'.repeat(1023)+'😀tail');};
      const failure=failed.runtime.apply(command(snap(failed.runtime),1,'hud'));failed.runtime.dispose();
      // The embedded Goja VM must retain the same typed UI continuation as Node,
      // without putting the diagnostic metadata into a frame/visit payload.
      const originUI=JSON.parse(JSON.stringify(ui));
      originUI.screens[0].nodes[1].onClick.actions=[{type:'wait',seconds:0},add('level:n')];
      const originWorld=VibeSimulation.create(source,[],[],undefined,{deferStart:true});
      const originRuntime=VibeGameUIRuntime.create({ui:originUI,imageSizes:{},levelId:'A',visitEpoch:'vm-visit',resourceRevision:1},originWorld);
      originRuntime.apply(command(snap(originRuntime),1,'title'));
      const origins=originWorld.executionOrigins(),flow=origins.flows[0];
      if(origins.levelId!=='A'||origins.flows.length!==1||flow.root.container!=='ui'||flow.root.containerId!=='title'||flow.root.id!=='button'||flow.current.actionIndex!==0||flow.stack[0].nextIndex!==1)throw Error('UI continuation origin');
      let rejected=false;
      try{originWorld.dispatch([add('level:n',99)],{levelId:'A',screenId:'title',nodeId:'button'});}catch(error){rejected=true;}
      if(!rejected||JSON.stringify(originWorld.executionOrigins())!==JSON.stringify(origins))throw Error('invalid origin changed pending work');
      const originFrame=originWorld.snapshot();
      if(Object.hasOwn(originFrame,'executionOrigins')||Object.hasOwn(originFrame.logic,'executionOrigins'))throw Error('diagnostic metadata leaked into wire');
      originWorld.start();
      if(originWorld.snapshot().logic.variables['level:n']!==11||originWorld.executionOrigins().flows.some(f=>f.root?.container==='ui'))throw Error('UI continuation did not finish once');
      originRuntime.dispose();
      return {titleCount,ack:ack.status,finalCount:final.logic.variables['level:n'],playTime:final.playTime,failure:failure.message};
    })())`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = enginewire.PayloadJSON(json.RawMessage(value.String())); err != nil {
		t.Fatalf("runtime receipt is not valid strict wire JSON: %v", err)
	}
	var result struct {
		TitleCount int
		Ack        string
		FinalCount int
		PlayTime   float64
		Failure    string
	}
	if err = json.Unmarshal([]byte(value.String()), &result); err != nil {
		t.Fatal(err)
	}
	if result.TitleCount != 1 || result.Ack != "applied" || result.FinalCount != 111 || result.PlayTime <= 0 {
		t.Fatalf("unexpected runtime result: %+v", result)
	}
	if utf8.RuneCountInString(result.Failure) != 1024 || !strings.HasSuffix(result.Failure, "😀") {
		t.Fatal("failure receipt split or lost the final Unicode scalar")
	}
}
