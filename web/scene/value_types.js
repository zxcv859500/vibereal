/* Versioned, bounded composite behavior descriptors with remappable actor leaves. */
(() => {
  'use strict';

  const SCHEMA_VERSION=1, MAX_DEPTH=8, MAX_NODES=2048, MAX_FIELDS=32,
    MAX_ELEMENTS=128, MAX_KEY_LENGTH=64, MAX_VALUE_BYTES=256*1024;
  const id=/^[A-Za-z0-9_-]{1,64}$/;
  const own=(value,key)=>Object.hasOwn(value,key);
  const fail=message=>{throw new Error(message);};
  const object=(value,name)=>{
    if(!value||typeof value!=='object'||Array.isArray(value)||Object.getPrototypeOf(value)!==Object.prototype)fail(name+'은 객체여야 합니다.');
    return value;
  };
  const keys=(value,allowed,name)=>{
    const set=new Set(allowed);
    if(Object.keys(value).some(key=>!set.has(key)))fail(name+'에 알 수 없는 속성이 있습니다.');
  };
  function actorReference(value){
    if(value===null)return true;
    if(!value||typeof value!=='object'||Array.isArray(value)||![Object.prototype,null].includes(Object.getPrototypeOf(value)))return false;
    const names=Object.keys(value);
    return names.length===4&&names.every(name=>['session','levelId','actorId','generation'].includes(name))&&
      id.test(value.session)&&id.test(value.levelId)&&id.test(value.actorId)&&Number.isSafeInteger(value.generation)&&value.generation>=0;
  }

  function descriptor(schema){
    object(schema,'타입 descriptor');keys(schema,['version','root'],'타입 descriptor');
    if(schema.version!==SCHEMA_VERSION||!own(schema,'root'))fail('지원하지 않는 타입 descriptor 버전입니다.');
    if(!schema.root||!['array','map','record'].includes(schema.root.kind))fail('typeSchema root는 array·map·record여야 합니다.');
    let nodes=0;
    function visit(type,depth){
      nodes++;if(depth>MAX_DEPTH||nodes>MAX_NODES)fail('복합 타입 깊이 또는 노드 한도를 초과했습니다.');
      object(type,'타입 노드');keys(type,['kind','items','values','fields'],'타입 노드');
      if(typeof type.kind!=='string')fail('타입 노드 종류가 필요합니다.');
      if(['boolean','number','string','actor'].includes(type.kind)){
        if(Object.keys(type).some(key=>key!=='kind'))fail('기본 타입에는 하위 descriptor를 넣을 수 없습니다.');
      }else if(type.kind==='array'){
        if(!own(type,'items')||own(type,'values')||own(type,'fields'))fail('array 타입에는 items 하나가 필요합니다.');
        visit(type.items,depth+1);
      }else if(type.kind==='map'){
        if(!own(type,'values')||own(type,'items')||own(type,'fields'))fail('map 타입에는 values 하나가 필요합니다.');
        visit(type.values,depth+1);
      }else if(type.kind==='record'){
        if(!Array.isArray(type.fields)||type.fields.length<1||type.fields.length>MAX_FIELDS||own(type,'items')||own(type,'values'))fail('record 타입에는 1~32개 필드만 지정할 수 있습니다.');
        const seen=new Set();
        for(const field of type.fields){
          object(field,'record 필드');keys(field,['name','type'],'record 필드');
          if(typeof field.name!=='string'||!id.test(field.name)||seen.has(field.name)||!own(field,'type'))fail('record 필드 ID가 잘못되었거나 중복되었습니다.');
          seen.add(field.name);visit(field.type,depth+1);
        }
      }else fail('지원하지 않는 복합 타입 '+type.kind+'입니다.');
    }
    visit(schema.root,1);
    return schema.root;
  }

  function validate(value,schema){
    const root=descriptor(schema),encoded=JSON.stringify(value);
    if(encoded===undefined||new TextEncoder().encode(encoded).length>MAX_VALUE_BYTES)fail('복합 변수 값은 UTF-8 256 KiB 이하여야 합니다.');
    let nodes=0;
    function visit(type,item,depth){
      nodes++;if(depth>MAX_DEPTH||nodes>MAX_NODES)fail('복합 값 깊이 또는 노드 한도를 초과했습니다.');
      switch(type.kind){
        case 'boolean':if(typeof item!=='boolean')fail('boolean 값이 필요합니다.');break;
        case 'number':if(typeof item!=='number'||!Number.isFinite(item)||item< -1e6||item>1e6)fail('number 값이 허용 범위를 벗어났습니다.');break;
        case 'string':if(typeof item!=='string'||[...item].length>160)fail('string 값은 160자 이하여야 합니다.');break;
        case 'actor':if(!actorReference(item))fail('actor 값은 null 또는 유효한 액터 참조여야 합니다.');break;
        case 'array':
          if(!Array.isArray(item)||item.length>MAX_ELEMENTS)fail('array 값은 128개 이하의 배열이어야 합니다.');
          for(const child of item)visit(type.items,child,depth+1);
          break;
        case 'map':{
          object(item,'map 값');const entries=Object.entries(item);
          if(entries.length>MAX_ELEMENTS)fail('map 값은 128개 이하의 객체여야 합니다.');
          for(const [key,child] of entries){if(!key.trim()||[...key].length>MAX_KEY_LENGTH)fail('map key는 공백이 아닌 64자 이하 문자열이어야 합니다.');visit(type.values,child,depth+1);}
          break;
        }
        case 'record':{
          object(item,'record 값');
          if(Object.keys(item).length!==type.fields.length)fail('record 값의 필드 구성이 descriptor와 다릅니다.');
          for(const field of type.fields){if(!own(item,field.name))fail('record 필드 '+field.name+'가 없습니다.');visit(field.type,item[field.name],depth+1);}
          break;
        }
        default:fail('지원하지 않는 복합 값 타입 '+type.kind+'입니다.');
      }
    }
    visit(root,value,1);return value;
  }

  function validateInitial(value,schema){
    validate(value,schema);
    const root=descriptor(schema);
    function visit(type,item){
      if(type.kind==='actor'){if(item!==null)fail('복합 초기값의 actor 참조는 null이어야 합니다.');return;}
      if(type.kind==='array')for(const child of item)visit(type.items,child);
      else if(type.kind==='map')for(const child of Object.values(item))visit(type.values,child);
      else if(type.kind==='record')for(const field of type.fields)visit(field.type,item[field.name]);
    }
    visit(root,value);return value;
  }

  function remapActors(value,schema,mapper){
    if(typeof mapper!=='function')fail('actor 참조 변환기가 필요합니다.');
    validate(value,schema);const root=descriptor(schema);
    const define=(object,key,item)=>Object.defineProperty(object,key,{value:item,enumerable:true,writable:true,configurable:true});
    function visit(type,item){
      if(type.kind==='actor')return item===null?null:mapper(item);
      if(type.kind==='array')return item.map(child=>visit(type.items,child));
      if(type.kind==='map'){
        const result={};for(const [key,child]of Object.entries(item))define(result,key,visit(type.values,child));return result;
      }
      if(type.kind==='record'){
        const result={};for(const field of type.fields)define(result,field.name,visit(field.type,item[field.name]));return result;
      }
      return item;
    }
    const result=visit(root,value);validate(result,schema);return result;
  }

  function clone(value,schema){
    return remapActors(value,schema,reference=>({...reference}));
  }

  function equals(left,right,schema){
    const root=descriptor(schema);
    validate(left,schema);validate(right,schema);
    function equal(type,a,b){
      if(type.kind==='boolean'||type.kind==='number'||type.kind==='string')return a===b;
      if(type.kind==='actor')return a===b||a!==null&&b!==null&&a.session===b.session&&a.levelId===b.levelId&&a.actorId===b.actorId&&a.generation===b.generation;
      if(type.kind==='array')return a.length===b.length&&a.every((item,index)=>equal(type.items,item,b[index]));
      if(type.kind==='map'){
        const keysA=Object.keys(a),keysB=Object.keys(b);
        return keysA.length===keysB.length&&keysA.every(key=>own(b,key)&&equal(type.values,a[key],b[key]));
      }
      if(type.kind==='record')return type.fields.every(field=>equal(field.type,a[field.name],b[field.name]));
      return false;
    }
    return equal(root,left,right);
  }

  function sameType(left,right){
    const a=descriptor({version:SCHEMA_VERSION,root:left}),b=descriptor({version:SCHEMA_VERSION,root:right});
    function equal(x,y){
      if(x.kind!==y.kind)return false;
      if(x.kind==='array')return equal(x.items,y.items);
      if(x.kind==='map')return equal(x.values,y.values);
      if(x.kind==='record')return x.fields.length===y.fields.length&&x.fields.every((field,index)=>field.name===y.fields[index].name&&equal(field.type,y.fields[index].type));
      return true;
    }
    return equal(a,b);
  }

  function compositeExpressionSchema(value,variables){
    let nodes=0;
    function lookup(key){
      if(variables instanceof Map)return variables.get(key);
      return Array.isArray(variables)?variables.find(item=>item?.id===key):null;
    }
    function walk(node,depth){
      nodes++;if(depth>8||nodes>64)return null;
      if(typeof node==='boolean')return {type:'boolean',constant:node};
      if(typeof node==='number')return Number.isFinite(node)&&node>=-1e6&&node<=1e6?{type:'number',constant:node}:null;
      if(typeof node==='string')return [...node].length<=160?{type:'string',constant:node}:null;
      if(!node||typeof node!=='object'||Array.isArray(node)||![Object.prototype,null].includes(Object.getPrototypeOf(node)))return null;
      const names=Object.keys(node);
      if(node.kind==='literal'&&names.length===2&&names.includes('kind')&&names.includes('value')){
        if(node.value===null||!['boolean','number','string'].includes(typeof node.value))return null;
        return walk(node.value,depth);
      }
      if(node.kind==='variable'&&names.length===2&&names.includes('kind')&&names.includes('variable')&&typeof node.variable==='string'){
        const variable=lookup(node.variable);if(!variable)return null;
        if(['boolean','number','string'].includes(variable.type)&&variable.typeSchema===undefined)return {type:variable.type};
        try{
          const root=descriptor(variable.typeSchema);
          return root.kind===variable.type?{type:variable.type,schema:variable.typeSchema}:null;
        }catch{return null;}
      }
      if(node.kind==='operation'&&names.length===3&&names.includes('kind')&&names.includes('op')&&names.includes('args')&&
        ['sort','append','removeAt','put','delete'].includes(node.op)&&Array.isArray(node.args)&&node.args.length>0){
        const collection=walk(node.args[0],depth+1);
        if(!collection?.schema)return null;
        try{
          const root=descriptor(collection.schema);
          return ['array','map'].includes(root.kind)?{type:root.kind,schema:collection.schema}:null;
        }catch{return null;}
      }
      if(node.kind!=='operation'||names.length!==3||!names.includes('kind')||!names.includes('op')||!names.includes('args')||node.op!=='get'||!Array.isArray(node.args)||node.args.length!==2)return null;
      const collection=walk(node.args[0],depth+1),key=walk(node.args[1],depth);
      if(!collection?.schema||!['array','map'].includes(collection.type))return null;
      const root=descriptor(collection.schema),expected=root.kind==='array'?'number':'string';
      if(key?.type!==expected)return null;
      if(expected==='number'&&Object.hasOwn(key,'constant')&&(!Number.isSafeInteger(key.constant)||key.constant<0))return null;
      if(expected==='string'&&Object.hasOwn(key,'constant')&&(!key.constant.trim()||[...key.constant].length>MAX_KEY_LENGTH))return null;
      const child=root.kind==='array'?root.items:root.values;
      if(!child||!['array','map','record'].includes(child.kind))return null;
      return {type:child.kind,schema:{version:SCHEMA_VERSION,root:child}};
    }
    const result=walk(value,1);
    return result?.schema??null;
  }

  function compositeGetOnly(value){
    if(!value||typeof value!=='object'||Array.isArray(value)||value.kind!=='operation')return true;
    return value.op==='get'&&Array.isArray(value.args)&&value.args.length===2&&value.args.every(compositeGetOnly);
  }

  const api=Object.freeze({descriptor,validate,validateInitial,remapActors,clone,equals,sameType,compositeExpressionSchema,compositeGetOnly,limits:Object.freeze({maxDepth:MAX_DEPTH,maxNodes:MAX_NODES,maxFields:MAX_FIELDS,maxElements:MAX_ELEMENTS,maxKeyLength:MAX_KEY_LENGTH,maxValueBytes:MAX_VALUE_BYTES})});
  globalThis.VibeValueTypes=api;
  if(typeof module!=='undefined'&&module.exports)module.exports=api;
})();
