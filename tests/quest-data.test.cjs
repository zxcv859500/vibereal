const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const vm=require('node:vm');

global.window=globalThis;
global.THREE=require('../web/vendor/three.min.js');
global.CANNON=require('../web/vendor/cannon.min.js');
for(const name of ['scene/transforms','scene/components','scene/format'])require('../web/'+name+'.js');

vm.runInThisContext(fs.readFileSync('web/quest-data.js','utf8'),{filename:'web/quest-data.js'});
const {editableGameVariables,projectGameVariables,normalizeEntries,syncProject,snapshotProjectGameData,restoreProjectGameData}=globalThis.VibeQuestData;
const stringListSchema={version:1,root:{kind:'array',items:{kind:'string'}}};
const compositeSchema={version:1,root:{kind:'array',items:{kind:'number'}}};
function logic(variables){return {version:8,variables,signals:[],functions:[],rules:[]};}
function scene(name,variables){return {version:12,name,theme:'grove',goal:0,speed:4,rules:{mode:'collect',seconds:60},logic:logic(variables),objects:[
  {id:'player',type:'player',name:'Player',x:0,y:0,z:0,scale:1},
  {id:'exit',type:'gate',name:'Exit',x:4,y:0,z:0,scale:1}
]};}
function project(){
  const accepted={id:'questAccepted',name:'수락',scope:'game',type:'boolean',initial:false};
  const locked={id:'packedData',name:'복합 데이터',scope:'game',type:'array',typeSchema:compositeSchema,initial:[1,2]};
  return {version:13,name:'quest-project',activeLevelId:'arrival',startLevelId:'arrival',ui:{version:5,screens:[]},
    levels:[
      {id:'arrival',scene:scene('도착',[accepted,locked,{id:'arrivalLocal',name:'도착 임시값',scope:'level',type:'number',initial:1}])},
      {id:'vault',scene:scene('금고',[
        {id:'vaultOnly',name:'금고 전용 공용 변수',scope:'game',type:'boolean',initial:false},
        {id:'vaultPacked',name:'금고 복합 데이터',scope:'game',type:'array',typeSchema:compositeSchema,initial:[3,4]},
        accepted,{id:'vaultLocal',name:'금고 임시값',scope:'level',type:'string',initial:'keep'}
      ])}
    ]};
}

test('quest editor exposes only supported shared declarations and maps string-list descriptors',()=>{
  const values=editableGameVariables([
    {id:'local',scope:'level',type:'number',initial:1},
    {id:'quest',scope:'game',type:'array',typeSchema:stringListSchema,initial:['열쇠']},
    {id:'items',scope:'game',type:'array',typeSchema:compositeSchema,initial:[1]},
    {id:'coins',scope:'game',type:'number',initial:0,options:[]}
  ]);
  assert.deepEqual(values,[
    {id:'coins',name:undefined,type:'number',initial:0,options:[]},
    {id:'quest',name:undefined,type:'stringList',initial:['열쇠'],options:[]}
  ]);
});

test('quest data apply synchronizes every level while preserving local and unsupported variables',()=>{
  const source=project(),before=structuredClone(source);
  assert.deepEqual(editableGameVariables(projectGameVariables(source)).map(item=>item.id),['questAccepted','vaultOnly']);
  const next=syncProject(source,[
    {id:'questLog',name:'퀘스트 일지',type:'stringList',initial:['열쇠를 찾으세요'],options:[]},
    {id:'questAccepted',name:'수락',type:'boolean',initial:true,options:[]},
    {id:'vaultOnly',name:'금고 전용 공용 변수',type:'boolean',initial:true,options:[]},
    {id:'coins',name:'코인',type:'number',initial:4,options:[]}
  ]);
  assert.deepEqual(source,before,'editing a draft must not mutate the open project');
  const [arrival,vault]=next.levels.map(level=>level.scene);
  for(const [value,expectedIDs] of [[arrival,['coins','packedData','questAccepted','questLog','vaultOnly']],[vault,['coins','questAccepted','questLog','vaultOnly','vaultPacked']]]){
    const shared=value.logic.variables.filter(item=>item.scope==='game');
    assert.deepEqual(shared.map(item=>item.id).sort(),expectedIDs.sort());
    assert.deepEqual(shared.find(item=>item.id==='questLog').typeSchema,stringListSchema);
    assert.equal(shared.find(item=>item.id==='questAccepted').initial,true);
    assert.ok(value.version>=12);
    assert.ok(value.logic.version>=8);
  }
  assert.deepEqual(arrival.logic.variables.find(item=>item.id==='packedData').initial,[1,2]);
  assert.deepEqual(arrival.logic.variables.filter(item=>item.scope==='level').map(item=>item.id),['arrivalLocal']);
  assert.deepEqual(vault.logic.variables.filter(item=>item.scope==='level').map(item=>item.id),['vaultLocal']);
  assert.deepEqual(arrival.logic.variables.find(item=>item.id==='vaultOnly').initial,true);
  assert.deepEqual(vault.logic.variables.find(item=>item.id==='vaultOnly').initial,true);
  assert.deepEqual(arrival.logic.variables.find(item=>item.id==='vaultPacked'),undefined,'unsupported data from another level must not leak into this level');
  assert.deepEqual(vault.logic.variables.find(item=>item.id==='vaultPacked').initial,[3,4],'unsupported data must remain in its original level');
});

test('quest data history restores game declarations and format versions across levels without replacing local data',()=>{
  const before=project();
  for(const level of before.levels){
    level.scene.version=10;
    level.scene.logic.version=6;
    level.scene.logic.variables=level.scene.logic.variables.filter(variable=>variable.type!=='array');
  }
  const after=syncProject(before,[
    {id:'questLog',name:'퀘스트 일지',type:'stringList',initial:['열쇠'],options:[]},
    {id:'coins',name:'코인',type:'number',initial:7,options:[]},
    {id:'questAccepted',name:'수락',type:'boolean',initial:true,options:[]},
    {id:'vaultOnly',name:'금고 전용 공용 변수',type:'boolean',initial:true,options:[]}
  ]);
  const previous=snapshotProjectGameData(before),restored=restoreProjectGameData(after,previous);
  for(let index=0;index<before.levels.length;index++){
    const expected=before.levels[index].scene,actual=restored.levels[index].scene;
    assert.ok(after.levels[index].scene.version>=12,'adding a string list must promote the scene version');
    assert.ok(after.levels[index].scene.logic.version>=8,'adding a string list must promote the logic version');
    assert.equal(actual.version,expected.version);
    assert.equal(actual.logic.version,expected.logic.version);
    assert.equal(globalThis.VibeEngine.validate(actual,[],{projectVersion:13}).version,expected.version,'restored scene and logic data must remain valid at the prior format versions');
    assert.deepEqual(actual.logic.variables.filter(item=>item.scope==='game'),expected.logic.variables.filter(item=>item.scope==='game'));
    assert.deepEqual(actual.logic.variables.filter(item=>item.scope==='level'),expected.logic.variables.filter(item=>item.scope==='level'));
  }
  assert.equal(restored.levels[0].scene.logic.variables.some(item=>item.id==='coins'),false,'undo must remove newly added project data');
  assert.ok(restored.levels.every(level=>!level.scene.logic.variables.some(item=>item.type==='array')),'the version-6 fixture must not retain version-8 composite variables');
});

test('quest data validation rejects duplicate IDs, wrong values, oversize lists, and collisions with preserved variables',()=>{
  assert.throws(()=>normalizeEntries([
    {id:'quest',name:'퀘스트',type:'boolean',initial:false},
    {id:'quest',name:'중복',type:'boolean',initial:true}
  ]),/고유 ID/);
  assert.throws(()=>normalizeEntries([{id:'coins',name:'코인',type:'number',initial:Infinity}]),/유한한 숫자/);
  assert.throws(()=>normalizeEntries([{id:'questLog',name:'일지',type:'stringList',initial:Array(129).fill('x')}]),/128개/);
  assert.throws(()=>normalizeEntries([{id:'coins',name:'코인',type:'number',initial:1,options:{}}]),/문자열 목록/);
  assert.throws(()=>syncProject(project(),[{id:'packedData',name:'다른 값',type:'boolean',initial:false}]),/ID가 겹칩니다/);
  assert.throws(()=>syncProject({...project(),ui:null},[]),/형식 13/);
});

test('browser project menu persists quest data with revision protection and keeps a repairable draft on rejection',()=>{
  const html=fs.readFileSync('web/index.html','utf8'),editor=fs.readFileSync('web/editor.js','utf8'),manual=fs.readFileSync('web/manual.html','utf8');
  assert.match(html,/data-action="quest-data" hidden/);
  assert.match(html,/id="quest-data-dialog"/);
  assert(html.indexOf('src="/quest-data.js"')>=0&&html.indexOf('src="/quest-data.js"')<html.indexOf('src="/engine.js"'),'quest data loads before the engine after its prerequisite scripts');
  assert.match(editor,/button\.dataset\.action === "quest-data"\) openQuestDataDialog\(\)/);
  assert.match(editor,/function projectAuthoring\(project\)[\s\S]*?return authoring/);
  assert.match(editor,/VibeEngine\.validate\(next,sourceProject\?\.projectFunctions \|\| \[\],projectAuthoring\(sourceProject\)\)/);
  assert.match(editor,/projectVersion:authoring\.projectVersion \|\| 10/);
  assert.match(editor,/const entries = readQuestDataRows\(\)/);
  assert.match(editor,/projectGameVariables\(browserProject\)/);
  assert.match(editor,/snapshotProjectGameData\(browserProject\)/);
  assert.match(editor,/restoreProjectGameData\(browserProject,old\.projectGameData\)/);
  assert.match(editor,/if \(type\.value !== "string"\) options\.value = "\[\]"/);
  assert.match(editor,/backend\("\/api\/project","PUT",\{game:project,baseRevision:diskRevision\}\)/);
  assert.match(editor,/catch \(error\) \{[\s\S]*?errorNode\.textContent = error\.message/);
  assert.match(manual,/브라우저 편집기에서/);
});
