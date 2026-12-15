/* Three.js scene geometry and materials. */
(() => {
  'use strict';

  const palettes = {
    grove: {
      sky: ['#8db5bf', '#d8e1c9', '#f3e6c7'], haze: '#d2dfcf', sun: '#fff2c9', ambient: '#dcebe2',
      grass: ['#98af6b', '#abba70', '#a2b16c', '#b6bc78', '#94a667'],
      cliff: ['#647e75', '#779184', '#657a70', '#7d8874', '#556f67'],
      soil: ['#b68e61', '#a98960', '#9a805d'], needle: ['#254f47', '#326655', '#497d5f', '#5a8c69'],
      moss: '#85a35d', flowers: ['#f5d685', '#f6e9ba', '#c4cf77'], gem: '#53dfd8', flame: '#ffd99a'
    },
    dusk: {
      sky: ['#858bb0', '#dfb2ac', '#ffdda6'], haze: '#dfbeb0', sun: '#ffe1ac', ambient: '#f5d8d4',
      grass: ['#bb9b66', '#c0a66f', '#c8ad79', '#ad956c', '#ceae79'],
      cliff: ['#7b747e', '#93838a', '#8b7580', '#987e78', '#716f7c'],
      soil: ['#b48267', '#a37e65', '#a17e63'], needle: ['#3d4857', '#465566', '#5d6a6d', '#75816f'],
      moss: '#a19069', flowers: ['#f4c380', '#d1a9c1', '#fad69e'], gem: '#cf9cff', flame: '#ffd58a'
    },
    frost: {
      sky: ['#9ebccd', '#d1e2e8', '#e8eef2'], haze: '#d3e3e8', sun: '#fdf4df', ambient: '#e2eeff',
      grass: ['#c9dce0', '#dfebea', '#d2e1e0', '#dbe8e6', '#c4d6d9'],
      cliff: ['#778e9c', '#859eab', '#698594', '#8ea4ad', '#6e8796'],
      soil: ['#a5b9bb', '#90a7ad', '#91a6a9'], needle: ['#305763', '#42707a', '#5c8790', '#cbdedd'],
      moss: '#a3bab9', flowers: ['#c6b1cc', '#c4d9e1', '#f4e4bd'], gem: '#559de9', flame: '#ffd4a0'
    }
  };

  function seeded(seed) {
    let state = seed >>> 0;
    return () => {
      state = (Math.imul(1664525, state) + 1013904223) >>> 0;
      return state / 4294967296;
    };
  }
  function hash(value) {
    let state = 2166136261;
    for (const c of value) state = Math.imul(state ^ c.charCodeAt(0), 16777619);
    return state >>> 0;
  }
  const clamp = (n, min, max) => Math.max(min, Math.min(max, n));
  const tau = 2 * Math.PI;
  const choose = (values, rand) => values[Math.floor(rand() * values.length)];

  // Batched triangles keep the entire island to a small number of draw calls.
  function makeArt(T) {
    const box = new T.BoxGeometry(1, 1, 1).toNonIndexed();
    const pebble = new T.IcosahedronGeometry(1, 0);
    const sphere = new T.SphereGeometry(1,16,12).toNonIndexed();
    const prisms = new Map();
    const colors = new Map();
    const shared = new T.MeshStandardMaterial({vertexColors:true, roughness:0.96, metalness:0});
    const imported=shared.clone(); imported.side=T.DoubleSide;
    const importedMaterials = new Map(), importedTextures = new Map();
    function materialKey(textureKey, roughness, metalness, alphaMode='OPAQUE', alphaCutoff=0.5) {
      return `${textureKey || 'plain'}:${roughness}:${metalness}:${alphaMode}:${alphaCutoff}`;
    }
    function importedPBRMaterial(maps={}, uvOrigin='bottom-left', roughness=0.96, metalness=0, alphaMode='OPAQUE', alphaCutoff=0.5) {
      const entries=[['baseColor',maps.baseColor,T.SRGBColorSpace],['normal',maps.normal,T.NoColorSpace],['metalRoughness',maps.metalRoughness,T.NoColorSpace]];
      if(entries.some(([,image])=>image&&(!image.id||typeof image.png!=='string'||!image.png)))return null;
      if(!['OPAQUE','MASK','BLEND'].includes(alphaMode)||!Number.isFinite(alphaCutoff)||alphaCutoff<0||alphaCutoff>1)throw new Error('PBR 재질의 alphaMode·alphaCutoff를 확인하세요.');
      const effectiveAlphaMode=maps.baseColor?alphaMode:'OPAQUE';
      const textureKey=entries.filter(([,image])=>image).map(([role,image,colorSpace])=>`${role}:${image.id}:${uvOrigin}:${colorSpace}`).join('|');
      if(!textureKey)return importedMeshMaterial(roughness,metalness);
      const key = materialKey('maps:' + textureKey,roughness,metalness,effectiveAlphaMode,alphaCutoff);
      if (importedMaterials.has(key)) return importedMaterials.get(key);
      const textureFor=(role,image,colorSpace)=>{
        if(!image)return null;
        const cacheKey=`${image.id}:${uvOrigin}:${colorSpace}`;
        let texture=importedTextures.get(cacheKey);
        if(!texture){
          texture=new T.TextureLoader().load('data:image/png;base64,'+image.png);
          texture.flipY=uvOrigin!=='top-left';
          texture.colorSpace=colorSpace;
          texture.wrapS=texture.wrapT=T.RepeatWrapping;
          importedTextures.set(cacheKey,texture);
        }
        return texture;
      };
      const material=imported.clone();
      material.roughness=roughness;
      material.metalness=metalness;
      material.map=textureFor('baseColor',maps.baseColor,T.SRGBColorSpace);
      material.normalMap=textureFor('normal',maps.normal,T.NoColorSpace);
      const metalRoughness=textureFor('metalRoughness',maps.metalRoughness,T.NoColorSpace);
      material.roughnessMap=metalRoughness;
      material.metalnessMap=metalRoughness;
      material.transparent=effectiveAlphaMode==='BLEND';
      material.depthWrite=!material.transparent;
      material.alphaTest=effectiveAlphaMode==='MASK'?alphaCutoff:0;
      material.needsUpdate=true;
      importedMaterials.set(key,material);
      return material;
    }
    function importedImageMaterial(id, png, uvOrigin='bottom-left', roughness=0.96, metalness=0, alphaMode='OPAQUE', alphaCutoff=0.5) {
      if (!id || typeof png !== 'string' || !png) return null;
      return importedPBRMaterial({baseColor:{id,png}},uvOrigin,roughness,metalness,alphaMode,alphaCutoff);
    }
    function importedMeshMaterial(roughness=0.96, metalness=0) {
      if (roughness === 0.96 && metalness === 0) return imported;
      const key = materialKey('',roughness,metalness);
      if (importedMaterials.has(key)) return importedMaterials.get(key);
      const material = imported.clone();
      material.roughness = roughness;
      material.metalness = metalness;
      material.needsUpdate = true;
      importedMaterials.set(key,material);
      return material;
    }
    function disposeImportedImages() {
      for (const material of importedMaterials.values()) material.dispose();
      for (const texture of importedTextures.values()) texture.dispose();
      importedMaterials.clear();
      importedTextures.clear();
    }
    function color(value) {
      if (!colors.has(value)) colors.set(value, new T.Color(value));
      return colors.get(value);
    }
    function tint(base, target, amount) {
      return '#' + color(base).clone().lerp(color(target), amount).getHexString();
    }
    function prism(sides, ratio) {
      const key = sides + '/' + ratio;
      if (!prisms.has(key)) {
        prisms.set(key, new T.CylinderGeometry(ratio, 1, 1, sides, 1, false).toNonIndexed());
      }
      return prisms.get(key);
    }
    const matrix = new T.Matrix4();
    const p = new T.Vector3(), q = new T.Quaternion(), s = new T.Vector3(), e = new T.Euler();
    class Brush {
      constructor() {
        this.positions = [];
        this.colors = [];
      }
      tri(a,b,c,shade) {
        const pigment = color(shade);
        for (const v of [a,b,c]) {
          this.positions.push(...v);
          this.colors.push(pigment.r,pigment.g,pigment.b);
        }
      }
      shape(geometry, shade, x,y,z, sx,sy,sz, yaw=0, pitch=0,roll=0) {
        matrix.compose(p.set(x,y,z),q.setFromEuler(e.set(pitch,yaw,roll,'YXZ')),s.set(sx,sy,sz));
        const source = geometry.attributes.position;
        const pigment = color(shade);
        for (let i=0; i<source.count; i++) {
          p.fromBufferAttribute(source,i).applyMatrix4(matrix);
          this.positions.push(p.x,p.y,p.z);
          this.colors.push(pigment.r,pigment.g,pigment.b);
        }
      }
      box(shade,x,y,z,sx,sy,sz,yaw=0,pitch=0,roll=0) { this.shape(box,shade,x,y,z,sx,sy,sz,yaw,pitch,roll); }
      stone(shade,x,y,z,sx,sy,sz,yaw=0,pitch=0,roll=0) { this.shape(pebble,shade,x,y,z,sx,sy,sz,yaw,pitch,roll); }
      sphere(shade,x,y,z,r) {this.shape(sphere,shade,x,y,z,r,r,r);}
      taper(shade,x,y,z,r,height,sides,ratio=0,yaw=0,pitch=0,roll=0) { this.shape(prism(sides,ratio),shade,x,y,z,r,height,r,yaw,pitch,roll); }
      mesh() {
        const geom = new T.BufferGeometry();
        geom.setAttribute('position',new T.Float32BufferAttribute(this.positions,3));
        geom.setAttribute('color',new T.Float32BufferAttribute(this.colors,3));
        geom.computeVertexNormals();
        const mesh = new T.Mesh(geom,shared);
        mesh.castShadow = mesh.receiveShadow = true;
        return mesh;
      }
    }
    return {T, Brush, tint, imported, importedImageMaterial, importedPBRMaterial, importedMeshMaterial, disposeImportedImages, dispose() {disposeImportedImages();box.dispose(); pebble.dispose(); sphere.dispose(); for (const geom of prisms.values()) geom.dispose(); shared.dispose(); imported.dispose();}};
  }

  function treeShape(b,p,rand,custom,theme) {
    const height = 2.55 + rand() * 0.24;
    const needles = custom ? p.needle.map((v,i) => i === 3 && theme === 'frost' ? v : custom) : p.needle;
    b.taper('#795d44',0,0.58,0,0.15,1.16,6,0.72,0.1);
    const turn = rand() * tau;
    for (let tier=0; tier<4; tier++) {
      const r = (1-tier*0.19)*(0.83+rand()*0.1);
      const base = 0.55 + tier*0.40;
      const peak = tier === 3 ? height : base + 1.10 - tier*0.06;
      const n = 9;
      let ring = [];
      for (let j=0; j<n; j++) {
        const a = turn + j*tau/n + tier*0.44;
        const rad = r*(j%2 ? 0.9 : 1.04);
        ring.push([Math.cos(a)*rad,base+rand()*0.1,Math.sin(a)*rad]);
      }
      for (let j=0; j<n; j++) {
        const next = ring[(j+1)%n];
        const shade = needles[theme === 'frost' && tier >= 2 ? 3 : (j%4===0 ? Math.min(3,tier+1) : tier)];
        b.tri(next,ring[j],[0.035*tier,peak,0],shade);
        b.tri(ring[j],next,[0,base-0.02,0],needles[0]);
      }
    }
  }

  function gateShape(b,p,shade,tint) {
    const cap = tint(shade,'#e0d8b9',0.35);
    const dark = tint(shade,'#344849',0.4);
    for (const sign of [-1,1]) {
      const x = sign*1.11;
      b.box(dark,x,0.16,0,0.85,0.32,0.96,sign*0.018);
      b.box(shade,x,0.51,0,0.65,0.40,0.73,-sign*0.025);
      b.box(cap,x,0.755,0,0.72,0.11,0.79);
      b.box(shade,x,1.28,0,0.58,0.94,0.63);
      b.box(dark,x,1.78,0,0.61,0.09,0.68);
      b.box(shade,x,2.05,0,0.59,0.46,0.65);
      b.box(cap,x,2.35,0,0.77,0.18,0.83);
      b.box('#d4bc89',x,1.47,0.33,0.055,0.34,0.025);
      b.box('#dfc99a',x,1.28,0.33,0.18,0.055,0.029);
      b.stone(p.moss,x-0.15,0.36,0.38,0.32,0.10,0.22);
    }
    // Six voussoirs and a keystone form a freestanding arch.
    const cy=2.38, outer=1.48, inner=0.85;
    for (let i=0; i<7; i++) {
      const a=i*Math.PI/7+0.008, c=(i+1)*Math.PI/7-0.008;
      const front=[[inner*Math.cos(a),cy+inner*Math.sin(a),0.35],
        [outer*Math.cos(a),cy+outer*Math.sin(a),0.35],
        [outer*Math.cos(c),cy+outer*Math.sin(c),0.35],
        [inner*Math.cos(c),cy+inner*Math.sin(c),0.35]];
      const back=front.map(v=>[v[0],v[1],-0.35]);
      const tone=i===3 ? cap : (i%2 ? shade : tint(shade,cap,0.38));
      b.tri(front[0],front[1],front[2],tone); b.tri(front[0],front[2],front[3],tone);
      b.tri(back[2],back[1],back[0],tone); b.tri(back[3],back[2],back[0],tone);
      for(let j=0;j<4;j++){
        const k=(j+1)%4;
        b.tri(front[j],back[j],back[k],tone); b.tri(front[j],back[k],front[k],tone);
      }
    }
    b.box('#bc9961',0,3.58,0.363,0.25,0.25,0.04,0,0,Math.PI/4);
    b.box('#f3ce80',0,3.58,0.395,0.13,0.13,0.045,0,0,Math.PI/4);
    b.taper(cap,0,0.065,0.15,1.07,0.13,10,1);
    // A notched pennant gives the landmark a readable silhouette.
    b.box('#7d6550',-1.39,2.83,0.03,0.75,0.065,0.075);
    const cloth=tint(p.gem,'#255256',0.54);
    const knots=[[-1.80,2.79,0.04],[-1.42,2.79,0.04],[-1.45,1.97,0.09],[-1.63,2.06,0.09],[-1.83,1.90,0.11]];
    for (const [i,j,k] of [[0,2,1],[0,3,2],[0,4,3]]) {
      b.tri(knots[i],knots[j],knots[k],cloth);
      b.tri(knots[k],knots[j],knots[i],cloth);
    }
    b.box('#e9dbab',-1.62,2.53,0.063,0.14,0.14,0.018,0,0,Math.PI/4);
  }

  function asset(art,o,p,theme,model=o.model,imageMaterial=null) {
    const {T,Brush,tint} = art;
    const b = new Brush();
    const rand=seeded(hash(o.id));
    const c=o.color;
    if(o.type==='entity'){
      const shape=o.components?.render?.shape;
      if(shape==='box')b.box(c||p.cliff[1],0,.5,0,1,1,1);
      else if(shape==='sphere')b.sphere(c||p.gem,0,.5,0,.5);
      else if(shape&&shape!=='model')return asset(art,{...o,type:shape,model:undefined},p,theme,undefined);
      if(shape==='box'||shape==='sphere'||!shape){const mesh=b.mesh();mesh.userData.objectId=o.id;mesh.position.set(o.x,o.y,o.z);mesh.scale.setScalar(o.scale);return mesh;}
    }
    if(model && imageMaterial && (imageMaterial.map||imageMaterial.normalMap||imageMaterial.roughnessMap||imageMaterial.metalnessMap) && Array.isArray(model.texcoords) && model.texcoords.length===model.vertices.length/3*2){
      const geometry=new T.BufferGeometry();
      const pigment=new T.Color(c || '#ffffff');
      const colors=Array.from({length:model.vertices.length/3},()=>[pigment.r,pigment.g,pigment.b]).flat();
      geometry.setAttribute('position',new T.Float32BufferAttribute(model.vertices,3));
      geometry.setAttribute('uv',new T.Float32BufferAttribute(model.texcoords,2));
      geometry.setAttribute('color',new T.Float32BufferAttribute(colors,3));
      geometry.setIndex(model.indices);
      if(Array.isArray(model.normals)&&model.normals.length===model.vertices.length)
        geometry.setAttribute('normal',new T.Float32BufferAttribute(model.normals,3));
      else geometry.computeVertexNormals();
      geometry.computeBoundingBox();geometry.computeBoundingSphere();
      const mesh=new T.Mesh(geometry,imageMaterial);
      mesh.castShadow=mesh.receiveShadow=true;
      mesh.userData.objectId=o.id;
      mesh.position.set(o.x,o.y,o.z);mesh.scale.setScalar(o.scale);
      if(o.type==='player')mesh.rotation.y=0.65;
      return mesh;
    }
    if(model){
      const colors={tree:p.needle[2],gate:p.cliff[1],player:'#c2643a',crystal:p.gem,
        rock:p.cliff[1],lamp:p.flame,hazard:'#bd7469',platform:p.cliff[2]};
      const geometry=new T.BufferGeometry();
      const {vertices,indices}=model;
      const pigment=new T.Color(c || colors[o.type] || p.cliff[1]);
      geometry.setAttribute('position',new T.Float32BufferAttribute(vertices,3));
      geometry.setAttribute('color',new T.Float32BufferAttribute(Array.from({length:vertices.length/3},()=>[pigment.r,pigment.g,pigment.b]).flat(),3));
      geometry.setIndex(indices);
      if(Array.isArray(model.normals)&&model.normals.length===vertices.length)
        geometry.setAttribute('normal',new T.Float32BufferAttribute(model.normals,3));
      else geometry.computeVertexNormals();
      if(Array.isArray(model.texcoords)&&model.texcoords.length===vertices.length/3*2)
        geometry.setAttribute('uv',new T.Float32BufferAttribute(model.texcoords,2));
      geometry.computeBoundingBox();geometry.computeBoundingSphere();
      const mesh=new T.Mesh(geometry,imageMaterial || art.imported);
      mesh.castShadow=mesh.receiveShadow=true;
      mesh.userData.objectId=o.id;
      mesh.position.set(o.x,o.y,o.z);mesh.scale.setScalar(o.scale);
      if(o.type==='player')mesh.rotation.y=0.65;
      return mesh;
    } else switch (o.type) {
      case 'tree': treeShape(b,p,rand,c,theme); break;
      case 'gate': {
        gateShape(b,p,c || '#8f9f91',tint);
        if (o.portal) {
          const glow=tint(p.gem,'#c5fff9',.55);
          for (const side of [-1,1]) b.box(glow,side*.83,1.24,0,.075,2.28,.12);
          for (let i=0;i<12;i++) {
            const a=(i+.5)*Math.PI/12;
            b.box(glow,.83*Math.cos(a),2.38+.83*Math.sin(a),0,.231,.075,.12,0,0,a+Math.PI/2);
          }
        }
        break;
      }
      case 'rock': {
        const stone=c || choose(p.cliff,rand);
        b.stone(stone,0,0.34,0,0.9,0.75,0.74,rand()*tau,0.12,0.15);
        b.stone(tint(stone,p.moss,0.5),0.03,0.82,0.02,0.58,0.26,0.54,0.52);
        b.stone(tint(stone,'#c5c7a9',0.23),0.6,0.14,0.29,0.39,0.35,0.35,0.7);
        break;
      }
      case 'crystal': {
        const gem=c || p.gem;
        const facet=(x,y,z,r,h,angle)=>{
          const ring=[];
          for(let i=0;i<5;i++){
            const a=angle+i*tau/5;
            ring.push([x+r*Math.cos(a),y+h*0.44,z+r*Math.sin(a)]);
          }
          for(let i=0;i<5;i++){
            const next=ring[(i+1)%5], v=ring[i];
            b.tri(next,v,[x+r*0.17,y+h,z],tint(gem,'#eafff4',i%3*0.21));
            b.tri(v,next,[x-r*0.10,y,z],tint(gem,'#28666b',i%2*0.29));
          }
        };
        facet(0,0.07,0,0.31,1.02,0.2);
        facet(-0.27,0.03,0.04,0.17,0.52,1.1);
        facet(0.20,0.03,0.15,0.13,0.41,0.15);
        break;
      }
      case 'player': {
        const cloak=c || '#c2643a';
        b.box('#413e36',-0.16,0.13,0.04,0.22,0.25,0.35);
        b.box('#413e36',0.16,0.13,0.04,0.22,0.25,0.35);
        b.taper(cloak,0,0.52,0,0.37,0.58,7,0.63,0.12);
        b.stone('#9d5135',-0.30,0.6,0,0.13,0.25,0.15);
        b.stone('#9d5135',0.30,0.6,0,0.13,0.25,0.15);
        b.stone('#e6b57f',0,0.99,0.09,0.29,0.31,0.26);
        b.stone(tint(cloak,'#f3c488',0.20),0,1.11,-0.015,0.39,0.36,0.32);
        b.box('#493c36',0,1.025,0.255,0.30,0.11,0.035);
        b.box('#ebcd88',0,0.80,0.10,0.5,0.115,0.37);
        b.box('#7e573b',0,0.58,-0.29,0.39,0.42,0.18);
        b.box('#d4ac70',0,0.72,-0.31,0.40,0.08,0.19);
        break;
      }
      case 'lamp': {
        b.taper('#87917c',0,0.12,0,0.39,0.24,7,0.90);
        b.taper('#6e5742',0,0.8,0,0.10,1.4,6,0.9);
        b.taper('#64513d',0,1.48,0,0.27,0.16,4,0.8,Math.PI/4);
        b.taper(c || p.flame,0,1.73,0,0.24,0.35,4,0.83,Math.PI/4);
        b.taper('#58645a',0,2.02,0,0.35,0.29,4,0.07,Math.PI/4);
        break;
      }
      case 'platform': {
        b.taper(c || '#84988b',0,0.42,0,1.15,0.84,8,0.90,0.1);
        b.taper(tint(c || '#84988b',p.grass[2],0.55),0,0.91,0,1.10,0.16,8,0.97,0.1);
        break;
      }
      case 'hazard': {
        b.stone('#715351',0,0.10,0,0.87,0.23,0.75);
        const shade=c || '#bd7469';
        for (let j=0;j<7;j++){
          const a=j*tau/6;
          const r=j===6 ? 0 : 0.48;
          b.taper(j%2 ? tint(shade,'#f9d6bc',0.25):shade,Math.cos(a)*r,0.45,Math.sin(a)*r,0.18,0.65+rand()*0.25,5,0,a,Math.sin(a)*0.18);
        }
        break;
      }
    }
    const mesh=b.mesh();
    if(model) mesh.material=imageMaterial || art.imported;
    mesh.userData.objectId=o.id;
    mesh.position.set(o.x,o.y,o.z); mesh.scale.setScalar(o.scale);
    if(o.type==='player') mesh.rotation.y=0.65;
    return mesh;
  }

  function terrain(art,p,extent,scene) {
    const b=new art.Brush();
    const {rx,rz}=extent;
    const rand=seeded(7151 + scene.theme.length);
    const n=38, rings=[];
    const edge=Array.from({length:n},()=>0.966+rand()*0.061);
    for(let k=1;k<=5;k++){
      const ring=[];
      for(let i=0;i<n;i++){
        const a=(i+(k%2 && k!==5 ? 0.43 : 0))*tau/n;
        const r=k/5*(k===5 ? edge[i] : 0.92+rand()*0.12);
        ring.push([Math.cos(a)*r*rx,k===5 ? -0.03-rand()*0.06 : -0.005-rand()*0.035,Math.sin(a)*r*rz]);
      }
      rings.push(ring);
    }
    const meadow=p.grass.map(shade=>art.tint(p.grass[2],shade,0.38));
    for(let i=0;i<n;i++){
      const j=(i+1)%n;
      b.tri([0,-0.02,0],rings[0][j],rings[0][i],choose(meadow,rand));
      for(let k=1;k<5;k++){
        const inner=rings[k-1], outer=rings[k];
        b.tri(inner[i],outer[j],outer[i],choose(meadow,rand));
        b.tri(inner[i],inner[j],outer[j],choose(meadow,rand));
      }
    }
    const top=rings[4];
    const lower=(ring,inset,depth,noise)=>ring.map(v=>[v[0]*inset+rand()*0.22,-depth-rand()*noise,v[2]*inset+rand()*0.22]);
    const dirt=lower(top,0.984,0.29,0.35);
    const upperCliff=lower(top,0.956,1.28,0.85);
    const lowerCliff=lower(top,0.84,2.55,1.2);
    const base=lower(top,0.55,3.8,1.15);
    for(const [upper,below,shades] of [[top,dirt,p.soil],[dirt,upperCliff,p.cliff],[upperCliff,lowerCliff,p.cliff],[lowerCliff,base,p.cliff]]) {
      for(let i=0;i<n;i++){
        const j=(i+1)%n;
        b.tri(upper[i],upper[j],below[j],choose(shades,rand));
        b.tri(upper[i],below[j],below[i],choose(shades,rand));
      }
    }
    for(let i=0;i<n;i++) b.tri(base[i],base[(i+1)%n],[0,-5.5,0],p.cliff[0]);
    // Small striated rocks and moss below the meadow break up the lower silhouette.
    for(let i=0;i<35;i++){
      const a=rand()*tau, r=0.82+rand()*0.16;
      b.stone(choose(p.cliff,rand),Math.cos(a)*rx*r,-1.5-rand()*1.7,Math.sin(a)*rz*r,0.7+rand(),0.8+rand(),0.66+rand(),a);
    }
    for(let i=0;i<16;i++){
      const a=rand()*tau, x=Math.cos(a)*rx*0.995,z=Math.sin(a)*rz*0.995;
      for(let k=0;k<3+rand()*3;k++) b.stone(p.moss,x*(1-k*0.009),-k*0.22-0.10,z*(1-k*0.009),0.19,0.23,0.22,a+k);
    }

    // A shallow stream runs to a curtain of water over the southern cliff.
    const stream=scene.theme==='dusk' ? ['#82999c','#b5c0af','#e1d5ad'] :
      scene.theme==='frost' ? ['#8fbdc8','#b5d6d9','#e7eff0'] : ['#599d99','#84bbb0','#d8e6c8'];
    const endZ=top[7][2]*1.012;
    const endX=top[7][0];
    function waterX(t){return endX+(t-1)*rx*0.31+Math.sin(t*tau)*rx*0.14;}
    function bank(t){
      const w=0.50+0.17*Math.sin(t*4+0.3);
      return [[waterX(t)-w,0.046,t*endZ],[waterX(t)+w,0.046,t*endZ]];
    }
    let prev=bank(-0.84);
    for(let i=1;i<=31;i++){
      const t=-0.84+1.84*i/31, next=bank(t);
      b.tri(prev[0],next[0],prev[1],stream[0]);b.tri(prev[1],next[0],next[1],stream[0]);
      const x=waterX(t),z=t*endZ;
      if(i%2===0) b.stone(stream[1],x+(rand()-0.5)*0.59,0.049,z,0.21,0.013,0.045,rand()*0.4);
      if(i%3===0) b.stone(choose(p.cliff,rand),next[i%2][0],0.08,z,0.29,0.16,0.23,rand()*tau);
      prev=next;
    }
    const fallW=prev[1][0]-prev[0][0];
    for(let j=0;j<9;j++){
      const x=prev[0][0]+fallW*j/9, w=fallW/9+0.005, h=3.75+rand()*0.58;
      const a=[x,0.046,endZ], c=[x+w,0.046,endZ],v=[x+0.04,-h,endZ+0.54],d=[x+w+0.04,-h,endZ+0.54];
      const shade=stream[j%4===0?1:0];
      b.tri(a,v,c,shade);b.tri(c,v,d,shade);
      b.tri(c,v,a,shade);b.tri(d,v,c,shade);
      b.stone(stream[2],x,-h,endZ+0.48,0.26+rand()*0.2,0.27,0.42,rand()*tau);
    }
    // Timber planks span the shallow crossing.
    const cross=0.07, bridgeX=waterX(cross), bridgeZ=endZ*cross;
    for(let i=-4;i<=4;i++){
      b.box(i%3===0?'#b1936b':'#bba17a',bridgeX+i*0.23,0.105,bridgeZ,0.208,0.13,1.04+(i%2)*0.04,0.02*Math.sin(i));
    }
    for(const dx of [-0.87,0.87]) for(const dz of [-0.45,0.45]) {
      b.taper('#856e50',bridgeX+dx,0.21,bridgeZ+dz,0.074,0.42,6,0.92);
    }

    const player=scene.objects.find(o=>globalThis.VibeComponents.objectHasRole(o,'controller')||o.components?.controller);
    const gate=scene.objects.find(o=>globalThis.VibeComponents.objectHasRole(o,'exit'));
    const waypoints=[player,...scene.objects.filter(o=>globalThis.VibeComponents.objectHasRole(o,'collectible')).slice(0,10),gate].filter(Boolean);
    for(let k=0;k<waypoints.length-1;k++){
      const a=waypoints[k], c=waypoints[k+1];
      const length=Math.hypot(c.x-a.x,c.z-a.z);
      for(let d=0;d<length;d+=0.53+rand()*0.25){
        const t=d/Math.max(0.1,length), x=a.x+(c.x-a.x)*t,z=a.z+(c.z-a.z)*t;
        const pathColor=art.tint(p.grass[3],p.soil[0],0.30+rand()*0.2);
        if(z>=-0.84*endZ && z<=endZ && Math.abs(x-waterX(z/endZ))<0.85) continue;
        b.stone(pathColor,x+(rand()-0.5)*0.5,-0.015,z+(rand()-0.5)*0.5,0.4+rand()*0.51,0.06,0.32+rand()*0.5,rand()*tau);
      }
    }
    function nearPath(x,z) {
      return waypoints.some((a,i)=>{
        if(i===0) return false;
        const c=waypoints[i-1], dx=c.x-a.x, dz=c.z-a.z;
        const t=clamp(((x-a.x)*dx+(z-a.z)*dz)/(dx*dx+dz*dz || 1),0,1);
        return Math.hypot(x-a.x-dx*t,z-a.z-dz*t)<0.85;
      });
    }
    for(let i=0;i<130;i++) {
      const a=rand()*tau, radius=Math.sqrt(rand())*0.94, x=Math.cos(a)*radius*rx,z=Math.sin(a)*radius*rz;
      if(nearPath(x,z) || (z>=-0.84*endZ && Math.abs(x-waterX(z/endZ))<0.9)) continue;
      if(i%5===0){
        b.stone(choose(p.cliff,rand),x,0.055,z,0.19+rand()*0.2,0.12+rand()*0.1,0.19+rand()*0.2,a);
        continue;
      }
      const pigment=art.tint(p.grass[0],p.needle[2],0.25+rand()*0.22);
      for(let j=0;j<4;j++){
        const gx=x+(rand()-0.5)*0.34,gz=z+(rand()-0.5)*0.32,h=0.11+rand()*0.22;
        b.taper(pigment,gx,h/2,gz,0.045,h,3,0,j,0.12,rand()*0.3);
        if(i%4===0 && j<3) b.stone(choose(p.flowers,rand),gx,h,gz,0.066,0.041,0.07,a);
      }
    }
    return b.mesh();
  }

  function background(art,p,extent) {
    const b=new art.Brush(), rand=seeded(9214);
    const r=Math.max(extent.rx,extent.rz);
    // Distant outcrops sit below the playable surface, softened by height and fog.
    for(let i=0;i<12;i++){
      const a=i*tau/12+0.18;
      const d=r+13+rand()*17,x=Math.cos(a)*d,z=Math.sin(a)*d;
      const size=2+rand()*3.1, y=-4-rand()*3.8;
      b.stone(p.cliff[1],x,y-0.5,z,size*1.5,size*0.79,size*0.90,a,0.1);
      b.stone(p.grass[2],x,y+size*0.04,z,size*1.47,size*0.32,size*0.91,a);
      for(let j=0;j<3+rand()*5;j++){
        const gx=x+(rand()-0.5)*size*1.4, gz=z+(rand()-0.5)*size*0.7, h=0.9+rand()*1.9;
        b.taper(p.needle[1],gx,y+h*0.5+size*0.20,gz,h*0.26,h,6,0,j);
      }
    }
    for (const [x,z,size] of [[-r-12,-13,4.1],[-2,-r-16,3.2]]) {
      const y=-6.5;
      const cliff=art.tint(p.cliff[1],p.haze,0.65);
      const trees=art.tint(p.needle[1],p.haze,0.65);
      b.stone(cliff,x,y-0.74,z,size*1.6,size*0.83,size,0.4);
      b.stone(art.tint(p.grass[0],p.haze,0.63),x,y-0.12,z,size*1.57,size*0.30,size,0.4);
      for(let j=0;j<13;j++){
        const a=rand()*tau, radius=Math.sqrt(rand()), gx=x+Math.cos(a)*radius*size,gz=z+Math.sin(a)*radius*size*0.63;
        const h=1.1+rand()*2.05;
        b.taper(trees,gx,y+size*0.17+h/2,gz,h*0.25,h,6,0,j);
      }
    }
    // Banks of soft, faceted clouds provide a depth reference when orbiting.
    for(let i=0;i<32;i++) {
      const a=rand()*tau,d=r+6+rand()*31, x=Math.cos(a)*d,z=Math.sin(a)*d;
      const y=-9-rand()*6;
      const shade=art.tint(p.haze,'#fff8df',0.61+rand()*0.33);
      for(let j=0;j<3;j++) {
        b.stone(shade,x+(j-1)*1.15,y+(j===1 ? 0.22 : 0),z,1.5+rand()*0.9,0.27+rand()*0.34,0.9+rand()*0.6,rand());
      }
    }
    const mesh=b.mesh(); mesh.castShadow=false; mesh.receiveShadow=false;
    return mesh;
  }

  window.VibeArt = {palettes, makeArt, asset, terrain, background};
})();
