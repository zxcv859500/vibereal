/* Private checkpoint data codec. No executable objects or source AST are
 * authorized by these tags; component validators still own their semantics.
 * The wire is ASCII JSON with positional tags:
 *   ["0"], ["b",boolean], ["n",finiteNumber], ["z"] for negative zero,
 *   ["s",lowercaseUTF16Hex], ["a",[nodes]], ["o",[[stringKeyNode,node]]].
 * Object keys and string values preserve every UTF-16 code unit. Objects decode
 * to null-prototype maps; shared input objects become independent owned copies.
 */
(() => {
  'use strict';

  const limits=Object.freeze({
    maxBytes:4*1024*1024,
    maxAggregateBytes:16*1024*1024,
    maxDepth:64,
    maxNodes:131072,
    maxStringCodeUnits:262144,
    maxObjectFields:4096,
    maxArrayLength:16384
  });
  const budgets=new WeakMap(),own=(value,key)=>Object.prototype.hasOwnProperty.call(value,key);
  const hex='0123456789abcdef';
  const wireDepthLimit=limits.maxDepth*3+4;
  // Every semantic node contributes at most three JSON values; an object entry
  // adds one pair array, charged against its separately counted string key.
  const wireNodeLimit=limits.maxNodes*4;

  function fail(message){throw new Error('Checkpoint codec: '+message);}
  function integer(value,min,max,label){
    if(!Number.isSafeInteger(value)||Object.is(value,-0)||value<min||value>max)fail(label);
    return value;
  }
  function plain(value){
    if(value===null||typeof value!=='object'||Array.isArray(value))return false;
    const prototype=Object.getPrototypeOf(value);
    return prototype===Object.prototype||prototype===null;
  }
  function dataProperty(object,key){
    const descriptor=Object.getOwnPropertyDescriptor(object,key);
    if(!descriptor||!own(descriptor,'value')||!descriptor.enumerable)fail('only enumerable data properties are allowed');
    return descriptor.value;
  }
  function options(value,allowed){
    if(value===undefined)return Object.create(null);
    if(!plain(value))fail('options must be a plain object');
    const keys=Reflect.ownKeys(value),result=Object.create(null);
    if(keys.length>allowed.length)fail('unknown option');
    for(const key of keys){
      if(typeof key!=='string'||!allowed.includes(key))fail('unknown option');
      result[key]=dataProperty(value,key);
    }
    return result;
  }
  function budgetState(token){
    if(token===null||(typeof token!=='object'&&typeof token!=='function')||!budgets.has(token))fail('invalid budget token');
    return budgets.get(token);
  }
  function createBudget(input){
    const value=options(input,['maxBytes','usedBytes']);
    const maxBytes=integer(value.maxBytes===undefined?limits.maxAggregateBytes:value.maxBytes,1,limits.maxAggregateBytes,'aggregate byte limit');
    const usedBytes=integer(value.usedBytes===undefined?0:value.usedBytes,0,maxBytes,'used byte count');
    const token=Object.freeze(Object.create(null));
    budgets.set(token,{maxBytes,usedBytes});
    return token;
  }
  function getBudget(token){
    const value=budgetState(token);
    return Object.freeze({maxBytes:value.maxBytes,usedBytes:value.usedBytes,remainingBytes:value.maxBytes-value.usedBytes});
  }
  function callOptions(input){
    const value=options(input,['budget','maxBytes']);
    return {
      budget:value.budget===undefined?null:budgetState(value.budget),
      maxBytes:integer(value.maxBytes===undefined?limits.maxBytes:value.maxBytes,1,limits.maxBytes,'operation byte limit')
    };
  }
  function checkBytes(bytes,settings){
    if(bytes>settings.maxBytes)fail('operation byte limit exceeded');
    if(settings.budget&&bytes>settings.budget.maxBytes-settings.budget.usedBytes)fail('aggregate byte limit exceeded');
  }
  function reserve(bytes,settings){
    // No caller-visible debit occurs until the entire operation has succeeded.
    checkBytes(bytes,settings);
    if(settings.budget)settings.budget.usedBytes+=bytes;
  }
  // Bundle framing is ASCII outside the existing encoded component strings.
  // Charge only its bounded delimiters/header; component limits stay unchanged.
  // The caller's surrounding transaction owns rollback with semantic preparation.
  function reserveFramingBytes(token,count){
    const state=budgetState(token),bytes=integer(count,0,128,'framing byte count');
    reserve(bytes,{budget:state,maxBytes:128});
  }
  function asynchronous(value){
    if(value===null||(typeof value!=='object'&&typeof value!=='function'))return false;
    if(typeof Promise==='function'&&value instanceof Promise)return true;
    const seen=new Set();
    let current=value;
    while(current!==null){
      if(seen.has(current)||seen.size>limits.maxDepth)fail('transaction result prototype chain');
      seen.add(current);
      const descriptor=Object.getOwnPropertyDescriptor(current,'then');
      if(descriptor){
        // Never invoke a then getter merely to decide whether to reject it.
        return !own(descriptor,'value')||typeof descriptor.value==='function';
      }
      current=Object.getPrototypeOf(current);
    }
    return false;
  }
  function transaction(token,fn){
    const state=token===undefined?null:budgetState(token);
    if(typeof fn!=='function')fail('transaction callback must be a function');
    const initial=state?.usedBytes;
    try{
      const result=fn();
      if(asynchronous(result))fail('transactions must be synchronous');
      return result;
    }catch(error){
      if(state)state.usedBytes=initial;
      throw error;
    }
  }
  function node(state,depth){
    if(depth>limits.maxDepth)fail('maximum data depth exceeded');
    if(++state.nodes>limits.maxNodes)fail('maximum data node count exceeded');
  }

  function encode(value,input){
    const settings=callOptions(input),state={nodes:0},active=new WeakSet(),parts=[];
    let bytes=0;
    function append(text){
      checkBytes(bytes+text.length,settings);
      parts.push(text);bytes+=text.length;
    }
    function string(text){
      if(text.length>limits.maxStringCodeUnits)fail('maximum string code units exceeded');
      // Bound the whole string before allocating its hex representation.
      checkBytes(bytes+8+text.length*4,settings);
      append('["s","');
      for(let start=0;start<text.length;start+=512){
        let chunk='';
        const end=Math.min(start+512,text.length);
        for(let i=start;i<end;i++){
          const unit=text.charCodeAt(i);
          chunk+=hex[(unit>>>12)&15]+hex[(unit>>>8)&15]+hex[(unit>>>4)&15]+hex[unit&15];
        }
        append(chunk);
      }
      append('"]');
    }
    function visit(current,depth){
      node(state,depth);
      if(current===null){append('["0"]');return;}
      switch(typeof current){
        case 'boolean':append(current?'["b",true]':'["b",false]');return;
        case 'number':
          if(!Number.isFinite(current))fail('only finite numbers are allowed');
          append(Object.is(current,-0)?'["z"]':'["n",'+JSON.stringify(current)+']');return;
        case 'string':string(current);return;
        case 'object':break;
        default:fail('unsupported data value');
      }
      if(active.has(current))fail('cyclic data is not allowed');
      active.add(current);
      try{
        if(Array.isArray(current)){
          if(Object.getPrototypeOf(current)!==Array.prototype)fail('array prototype');
          const lengthDescriptor=Object.getOwnPropertyDescriptor(current,'length');
          if(!lengthDescriptor||!own(lengthDescriptor,'value')||lengthDescriptor.enumerable)fail('array length descriptor');
          const length=integer(lengthDescriptor.value,0,limits.maxArrayLength,'array length');
          const keys=Reflect.ownKeys(current);
          if(keys.length!==length+1||keys.some(key=>typeof key!=='string'))fail('array has holes or extra properties');
          append('["a",[');
          for(let i=0;i<length;i++){
            if(i)append(',');
            visit(dataProperty(current,String(i)),depth+1);
          }
          append(']]');
          return;
        }
        if(!plain(current))fail('object prototype');
        const keys=Reflect.ownKeys(current);
        if(keys.length>limits.maxObjectFields||keys.some(key=>typeof key!=='string'))fail('object field count or symbol key');
        append('["o",[');
        for(let i=0;i<keys.length;i++){
          const key=keys[i],item=dataProperty(current,key);
          if(i)append(',');
          append('[');visit(key,depth+1);append(',');visit(item,depth+1);append(']');
        }
        append(']]');
      }finally{active.delete(current);}
    }
    visit(value,0);
    const result=parts.join('');
    reserve(bytes,settings);
    return result;
  }

  // Validate bounded ASCII JSON structure before JSON.parse can allocate a tree.
  // Wire strings never need JSON escapes: tags and UTF-16 hex are ASCII literals.
  // Whitespace is accepted and charged as actual input bytes, never normalized.
  function preflight(text,settings){
    if(typeof text!=='string')fail('encoded input must be a string');
    checkBytes(text.length,settings);
    for(let i=0;i<text.length;i++)if(text.charCodeAt(i)>127)fail('encoded input must be ASCII');
    let at=0,count=0;
    const whitespace=()=>{
      while(at<text.length&&[32,9,10,13].includes(text.charCodeAt(at)))at++;
    };
    const digit=code=>code>=48&&code<=57;
    function visit(depth){
      whitespace();
      if(depth>wireDepthLimit||++count>wireNodeLimit)fail('encoded structure limit');
      const code=text.charCodeAt(at);
      if(code===91){
        at++;whitespace();
        if(text.charCodeAt(at)===93){at++;return;}
        let length=0;
        for(;;){
          if(++length>limits.maxArrayLength)fail('encoded array length');
          visit(depth+1);whitespace();
          const next=text.charCodeAt(at++);
          if(next===93)return;
          if(next!==44)fail('encoded array syntax');
        }
      }
      if(code===34){
        at++;
        const start=at;
        for(;;){
          if(at>=text.length)fail('unterminated encoded string');
          const next=text.charCodeAt(at++);
          if(next===34)return;
          if(next<32||next===92)fail('encoded strings must be unescaped ASCII');
          if(at-start>limits.maxStringCodeUnits*4)fail('encoded string length');
        }
      }
      if(code===116&&text.slice(at,at+4)==='true'){at+=4;return;}
      if(code===102&&text.slice(at,at+5)==='false'){at+=5;return;}
      if(code===110&&text.slice(at,at+4)==='null'){at+=4;return;}
      if(code===45||digit(code)){
        if(code===45)at++;
        if(text.charCodeAt(at)===48)at++;
        else{
          const first=text.charCodeAt(at);
          if(first<49||first>57||!Number.isFinite(first))fail('encoded number syntax');
          do{at++;}while(digit(text.charCodeAt(at)));
        }
        if(text.charCodeAt(at)===46){
          at++;if(!digit(text.charCodeAt(at)))fail('encoded number fraction');
          do{at++;}while(digit(text.charCodeAt(at)));
        }
        if(text.charCodeAt(at)===101||text.charCodeAt(at)===69){
          at++;
          if(text.charCodeAt(at)===43||text.charCodeAt(at)===45)at++;
          if(!digit(text.charCodeAt(at)))fail('encoded number exponent');
          do{at++;}while(digit(text.charCodeAt(at)));
        }
        return;
      }
      // Object syntax is never part of the positional wire format. Reject it
      // before parse, including raw duplicate JSON keys/prototype payloads.
      fail('encoded value syntax');
    }
    visit(0);whitespace();
    if(at!==text.length)fail('trailing encoded data');
  }

  function decode(text,input){
    const settings=callOptions(input);
    preflight(text,settings);
    let wire;
    try{wire=JSON.parse(text);}catch(error){fail('invalid encoded JSON');}
    const state={nodes:0};
    function string(payload){
      if(typeof payload!=='string'||payload.length%4!==0||payload.length/4>limits.maxStringCodeUnits)fail('UTF-16 hex payload length');
      const parts=[];
      let chunk='';
      for(let i=0;i<payload.length;i+=4){
        let unit=0;
        for(let j=0;j<4;j++){
          const code=payload.charCodeAt(i+j);
          const value=code>=48&&code<=57?code-48:code>=97&&code<=102?code-87:-1;
          if(value<0)fail('UTF-16 payload must be lowercase hex');
          unit=(unit<<4)|value;
        }
        chunk+=String.fromCharCode(unit);
        if(chunk.length===512){parts.push(chunk);chunk='';}
      }
      if(chunk)parts.push(chunk);
      return parts.join('');
    }
    function visit(current,depth){
      node(state,depth);
      if(!Array.isArray(current)||typeof current[0]!=='string')fail('encoded node tag');
      const tag=current[0];
      if(tag==='0'||tag==='z'){
        if(current.length!==1)fail('unexpected encoded fields');
        return tag==='0'?null:-0;
      }
      if(current.length!==2)fail('unexpected encoded fields');
      const value=current[1];
      switch(tag){
        case 'b':
          if(typeof value!=='boolean')fail('boolean payload');return value;
        case 'n':
          if(typeof value!=='number'||!Number.isFinite(value)||Object.is(value,-0))fail('number payload');return value;
        case 's':return string(value);
        case 'a':{
          if(!Array.isArray(value)||value.length>limits.maxArrayLength)fail('array payload');
          const result=new Array(value.length);
          for(let i=0;i<value.length;i++)result[i]=visit(value[i],depth+1);
          return result;
        }
        case 'o':{
          if(!Array.isArray(value)||value.length>limits.maxObjectFields)fail('object payload');
          const result=Object.create(null),keys=new Set();
          for(const entry of value){
            if(!Array.isArray(entry)||entry.length!==2||!Array.isArray(entry[0])||entry[0][0]!=='s')fail('object entry');
            const key=visit(entry[0],depth+1);
            if(keys.has(key))fail('duplicate decoded object key');
            keys.add(key);
            const item=visit(entry[1],depth+1);
            Object.defineProperty(result,key,{value:item,writable:true,enumerable:true,configurable:true});
          }
          return result;
        }
        default:fail('unknown encoded tag');
      }
    }
    const result=visit(wire,0);
    reserve(text.length,settings);
    return result;
  }

  globalThis.VibeCheckpointCodec=Object.freeze({limits,createBudget,getBudget,transaction,encode,decode,reserveFramingBytes});
})();
