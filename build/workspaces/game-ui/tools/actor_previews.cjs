// Bake the content drawer thumbnails from the actual placeable actors.
// Run from any directory with Node.js. The editor embeds the resulting BMP.
const fs = require('node:fs');
const path = require('node:path');
global.window = globalThis;
global.THREE = require('../web/vendor/three.min.js');
require('../web/scene/format.js');
require('../web/render/art.js');
require('../web/runtime/mesh.js');
global.encodeVertices = vertices => vertices;

const kinds = ['tree', 'rock', 'crystal', 'lamp', 'platform', 'hazard', 'gate'];
const width = 80, height = 60, samples = 4;
const bg = [43, 48, 56];
const objects = ['player', ...kinds].map(type => ({
  id: type, type, name: type, scale: 1, x: 0, y: 0, z: 0
}));
const {parts} = VibeMesh.bake({...VibeEngine.starter('grove'), objects});
const w = width * samples, h = height * samples;
const stride = width * kinds.length * 3;
const file = Buffer.alloc(54 + stride * height);
file.write('BM'); file.writeUInt32LE(file.length, 2); file.writeUInt32LE(54, 10);
file.writeUInt32LE(40, 14); file.writeInt32LE(width * kinds.length, 18);
file.writeInt32LE(height, 22); file.writeUInt16LE(1, 26); file.writeUInt16LE(24, 28);
file.writeUInt32LE(stride * height, 34);

for (const [tile, kind] of kinds.entries()) {
  const mesh = parts.find(part => part.id === kind).vertices;
  const pitch = 0.34, yaw = kind === 'gate' ? 0.32 : 0.58;
  const positions = [];
  let left = Infinity, right = -Infinity, bottom = Infinity, top = -Infinity;
  for (let i = 0; i < mesh.length; i += 6) {
    const x = mesh[i], y = mesh[i + 1], z = mesh[i + 2];
    const horizontal = x * Math.cos(yaw) - z * Math.sin(yaw);
    const forward = x * Math.sin(yaw) + z * Math.cos(yaw);
    const vertical = y * Math.cos(pitch) - forward * Math.sin(pitch);
    const depth = forward * Math.cos(pitch) + y * Math.sin(pitch);
    positions.push([horizontal, vertical, depth]);
    left = Math.min(left, horizontal); right = Math.max(right, horizontal);
    bottom = Math.min(bottom, vertical); top = Math.max(top, vertical);
  }
  const scale = Math.min(w * 0.77 / (right - left), h * 0.84 / (top - bottom));
  for (const point of positions) {
    point[0] = (point[0] - (left + right) / 2) * scale + w / 2;
    point[1] = (point[1] - (bottom + top) / 2) * scale + h / 2;
  }
  const pixels = new Uint8Array(w * h * 3);
  const depth = new Float32Array(w * h).fill(-Infinity);
  for (let i = 0; i < w * h; i++) pixels.set(bg, i * 3);
  for (let tri = 0; tri < positions.length; tri += 3) {
    const [a, b, c] = positions.slice(tri, tri + 3);
    const det = (b[1]-c[1])*(a[0]-c[0]) + (c[0]-b[0])*(a[1]-c[1]);
    if (Math.abs(det) < 1e-6) continue;
    const minX = Math.max(0, Math.floor(Math.min(a[0],b[0],c[0])));
    const maxX = Math.min(w-1, Math.ceil(Math.max(a[0],b[0],c[0])));
    const minY = Math.max(0, Math.floor(Math.min(a[1],b[1],c[1])));
    const maxY = Math.min(h-1, Math.ceil(Math.max(a[1],b[1],c[1])));
    for (let y = minY; y <= maxY; y++) for (let x = minX; x <= maxX; x++) {
      const u = ((b[1]-c[1])*(x+.5-c[0]) + (c[0]-b[0])*(y+.5-c[1])) / det;
      const v = ((c[1]-a[1])*(x+.5-c[0]) + (a[0]-c[0])*(y+.5-c[1])) / det;
      const q = 1-u-v;
      if (Math.min(u,v,q) < 0) continue;
      const z = u*a[2]+v*b[2]+q*c[2], offset = x+w*y;
      if (z < depth[offset]) continue;
      depth[offset] = z;
      for (let k = 0; k < 3; k++) {
        const i = tri*6+3+k;
        pixels[offset*3+k] = Math.round(255*(u*mesh[i]+v*mesh[i+6]+q*mesh[i+12]));
      }
    }
  }
  // Screen Y and bitmap scanlines both start at the bottom.
  for (let y = 0; y < height; y++) for (let x = 0; x < width; x++) {
    for (let k = 0; k < 3; k++) {
      let sum = 0;
      for (let dy = 0; dy < samples; dy++) for (let dx = 0; dx < samples; dx++)
        sum += pixels[((y*samples+dy)*w+x*samples+dx)*3+k];
      file[54+y*stride+(tile*width+x)*3+2-k] = Math.round(sum/(samples*samples));
    }
  }
}
fs.writeFileSync(path.join(__dirname, '../native/desktop/assets/actor-previews.bmp'), file);
