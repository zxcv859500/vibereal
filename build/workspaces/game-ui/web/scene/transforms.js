/* Shared authored affine transforms. Column-major matrices, degrees, Euler XYZ. */
(() => {
  'use strict';
  const identity = () => [1,0,0,0, 0,1,0,0, 0,0,1,0, 0,0,0,1];
  function multiply(a,b) {
    const out=Array(16).fill(0);
    for(let c=0;c<4;c++) for(let r=0;r<4;r++)
      for(let k=0;k<4;k++) out[c*4+r]+=a[k*4+r]*b[c*4+k];
    return out;
  }
  function quaternion(x=0,y=0,z=0) {
    const [sx,sy,sz]=[x,y,z].map(n=>Math.sin(n/2));
    const [cx,cy,cz]=[x,y,z].map(n=>Math.cos(n/2));
    return [sx*cy*cz+cx*sy*sz,cx*sy*cz-sx*cy*sz,cx*cy*sz+sx*sy*cz,cx*cy*cz-sx*sy*sz];
  }
  function rotation([x,y,z,w]) {
    return [1-2*(y*y+z*z),2*(x*y+z*w),2*(x*z-y*w),0,
      2*(x*y-z*w),1-2*(x*x+z*z),2*(y*z+x*w),0,
      2*(x*z+y*w),2*(y*z-x*w),1-2*(x*x+y*y),0,0,0,0,1];
  }
  function local(o) {
    const q=quaternion(...(o.rotation || [0,0,0]).map(n=>n*Math.PI/180));
    const m=rotation(q), scale=o.scale ?? 1;
    for(let c=0;c<3;c++) for(let r=0;r<3;r++) m[c*4+r]*=scale*(o.scale3?.[c] ?? 1);
    m[12]=o.x;m[13]=o.y;m[14]=o.z;
    return m;
  }
  function point(m,p) { return [0,1,2].map(r=>m[r]*p[0]+m[4+r]*p[1]+m[8+r]*p[2]+m[12+r]); }
  function vector(m,p) { return [0,1,2].map(r=>m[r]*p[0]+m[4+r]*p[1]+m[8+r]*p[2]); }
  function position(m) { return m.slice(12,15); }
  function inverse(m) {
    const a=m[0],b=m[4],c=m[8],d=m[1],e=m[5],f=m[9],g=m[2],h=m[6],i=m[10];
    const det=a*(e*i-f*h)-b*(d*i-f*g)+c*(d*h-e*g);
    if(!Number.isFinite(det) || Math.abs(det)<1e-15) throw new Error('변환 행렬을 뒤집을 수 없습니다.');
    const out=[(e*i-f*h)/det,(f*g-d*i)/det,(d*h-e*g)/det,0,
      (c*h-b*i)/det,(a*i-c*g)/det,(b*g-a*h)/det,0,
      (b*f-c*e)/det,(c*d-a*f)/det,(a*e-b*d)/det,0,0,0,0,1];
    const p=vector(out,m.slice(12,15));
    for(let k=0;k<3;k++) out[12+k]=-p[k];
    return out;
  }
  function normal(m,n) {
    const inv=inverse(m);
    const p=[0,1,2].map(r=>inv[r*4]*n[0]+inv[r*4+1]*n[1]+inv[r*4+2]*n[2]);
    const length=Math.hypot(...p) || 1;
    return p.map(n=>n/length);
  }
  function lengths(m) { return [0,4,8].map(k=>Math.hypot(m[k],m[k+1],m[k+2])); }
  function orientation(m) {
    // Gram-Schmidt supplies a display quaternion; the matrix remains authoritative for shear.
    const x=[m[0],m[1],m[2]], y=[m[4],m[5],m[6]];
    const unit=v=>{const n=Math.hypot(...v);return v.map(x=>x/n);};
    const u=unit(x), dot=u.reduce((sum,n,k)=>sum+n*y[k],0), v=unit(y.map((n,k)=>n-dot*u[k]));
    const w=[u[1]*v[2]-u[2]*v[1],u[2]*v[0]-u[0]*v[2],u[0]*v[1]-u[1]*v[0]];
    const a=u[0],b=v[0],c=w[0],d=u[1],e=v[1],f=w[1],g=u[2],h=v[2],i=w[2], trace=a+e+i;
    let q;
    if(trace>0){const s=Math.sqrt(trace+1)*2;q=[(h-f)/s,(c-g)/s,(d-b)/s,s/4];}
    else if(a>e && a>i){const s=Math.sqrt(1+a-e-i)*2;q=[s/4,(b+d)/s,(c+g)/s,(h-f)/s];}
    else if(e>i){const s=Math.sqrt(1+e-a-i)*2;q=[(b+d)/s,s/4,(f+h)/s,(c-g)/s];}
    else {const s=Math.sqrt(1+i-a-e)*2;q=[(c+g)/s,(f+h)/s,s/4,(d-b)/s];}
    return q;
  }
  function delta(base,q,p) {
    const m=multiply(rotation(q),base);
    for(let i=0;i<3;i++) m[12+i]=p[i];
    return m;
  }
  function world(objects,overrides=new Map(),locals=new Map()) {
    const byID=new Map(objects.map(o=>[o.id,o])), result=new Map(), depths=new Map(), visiting=new Set();
    function resolve(id,depth=1) {
      if(result.has(id)) return result.get(id);
      if(depth>32) throw new Error('부모 계층은 32단계까지 지원합니다.');
      if(visiting.has(id)) throw new Error('부모 관계에 순환이 있습니다.');
      const o=byID.get(id);
      if(!o) throw new Error('부모 오브젝트를 찾을 수 없습니다.');
      visiting.add(id);
      const parent=o.parentId ? resolve(o.parentId,depth+1) : null;
      const level=o.parentId ? depths.get(o.parentId)+1 : 1;
      if(level>32) throw new Error('부모 계층은 32단계까지 지원합니다.');
      depths.set(id,level);
      let m=overrides.get(id);
      if(!m) { const own=locals.get(id) || local(o);m=parent ? multiply(parent,own) : own; }
      if(!Array.isArray(m) || m.length!==16 || m.some(n=>!Number.isFinite(n) || Math.abs(n)>1e6))
        throw new Error('합성 변환이 허용 범위(1,000,000)를 벗어났습니다.');
      const det=m[0]*(m[5]*m[10]-m[9]*m[6])-m[4]*(m[1]*m[10]-m[9]*m[2])+m[8]*(m[1]*m[6]-m[5]*m[2]);
      if(!Number.isFinite(det) || Math.abs(det)<1e-12) throw new Error('합성 변환이 너무 작아 사용할 수 없습니다.');
      result.set(id,m);visiting.delete(id);
      return m;
    }
    objects.forEach(o=>resolve(o.id));
    return result;
  }
  const api={identity,multiply,quaternion,rotation,local,point,vector,position,inverse,normal,lengths,orientation,delta,world};
  globalThis.VibeTransforms=api;
  if(typeof window!=='undefined') window.VibeTransforms=api;
})();
