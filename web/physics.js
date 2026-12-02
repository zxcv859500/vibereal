/* Fixed-step, Y-up rigid body simulation. All public coordinates are world units. */
(() => {
  'use strict';

  const STEP = 1 / 120;
  const MAX_FRAME_TIME = 0.15;

  function islandShape(C, {rx,rz}) {
    const n = 32, points = [], faces = [];
    for (const y of [-0.6,0.6]) {
      for (let i=0; i<n; i++) {
        const angle = i * Math.PI * 2 / n;
        points.push(new C.Vec3(rx * 0.97 * Math.cos(angle), y, rz * 0.97 * Math.sin(angle)));
      }
    }
    const bottom = Array.from({length:n}, (_,i) => i);
    faces.push(bottom, bottom.map(i => 2*n-1-i));
    for (let i=0; i<n; i++) {
      const j = (i+1) % n;
      faces.push([i+n,j+n,j,i]);
    }
    return new C.ConvexPolyhedron(points,faces);
  }

  class World {
    constructor({gravity=9.81, extent=null}={}) {
      const C = window.CANNON;
      if (!C) throw new Error('물리 라이브러리를 불러올 수 없습니다.');
      this.C = C;
      this.raw = new C.World();
      this.raw.gravity.set(0,-gravity,0);
      this.raw.allowSleep = true;
      this.raw.broadphase = new C.SAPBroadphase(this.raw);
      this.raw.solver.iterations = 14;
      this.raw.solver.tolerance = 1e-5;
      this.raw.defaultContactMaterial.contactEquationStiffness = 1e7;
      this.accumulator = 0;
      const ground = new C.Body({mass:0, material:new C.Material({friction:1,restitution:1})});
      if (extent) {
        ground.addShape(islandShape(C,extent));
        ground.position.y = -0.6;
      } else {
        ground.addShape(new C.Plane());
        ground.quaternion.setFromAxisAngle(new C.Vec3(1,0,0),-Math.PI/2);
      }
      this.raw.addBody(ground);
    }

    add({kind,shape,mass,friction,bounce}, center, half, fixedRotation=false) {
      const C = this.C;
      const body = new C.Body({
        mass:kind === 'static' ? 0 : mass,
        position:new C.Vec3(center.x,center.y,center.z),
        material:new C.Material({friction,restitution:bounce}),
        fixedRotation, allowSleep:!fixedRotation,
        linearDamping:0.025, angularDamping:0.08
      });
      const x=Math.max(0.035,half.x), y=Math.max(0.035,half.y), z=Math.max(0.035,half.z);
      body.addShape(shape === 'sphere' ? new C.Sphere(Math.max(x,y,z)) : new C.Box(new C.Vec3(x,y,z)));
      this.raw.addBody(body);
      return body;
    }

    addAffine(spec, center, half, matrix) {
      const body=this.add(spec,center,half);
      this.reshapeAffine(body,spec,half,matrix);
      return body;
    }

    reshapeAffine(body,spec,half,matrix) {
      const C=this.C, H=globalThis.VibeTransforms;
      body.shapes=[];body.shapeOffsets=[];body.shapeOrientations=[];
      // Explicit component dimensions are already positive and validated. The
      // legacy model bounds still need thickness for flat imported triangles.
      const sized=[half.x,half.y,half.z].map(n=>spec.size?n:Math.max(.035,n));
      let shape;
      if(spec.shape==='sphere') {
        // An authored sphere remains a sphere, conservatively enclosing nonuniform/sheared scale.
        const columns=[0,4,8].map(k=>matrix.slice(k,k+3));
        const bound=Math.sqrt(Math.max(...columns.map(a=>columns.reduce((sum,b)=>sum+Math.abs(a.reduce((n,v,k)=>n+v*b[k],0)),0))));
        shape=new C.Sphere(Math.max(...sized)*bound);
      } else {
        const source=new C.Box(new C.Vec3(...sized)).convexPolyhedronRepresentation;
        const vertices=source.vertices.map(p=>new C.Vec3(...H.vector(matrix,p.toArray())));
        shape=new C.ConvexPolyhedron(vertices,source.faces.map(face=>face.slice()));
      }
      body.addShape(shape);body.updateMassProperties();body.updateBoundingRadius();body.aabbNeedsUpdate=true;
      this.raw.broadphase.dirty=true;
    }

    reset(body, center) {
      body.position.set(center.x,center.y,center.z);
      body.quaternion.set(0,0,0,1);
      body.velocity.setZero();
      body.angularVelocity.setZero();
      body.force.setZero();
      body.torque.setZero();
      body.aabbNeedsUpdate = true;
      body.updateInertiaWorld(true);
      body.wakeUp();
    }

    isSupported(body) {
      return this.raw.contacts.some(contact =>
        (contact.bi===body && contact.ni.y < -0.5) ||
        (contact.bj===body && contact.ni.y > 0.5));
    }

    drive(body, vx, vz, dt) {
      // A bounded motor allows heavier obstacles to resist a player pushing them.
      const dx = vx-body.velocity.x, dz = vz-body.velocity.z;
      const delta = Math.min(1, 40*dt/(Math.hypot(dx,dz) || 1));
      body.velocity.x += dx*delta;
      body.velocity.z += dz*delta;
    }

    advance(elapsed, before, after) {
      if (!Number.isFinite(elapsed) || elapsed<=0) return;
      this.accumulator += Math.min(elapsed, MAX_FRAME_TIME);
      while (this.accumulator >= STEP-1e-12) {
        this.accumulator = Math.max(0,this.accumulator-STEP);
        if (before?.(STEP)===false) { this.accumulator=0; break; }
        this.raw.step(STEP);
        after?.(STEP);
      }
    }

    dispose() {
      for (const body of this.raw.bodies.slice()) this.raw.removeBody(body);
      this.accumulator=0;
    }
  }

  window.VibePhysics = {World, fixedStep:STEP};
})();
