/* Builds native GPU triangle buffers in the authoring process. */
(() => {
  'use strict';

  function bake(scene,projectFunctions=[]) {
    scene=globalThis.VibeEngine.validate(scene,projectFunctions);
    const T = globalThis.THREE;
    const {palettes, makeArt, background, terrain, asset} = globalThis.VibeArt;
    const extent = globalThis.VibeEngine.bounds(scene);
    const palette = palettes[scene.theme];
    const art = makeArt(T);
    const parts = [], colliders = [];
    const transforms=globalThis.VibeTransforms.world(scene.objects);
    const light = new T.Vector3(-0.9, 1.75, 0.65).normalize();
    const sunlight = new T.Color(palette.sun);
    const haze = new T.Color(palette.haze);
    const pigment = new T.Color();
    let total = 0;

    // Positions stay relative to the object origin. Its live translation and
    // quaternion are applied by the native renderer when drawing each part.
    function part(id, meshes) {
      const worldMatrix=transforms.get(id);
      const inverse=worldMatrix ? globalThis.VibeTransforms.inverse(worldMatrix) : null;
      const count = meshes.reduce((sum, mesh) => sum + mesh.geometry.attributes.position.count, 0);
      total += count;
      if (total > 600000) throw new Error('한 장면에 삼각형 200,000개까지 표시할 수 있습니다.');
      const values = new Float32Array(count * 6);
      let next = 0;
      for (const mesh of meshes) {
        const geometry = mesh.geometry;
        const {position, normal, color} = geometry.attributes;
        const scale = mesh.scale.x;
        const distant = mesh.userData.distant;
        for (let i = 0; i < position.count; i++) {
          values[next++] = position.getX(i) * scale;
          values[next++] = position.getY(i) * scale;
          values[next++] = position.getZ(i) * scale;
          let nx=normal.getX(i),ny=normal.getY(i),nz=normal.getZ(i);
          if(inverse){
            const x=inverse[0]*nx+inverse[1]*ny+inverse[2]*nz;
            const y=inverse[4]*nx+inverse[5]*ny+inverse[6]*nz;
            const z=inverse[8]*nx+inverse[9]*ny+inverse[10]*nz;
            const size=Math.hypot(x,y,z) || 1;nx=x/size;ny=y/size;nz=z/size;
          }
          const sun = Math.max(0, nx*light.x + ny*light.y + nz*light.z) * 1.05;
          const sky = 0.47 + 0.15*ny;
          pigment.setRGB(color.getX(i)*(sky+sunlight.r*sun),
            color.getY(i)*(sky+sunlight.g*sun), color.getZ(i)*(sky+sunlight.b*sun));
          if (distant) pigment.lerp(haze, 0.40);
          pigment.convertLinearToSRGB();
          values[next++] = Math.min(1, pigment.r);
          values[next++] = Math.min(1, pigment.g);
          values[next++] = Math.min(1, pigment.b);
        }
        geometry.dispose();
      }
      parts.push({id, vertices:globalThis.encodeVertices(values)});
    }

    const outcrops = background(art, palette, extent);
    outcrops.userData.distant = true;
    part('', [outcrops, terrain(art, palette, extent, scene)]);
    const models = new Map((scene.assets || []).map(a => [a.id, a.model]));
    for (const obj of scene.objects) {
      if(obj.type==='entity'&&!obj.components?.render)continue;
      const mesh = asset(art, {...obj,scale:1}, palette, scene.theme, models.get(obj.assetId));
      if (obj.body) {
        mesh.geometry.computeBoundingBox();
        const box = mesh.geometry.boundingBox;
        colliders.push({id:obj.id,
          half:box.getSize(new T.Vector3()).multiplyScalar(obj.scale/2).toArray(),
          offset:box.getCenter(new T.Vector3()).multiplyScalar(obj.scale).toArray()});
      }
      part(obj.id, [mesh]);
    }
    art.dispose();
    return {parts, colliders, extent};
  }

  globalThis.VibeMesh = {bake};
})();
