'use strict';
// Private compiler3 boundary and actual UI binding over the shared Cannon runtime.
// These CPU tests do not negotiate a new native wire protocol.
const test=require('node:test'),assert=require('node:assert/strict');
global.window=globalThis;global.CANNON=require('../web/vendor/cannon.min.js');
for(const name of ['scene/transforms','scene/components','scene/format','scene/value_types','scene/runtime_programs','physics','runtime/actors','runtime/simulation_lifecycle','runtime/behavior','runtime/simulation'])require('../web/'+name+'.js');
const runtime=require('../web/game-ui/runtime.js'),clone=structuredClone;
const empty=()=>({version:7,variables:[],signals:[],functions:[],rules:[]});
const variable={id:'n',name:'n',scope:'level',type:'number',initial:0};
const bindings=()=>({actors:{},variables:{},signals:{},portals:{}});
const spawn=()=>({type:'spawnProgram',programId:'enemy',bindings:bindings()});
const call=()=>({type:'call',scope:'project',function:'create',arguments:[]});
const prototypes=[{id:'plain',object:{id:'plain',name:'plain',type:'entity',x:0,y:0,z:0,scale:1,components:{render:{shape:'box'}}}}];
function wrapper(version=1){
  const logic={version,variables:[clone(variable)],rules:[],...(version>=2?{signals:[]}:{}),...(version>=3?{functions:[]}:{} )};
  return {version:3,logic,projectFunctions:[{id:'create',name:'create',parameters:[],locals:[],returnType:'void',actions:[spawn()]}],
    programs:[{id:'enemy',nodes:[{id:'root',prototypeId:'plain'}],inputs:{actors:[],variables:[],signals:[],portals:[]},logic:empty()}],
    uiActions:{version:1,actionVersion:7,entries:[{screenId:'hud',nodeId:'button',actions:[call()]}]}};
}
const validate=value=>VibeRuntimePrograms.validate(value,[],prototypes);
function ui(){
  const rect={anchor:[0,0],pivot:[0,0],position:[0,0],size:[100,100]};
  const root={id:'root',name:'root',type:'container',parent:'',rect,visible:true,enabled:true,hitTest:'none',layout:'canvas',gap:0,padding:[0,0,0,0],clip:false,background:'#00000000'};
  const button={id:'button',name:'button',type:'button',parent:'root',rect:{...rect,size:[50,30]},visible:true,enabled:true,hitTest:'auto',text:'Create',fontSize:16,color:'#ffffffff',align:'left',wrap:false,background:'#222222ff',
    onClick:{kind:'actions',actions:[{type:'spawn',prefabId:'authored_enemy',bindings:bindings()}]}};
  return {version:2,referenceSize:[100,100],images:[],screens:[{id:'hud',name:'hud',role:'hud',modal:false,levels:['room'],root:'root',nodes:[root,button]}]};
}
function world(checked,visit){
  const source={version:10,name:'UI compiled',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[],logic:checked.logic,...(visit?{visit:clone(visit)}:{})};
  const context={config:{session:'compiled-ui',levelId:'room',catalog:[{id:'plain',controller:false}],actors:[]},prototypes,programs:checked.programs,...(visit?{visit:clone(visit.lifecycle)}:{})};
  return VibeSimulation.create(source,[],checked.projectFunctions,context,{deferStart:true});
}
const config=compiledActions=>({ui:ui(),imageSizes:{},levelId:'room',visitEpoch:'visit-1',resourceRevision:1,phase:'title',compiledActions});
function activate(r,seq=1){const frame=r.snapshot(100,100,1);return r.apply({seq,kind:'activate',visitEpoch:'visit-1',resourceRevision:1,frame:frame.ui.frame,viewportRevision:1,screenId:'hud',nodeId:'button',x:5,y:5});}

test('compiled3 keeps legacy1/2 worlds and validates UI-only lowered shared functions',()=>{
  for(const version of [1,2,7]){
    const source=wrapper(version),before=clone(source),checked=validate(source);
    assert.equal(checked.logic.version,version);assert.equal(checked.projectFunctions[0].actions[0].type,'spawnProgram');
    assert.equal(checked.uiActions.actionVersion,7);assert.deepEqual(source,before);
    checked.uiActions.entries[0].actions[0].function='mutated';assert.deepEqual(source,before);
  }
  for(const logic of [null,{version:3,variables:[],signals:[],functions:[],rules:[]}])assert.throws(()=>validate({...wrapper(),logic}));
  assert.throws(()=>validate({...wrapper(),version:2}),/속성/);
  assert.throws(()=>validate({...wrapper(),version:4}),/속성|형식/);
});

test('compiled3 preserves legacy variable expressions and rejects hidden modern world actions',()=>{
  for(const version of [1,2]){
    const source=wrapper(version),value=version===1?3:{kind:'operation',op:'add',args:[1,2]};
    source.logic.rules=[{id:'start',name:'start',event:{type:'start'},conditions:[],once:false,actions:[{type:'add',variable:'level:n',value}]}];
    assert.deepEqual(validate(source).logic.rules[0].actions[0].value,value);
    source.logic.rules[0].actions.push(spawn());assert.throws(()=>validate(source));
  }
});

test('UI action table validation is strict, independent of the 128 world-rule limit',()=>{
  const source=wrapper();source.uiActions.entries=Array.from({length:512},(_,i)=>({screenId:'hud',nodeId:'n'+i,actions:[call()]}));
  assert.equal(validate(source).uiActions.entries.length,512);
  source.uiActions.entries.push({screenId:'hud',nodeId:'extra',actions:[call()]});assert.throws(()=>validate(source),/512/);
  const changes=[v=>{delete v.uiActions;},v=>{v.uiActions.version=2;},v=>{v.uiActions.actionVersion=6;},v=>{v.uiActions.extra=true;},
    v=>{v.uiActions.entries.push(clone(v.uiActions.entries[0]));},v=>{v.uiActions.entries[0].nodeId+='\n';},
    v=>{v.uiActions.entries[0].actions=[];},v=>{v.uiActions.entries[0].actions=Array.from({length:17},call);},
    v=>{v.uiActions.entries[0].actions=[{type:'spawn',prefabId:'enemy',bindings:bindings()}];},
    v=>{v.uiActions.entries[0].actions=[{type:'message',text:{kind:'event',field:'payload'}}];},
    v=>{v.uiActions.entries[0].actions=[{type:'set',variable:'level:missing',value:1}];},
    v=>{v.uiActions.entries[0].actions=[{type:'spawnProgram',programId:'missing',bindings:bindings()}];}];
  for(const change of changes){const input=wrapper();change(input);assert.throws(()=>validate(input));}
  const pair=wrapper();pair.uiActions.entries.push({...clone(pair.uiActions.entries[0]),screenId:'pause'});assert.equal(validate(pair).uiActions.entries.length,2);
});

test('compiled3 byte and grammar budgets include dormant UI actions',()=>{
  const source=wrapper();source.uiActions.entries[0].actions[0].function='x'.repeat(4*1024*1024);
  assert.throws(()=>validate(source),/4 MiB/);
  const invalid=wrapper();invalid.uiActions.entries[0].actions=[{type:'if',condition:false,then:[{type:'nonsense'}],else:[]}];assert.throws(()=>validate(invalid));
});

test('compiled UI project-function composite arguments allow nested get but reject mutation hidden inside it',()=>{
  const rowSchema={version:1,root:{kind:'array',items:{kind:'string'}}};
  const groupsSchema={version:1,root:{kind:'array',items:rowSchema.root}};
  const source=wrapper(7);
  source.logic.variables.push({id:'groups',name:'groups',scope:'level',type:'array',typeSchema:groupsSchema,initial:[['one','two']]});
  source.projectFunctions=[{id:'countRow',name:'countRow',parameters:[{id:'row',name:'row',type:'array',typeSchema:rowSchema}],locals:[],returnType:'number',
    actions:[{type:'return',value:{kind:'operation',op:'length',args:[{kind:'parameter',parameter:'row'}]}}]}];
  const variable={kind:'variable',variable:'level:groups'},get=(value,index)=>({kind:'operation',op:'get',args:[value,index]});
  const call=value=>({type:'call',scope:'project',function:'countRow',arguments:[{parameter:'row',value}]});
  source.uiActions.entries[0].actions=[call(get(variable,0))];
  assert.deepEqual(validate(source).uiActions.entries[0].actions[0].arguments[0].value,get(variable,0),'a descriptor-matching nested get should pass the compiled UI boundary intact');
  const hiddenMutation=structuredClone(source);
  hiddenMutation.uiActions.entries[0].actions=[call(get({kind:'operation',op:'append',args:[variable,{kind:'literal',value:['three']}]},0))];
  assert.throws(()=>validate(hiddenMutation),/읽기 전용 중첩 get만 허용/,'compiled UI validation must reject mutations before lowering erases the expression');
});

test('compiled UI table replaces public actions by screen/node pair and spawns before world start',()=>{
  const checked=validate(wrapper()),w=world(checked),options=config(checked.uiActions),before=clone(options);
  // A title phase displays title screens. Preserve the table identity while
  // changing this fixture's role to exercise the deferred-start boundary.
  options.ui.screens[0].role='title';const actualBefore=clone(options);let r;
  try{
    r=runtime.create(options,w);assert.equal(activate(r).status,'applied');
    assert.equal(w.isStarted(),false);assert.equal(w.snapshot().logic.instances.length,1);assert.equal(w.snapshot().logic.instances[0].started,false);
    const visit=w.visitSnapshot(),restored=world(checked,visit);
    try{assert.deepEqual(restored.snapshot().logic,visit.logic);restored.start();assert.equal(restored.snapshot().logic.instances.length,1);}finally{restored.dispose();}
    assert.deepEqual(options,actualBefore);assert.equal(before.ui.screens[0].nodes[1].onClick.actions[0].type,'spawn');
  }finally{if(r)r.dispose();else w.dispose();}
});

test('compiled UI target mismatches are rejected before start or any world mutation',()=>{
  const changes=[c=>{c.compiledActions.entries=[];},c=>{c.compiledActions.entries.push(clone(c.compiledActions.entries[0]));},
    c=>{c.compiledActions.entries[0].nodeId='root';},c=>{c.ui.screens[0].levels=['elsewhere'];},
    c=>{c.ui.screens[0].nodes[1].onClick={kind:'intent',intent:'pause'};},c=>{c.compiledActions.entries[0].screenId='missing';},
    c=>{c.compiledActions.actionVersion=6;},c=>{c.compiledActions.entries[0].nodeId+='\n';},
    c=>{c.compiledActions.entries[0].actions=[{type:'call',scope:'project',function:'missing',arguments:[]}];}];
  for(const change of changes){
    const checked=validate(wrapper()),w=world(checked),before=w.snapshot(),c=config(checked.uiActions);change(c);
    try{assert.throws(()=>runtime.create(c,w));assert.equal(w.isStarted(),false);assert.deepEqual(w.snapshot(),before);}finally{w.dispose();}
  }
});

test('intent-only UI1 needs an explicit empty table and ignores no surplus action records',()=>{
  const checked=validate(wrapper()),w=world(checked),c=config({version:1,actionVersion:7,entries:[]});c.ui.version=1;c.ui.screens[0].role='title';delete c.ui.screens[0].nodes[1].onClick;
  let r;try{r=runtime.create(c,w);assert.equal(w.isStarted(),false);assert.equal(r.snapshot(100,100,1).ui.phase,'title');}finally{if(r)r.dispose();else w.dispose();}
});
