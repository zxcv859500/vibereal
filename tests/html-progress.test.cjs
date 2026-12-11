const test=require('node:test');
const assert=require('node:assert/strict');
require('../web/runtime/html-progress.js');

function fakeStorage(){
  const values=new Map();
  return {getItem:key=>values.get(key)??null,setItem:(key,value)=>values.set(key,String(value)),removeItem:key=>values.delete(key),values};
}
const identity={version:1,gameId:'123e4567-e89b-42d3-a456-426614174000',dataVersion:3,saveEnabled:true};

test('HTML progress uses a stable browser-local game identity and restores portal state',()=>{
  const storage=fakeStorage(),store=VibeHTMLProgress.create(identity,storage);
  assert.equal(store.load(),null);
  const record=store.save({levelId:'ruins',gameState:{'game:coins':7,'game:questAccepted':true},visits:{village:{hidden:['blue-key']}}});
  const reopened=VibeHTMLProgress.create({...identity},storage).load();
  assert.deepEqual(reopened,record);
  assert.equal(reopened.gameId,identity.gameId);
  assert.equal(reopened.dataVersion,3);
  assert.equal(VibeHTMLProgress.create({...identity,gameId:'123e4567-e89b-42d3-a456-426614174001'},storage).load(),null);
  store.clear();assert.equal(store.load(),null);
});

test('HTML progress rejects changed data versions and malformed browser records without overwriting them',()=>{
  const storage=fakeStorage(),store=VibeHTMLProgress.create(identity,storage);
  store.save({levelId:'ruins',gameState:{},visits:{}});
  const before=storage.values.values().next().value;
  assert.throws(()=>VibeHTMLProgress.create({...identity,dataVersion:4},storage).load(),/데이터 버전/);
  assert.equal(storage.values.values().next().value,before);
  storage.setItem('vibereal-html-progress:v1:'+identity.gameId,'{"version":1,"version":1}');
  assert.throws(()=>store.load(),/형식이 올바르지 않습니다/);
});

test('HTML progress rejects unsafe values, cycles and records beyond the browser size bound',()=>{
  const store=VibeHTMLProgress.create(identity,fakeStorage()),cyclic={};cyclic.self=cyclic;
  assert.throws(()=>store.save({levelId:'ruins',gameState:cyclic,visits:{}}),/자료를 확인하세요/);
  const accessor={};Object.defineProperty(accessor,'coins',{enumerable:true,get(){throw Error('getter executed');}});
  assert.throws(()=>store.save({levelId:'ruins',gameState:accessor,visits:{}}),/자료를 확인하세요/);
  assert.throws(()=>store.save({levelId:'ruins',gameState:{data:'x'.repeat(VibeHTMLProgress.maxBytes)},visits:{}}),/4 MiB/);
  assert.throws(()=>VibeHTMLProgress.create({...identity,version:2},fakeStorage()),/설정을 확인하세요/);
});

test('HTML progress bounds nested state before recursive traversal can exhaust the browser stack',()=>{
  const store=VibeHTMLProgress.create(identity,fakeStorage()),nested={};let cursor=nested;
  for(let depth=0;depth<140;depth++){cursor.child={};cursor=cursor.child;}
  assert.throws(()=>store.save({levelId:'ruins',gameState:nested,visits:{}}),/자료를 확인하세요/);
});
