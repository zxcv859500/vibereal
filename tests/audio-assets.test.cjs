'use strict';
const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const vm=require('node:vm');
global.window=global;
global.THREE=require('../web/vendor/three.min.js');
for(const name of ['transforms','value_types','components','audio_assets','format'])require('../web/scene/'+name+'.js');

function wav({frames=800,sampleRate=8000,channels=1,bits=8,dataByte=bits===8?128:0}={}){
  const bytesPerSample=bits/8,block=channels*bytesPerSample,dataBytes=frames*block;
  const out=new Uint8Array(44+dataBytes),view=new DataView(out.buffer);
  out.set(Buffer.from('RIFF'),0);view.setUint32(4,out.length-8,true);out.set(Buffer.from('WAVEfmt '),8);
  view.setUint32(16,16,true);view.setUint16(20,1,true);view.setUint16(22,channels,true);view.setUint32(24,sampleRate,true);
  view.setUint32(28,sampleRate*block,true);view.setUint16(32,block,true);view.setUint16(34,bits,true);
  out.set(Buffer.from('data'),36);view.setUint32(40,dataBytes,true);out.fill(dataByte,44);
  return out;
}
function scene(){
  const value=VibeEngine.starter('grove');
  value.assets=[{id:'audio_chime',name:'종소리',kind:'audio',audioWav:VibeAudioAssets.toBase64(wav())}];
  return value;
}

test('project WAV parser reports PCM metadata and keeps canonical asset shape',()=>{
  const bytes=wav({frames:48000,sampleRate:48000,channels:2,bits:16});
  assert.deepEqual(VibeAudioAssets.inspectWAV(bytes),{sampleRate:48000,channels:2,bitsPerSample:16,dataBytes:192000,durationMS:1000});
  const encoded=VibeAudioAssets.encodeFile('  효과음  ',bytes);
  assert.equal(encoded.name,'효과음');
  assert.deepEqual(encoded.info,VibeAudioAssets.inspectWAV(bytes));
  const authoring={projectVersion:25,componentTypes:[]};
  const validated=VibeEngine.validate(scene(),[],authoring);
  assert.deepEqual(validated.assets[0],{id:'audio_chime',name:'종소리',kind:'audio',audioWav:VibeAudioAssets.toBase64(wav())});
});

test('project WAV validation rejects truncated, non-PCM, malformed and unsupported audio',()=>{
  const base=wav();
  const badRIFF=base.slice();new DataView(badRIFF.buffer).setUint32(4,1,true);
  const badFormat=base.slice();new DataView(badFormat.buffer).setUint16(20,3,true);
  const badRate=base.slice();new DataView(badRate.buffer).setUint32(24,7999,true);
  for(const bytes of [new Uint8Array([1,2,3]),badRIFF,badFormat,badRate])assert.throws(()=>VibeAudioAssets.inspectWAV(bytes));
  const invalid=scene();invalid.assets[0].audioWav='!!!!';
  const authoring={projectVersion:25,componentTypes:[]};
  assert.throws(()=>VibeEngine.validate(invalid,[],authoring),/base64/);
  const mixed=scene();mixed.assets[0].png='x';
  assert.throws(()=>VibeEngine.validate(mixed,[],authoring),/형식/);
});

test('shared scene validation accepts bounded WAV data when the optional browser parser is absent',()=>{
  const context={VibeComponents:global.VibeComponents,VibeTransforms:global.VibeTransforms};
  vm.createContext(context);
  context.window=context;
  vm.runInContext(fs.readFileSync(require.resolve('../web/scene/format.js'),'utf8'),context);
  const validated=context.VibeEngine.validate(scene(),[],{projectVersion:23,componentTypes:[]});
  assert.equal(validated.assets[0].audioWav,scene().assets[0].audioWav);
});

test('project WAV start actions preserve explicit effects and music buses',()=>{
  const authoring={projectVersion:23,componentTypes:[]};
  const value=scene();
  value.version=12;
  value.logic={version:17,variables:[],signals:[],functions:[],stateMachines:[],rules:[{id:'audio_start',name:'레벨 시작 음악',event:{type:'start'},conditions:[],actions:[{type:'playAudio',audioAssetId:'audio_chime',loop:true,bus:'music'}],once:false}]};
  const validated=VibeEngine.validate(value,[],authoring);
  assert.equal(validated.logic.rules[0].actions[0].bus,'music');
  const invalid=scene();
  invalid.version=12;
  invalid.logic=JSON.parse(JSON.stringify(value.logic));
  invalid.logic.rules[0].actions[0].bus='ambience';
  assert.throws(()=>VibeEngine.validate(invalid,[],authoring),/오디오 버스/);
});

test('large project WAV does not consume the scene transport budget and library quotas stay bounded',()=>{
  const large=VibeAudioAssets.toBase64(wav({frames:2_400_000,sampleRate:48000}));
  assert.ok(large.length>3*1024*1024);
  const value=scene();value.assets[0].audioWav=large;
  assert.equal(VibeEngine.validate(value,[],{projectVersion:25,componentTypes:[]}).assets[0].audioWav.length,large.length);
  assert.throws(()=>VibeAudioAssets.validateLibrary(Array.from({length:33},(_,i)=>({kind:'audio',audioWav:String(i)}))),/32개/);
  assert.throws(()=>VibeAudioAssets.validateLibrary([{kind:'audio',audioWav:'x'.repeat(16*1024*1024+1)}]),/16 MiB/);
});
