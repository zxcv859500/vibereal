const test=require('node:test');
const assert=require('node:assert/strict');
require('../web/runtime/html-progress.js');

function fakeStorage(){
  const values=new Map();
  let writeError=null;
  return {getItem:key=>values.get(key)??null,setItem(key,value){if(writeError)throw writeError;values.set(key,String(value));},removeItem:key=>values.delete(key),values,
    failWrites(error){writeError=error;}};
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

test('HTML manual save slots round-trip three fixed slots independently of portal continue progress',()=>{
  const storage=fakeStorage(),store=VibeHTMLProgress.create(identity,storage);
  const progress={levelId:'ruins',gameState:{'game:coins':7},visits:{village:{hidden:['blue-key']},ruins:{logic:{variables:{'game:coins':7}}}}};
  assert.deepEqual(store.listSlots(),[
    {slot:1,saved:false},{slot:2,saved:false},{slot:3,saved:false}
  ]);
  const saved=store.saveSlot(2,progress);
  assert.deepEqual(store.loadSlot(2),saved);
  assert.equal(store.listSlots()[1].saved,true);
  assert.equal(store.listSlots()[1].compatible,true);
  store.save({levelId:'village',gameState:{},visits:{}});
  assert.equal(store.load().levelId,'village');
  assert.equal(store.loadSlot(2).levelId,'ruins');
  assert.equal(store.deleteSlot(2),true);
  assert.equal(store.deleteSlot(2),false);
  assert.equal(store.listSlots()[1].saved,false);
  assert.equal(storage.values.has('vibereal-html-save-slots:v1:'+identity.gameId),false);
});

test('HTML manual slots preserve incompatible versions for deletion and do not overwrite on failed writes',()=>{
  const storage=fakeStorage(),store=VibeHTMLProgress.create(identity,storage);
  store.saveSlot(1,{levelId:'ruins',gameState:{'game:coins':7},visits:{}});
  const key='vibereal-html-save-slots:v1:'+identity.gameId,before=storage.values.get(key);
  storage.failWrites(new DOMException('quota','QuotaExceededError'));
  assert.throws(()=>store.saveSlot(2,{levelId:'ruins',gameState:{},visits:{}}),/quota/);
  assert.equal(storage.values.get(key),before);
  storage.failWrites(null);
  const old=JSON.parse(before);old.slots[0].record.dataVersion=2;
  storage.setItem(key,JSON.stringify(old));
  const upgraded=VibeHTMLProgress.create({...identity,dataVersion:4},storage);
  assert.equal(upgraded.listSlots()[0].compatible,false);
  assert.throws(()=>upgraded.loadSlot(1),/데이터 버전/);
  assert.equal(upgraded.deleteSlot(1),true);
});

test('HTML manual slot storage bounds the aggregate and rejects duplicate or invalid slot entries',()=>{
  const storage=fakeStorage(),store=VibeHTMLProgress.create(identity,storage);
  store.saveSlot(1,{levelId:'ruins',gameState:{data:'a'.repeat(2*1024*1024)},visits:{}});
  const key='vibereal-html-save-slots:v1:'+identity.gameId,before=storage.values.get(key);
  assert.throws(()=>store.saveSlot(2,{levelId:'ruins',gameState:{data:'b'.repeat(2*1024*1024)},visits:{}}),/전체는 4 MiB/);
  assert.equal(storage.values.get(key),before);
  const duplicateStorage=fakeStorage(),duplicateStore=VibeHTMLProgress.create(identity,duplicateStorage);
  duplicateStore.saveSlot(1,{levelId:'ruins',gameState:{},visits:{}});
  const duplicate=JSON.parse(duplicateStorage.values.get(key));duplicate.slots.push({...duplicate.slots[0]});
  duplicateStorage.setItem(key,JSON.stringify(duplicate));
  assert.throws(()=>duplicateStore.listSlots(),/슬롯 번호/);
  duplicateStore.clearSlots();
  assert.deepEqual(duplicateStore.listSlots(),[
    {slot:1,saved:false},{slot:2,saved:false},{slot:3,saved:false}
  ]);
  assert.throws(()=>store.saveSlot(4,{levelId:'ruins',gameState:{},visits:{}}),/1~3번/);
});
