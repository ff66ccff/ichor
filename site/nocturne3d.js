// site/nocturne3d.js — Real Three.js WebGL2 PBR 3D Engine for NOCTURNE
// Simulation, physics, traffic, magnetic molten-gold orbs & spline road curvature run 100% inside
// pure-Ichor Wasm32 (`game/nocturne.ichor` -> `site/nocturne.wasm`, 4.3 KB, zero GC).
// Rendering: Real WebGL2 PBR, PMREM nocturnal reflections, ACES Filmic tone mapping,
// UnrealBloomPass, dynamic headlights/taillights/sodium streetlamps, sculpted 3D vehicles & 3D rain.

import * as THREE from 'three';
import { EffectComposer } from './vendor/post/EffectComposer.js';
import { RenderPass } from './vendor/post/RenderPass.js';
import { UnrealBloomPass } from './vendor/post/UnrealBloomPass.js';

const canvas = document.getElementById('nocturne-cv');
if (canvas) {
  initNocturne3D(canvas);
}

function makePanelkaTextures() {
  const cCol = document.createElement('canvas');
  cCol.width = 512; cCol.height = 512;
  const g = cCol.getContext('2d');
  const cEm = document.createElement('canvas');
  cEm.width = 512; cEm.height = 512;
  const ge = cEm.getContext('2d');

  // Weathered Soviet precast concrete slabs
  g.fillStyle = '#25211d';
  g.fillRect(0, 0, 512, 512);
  ge.fillStyle = '#000000';
  ge.fillRect(0, 0, 512, 512);

  // Subtle concrete panel seams & vertical rain streaks
  for (let y = 0; y < 512; y += 64) {
    g.fillStyle = '#171411';
    g.fillRect(0, y, 512, 3);
    g.fillStyle = '#2f2923';
    g.fillRect(0, y + 3, 512, 2);
  }
  for (let x = 0; x < 512; x += 64) {
    g.fillStyle = '#171411';
    g.fillRect(x, 0, 3, 512);
  }
  // Rain grime streaks
  for (let i = 0; i < 140; i++) {
    const sx = (i * 73) % 512;
    g.fillStyle = i % 2 === 0 ? 'rgba(10,8,6,0.22)' : 'rgba(56,50,42,0.12)';
    g.fillRect(sx, 0, 2 + (i % 5), 512);
  }

  // Grid of recessed brutalist windows (sparse warm molten-gold lit interiors)
  let seed = 1337;
  const rand = () => { seed = (seed * 1664525 + 1013904223) & 0x7fffffff; return seed / 0x7fffffff; };
  for (let row = 0; row < 8; row++) {
    for (let col = 0; col < 8; col++) {
      const wx = col * 64 + 12;
      const wy = row * 64 + 14;
      const ww = 40;
      const wh = 34;
      // Balcony concrete ledge
      g.fillStyle = '#14110e';
      g.fillRect(wx - 4, wy + wh, ww + 8, 8);
      const r = rand();
      if (r < 0.16) {
        // Warm molten-gold lit Soviet apartment window
        const warm = r < 0.08 ? '#eab844' : '#c98826';
        g.fillStyle = warm;
        g.fillRect(wx, wy, ww, wh);
        ge.fillStyle = warm;
        ge.fillRect(wx, wy, ww, wh);
        // Dark window mullion cross
        g.fillStyle = '#1a1510';
        g.fillRect(wx + ww * 0.48, wy, 3, wh);
        g.fillRect(wx, wy + wh * 0.35, ww, 2);
        ge.fillStyle = '#000000';
        ge.fillRect(wx + ww * 0.48, wy, 3, wh);
        ge.fillRect(wx, wy + wh * 0.35, ww, 2);
      } else {
        // Dark reflective midnight window pane
        g.fillStyle = '#0e0c0a';
        g.fillRect(wx, wy, ww, wh);
        g.strokeStyle = '#312b24';
        g.lineWidth = 2;
        g.strokeRect(wx, wy, ww, wh);
      }
    }
  }
  const map = new THREE.CanvasTexture(cCol);
  map.colorSpace = THREE.SRGBColorSpace;
  map.wrapS = map.wrapT = THREE.RepeatWrapping;
  const emissiveMap = new THREE.CanvasTexture(cEm);
  emissiveMap.colorSpace = THREE.SRGBColorSpace;
  emissiveMap.wrapS = emissiveMap.wrapT = THREE.RepeatWrapping;
  return { map, emissiveMap };
}

function makeWetRoughnessTexture() {
  const c = document.createElement('canvas');
  c.width = 512; c.height = 512;
  const g = c.getContext('2d');
  // Base wet dark asphalt roughness (~0.36), with glossy mirror puddle patches (~0.06)
  g.fillStyle = '#626262';
  g.fillRect(0, 0, 512, 512);
  let s = 4242;
  const rnd = () => { s = (s * 1664525 + 1013904223) & 0x7fffffff; return s / 0x7fffffff; };
  for (let i = 0; i < 38; i++) {
    const px = rnd() * 512, py = rnd() * 512;
    const rx = 28 + rnd() * 95, ry = 45 + rnd() * 140;
    const gr = g.createRadialGradient(px, py, 4, px, py, Math.max(rx, ry));
    gr.addColorStop(0, '#0e0e0e');
    gr.addColorStop(0.6, '#282828');
    gr.addColorStop(1, 'rgba(98,98,98,0)');
    g.fillStyle = gr;
    g.beginPath();
    g.ellipse(px, py, rx, ry, 0, 0, Math.PI * 2);
    g.fill();
  }
  // Fine asphalt grain variation
  for (let i = 0; i < 4500; i++) {
    const x = rnd() * 512, y = rnd() * 512;
    const v = 50 + Math.floor(rnd() * 75);
    g.fillStyle = `rgb(${v},${v},${v})`;
    g.fillRect(x, y, 2, 2);
  }
  const tex = new THREE.CanvasTexture(c);
  tex.wrapS = tex.wrapT = THREE.RepeatWrapping;
  tex.repeat.set(3, 36);
  return tex;
}

function buildNocturnalEnv(renderer) {
  const pmrem = new THREE.PMREMGenerator(renderer);
  const envScene = new THREE.Scene();
  envScene.background = new THREE.Color(0x0c0a08);

  // Overhead warm sodium-gold highway reflection ribbons (makes wet car clearcoat gleam!)
  const goldStripMat = new THREE.MeshBasicMaterial({ color: 0xf4c462 });
  for (let i = -3; i <= 3; i++) {
    const strip = new THREE.Mesh(new THREE.PlaneGeometry(1.4, 24), goldStripMat);
    strip.position.set(i * 5.2, 9.5, 0);
    strip.rotation.x = Math.PI / 2;
    envScene.add(strip);
  }
  // Archival bone overhead mist sky dome accent
  const skyBand = new THREE.Mesh(
    new THREE.CylinderGeometry(18, 18, 4, 24, 1, true),
    new THREE.MeshBasicMaterial({ color: 0x3b3126, side: THREE.BackSide })
  );
  skyBand.position.y = 3.5;
  envScene.add(skyBand);

  // Low Soviet crimson horizon reflection band
  const redBand = new THREE.Mesh(
    new THREE.CylinderGeometry(17.5, 17.5, 1.2, 24, 1, true),
    new THREE.MeshBasicMaterial({ color: 0x7c1c16, side: THREE.BackSide })
  );
  redBand.position.y = 0.6;
  envScene.add(redBand);

  const rt = pmrem.fromScene(envScene, 0.035);
  pmrem.dispose();
  return rt.texture;
}

function buildWheel() {
  const g = new THREE.Group();
  const tireMat = new THREE.MeshStandardMaterial({ color: 0x11100f, roughness: 0.82, metalness: 0.08 });
  const rimMat = new THREE.MeshPhysicalMaterial({ color: 0x7a746a, metalness: 0.92, roughness: 0.22, clearcoat: 0.6 });
  const hubMat = new THREE.MeshStandardMaterial({ color: 0xc8281e, metalness: 0.5, roughness: 0.3 });

  const tire = new THREE.Mesh(new THREE.CylinderGeometry(0.36, 0.36, 0.28, 24), tireMat);
  tire.rotation.z = Math.PI / 2;
  g.add(tire);

  const rim = new THREE.Mesh(new THREE.CylinderGeometry(0.24, 0.24, 0.29, 18), rimMat);
  rim.rotation.z = Math.PI / 2;
  g.add(rim);

  // 5-spoke metallic alloy bars
  for (let i = 0; i < 5; i++) {
    const spoke = new THREE.Mesh(new THREE.BoxGeometry(0.305, 0.42, 0.045), rimMat);
    spoke.rotation.x = (i * Math.PI) / 5;
    g.add(spoke);
  }
  const cap = new THREE.Mesh(new THREE.CylinderGeometry(0.06, 0.06, 0.31, 12), hubMat);
  cap.rotation.z = Math.PI / 2;
  g.add(cap);
  return g;
}

function buildPlayerCoupe3D() {
  const car = new THREE.Group();

  // Wet obsidian-graphite automotive clearcoat PBR paint
  const paintMat = new THREE.MeshPhysicalMaterial({
    color: 0x131110,
    metalness: 0.82,
    roughness: 0.18,
    clearcoat: 1.0,
    clearcoatRoughness: 0.05,
    envMapIntensity: 2.4,
  });
  const trimMat = new THREE.MeshStandardMaterial({ color: 0x0a0908, metalness: 0.4, roughness: 0.55 });
  const chromeMat = new THREE.MeshStandardMaterial({ color: 0xd6cfc2, metalness: 0.96, roughness: 0.14 });
  const glassMat = new THREE.MeshPhysicalMaterial({
    color: 0x070606,
    metalness: 0.15,
    roughness: 0.04,
    clearcoat: 1.0,
    clearcoatRoughness: 0.02,
    envMapIntensity: 3.0,
  });
  const tailMat = new THREE.MeshStandardMaterial({
    color: 0xff261d,
    emissive: 0xe62219,
    emissiveIntensity: 3.8,
    roughness: 0.15,
  });
  const amberMat = new THREE.MeshStandardMaterial({
    color: 0xf4c254,
    emissive: 0xe8a830,
    emissiveIntensity: 2.6,
    roughness: 0.2,
  });
  const headMat = new THREE.MeshStandardMaterial({
    color: 0xfff0cc,
    emissive: 0xffe2a8,
    emissiveIntensity: 3.6,
    roughness: 0.1,
  });

  // Sculpted 1986 wedge GT profile extruded smoothly along X
  const shape = new THREE.Shape();
  shape.moveTo(-2.30, 0.28); // Rear bottom diffuser
  shape.lineTo(2.26, 0.26);  // Front splitter
  shape.lineTo(2.34, 0.46);  // Low angular nose
  shape.lineTo(2.20, 0.68);  // Hood leading edge
  shape.lineTo(0.88, 0.80);  // Base of raked windshield
  shape.lineTo(0.18, 1.24);  // Roof front
  shape.lineTo(-0.88, 1.24); // Roof rear
  shape.lineTo(-1.82, 0.86); // Fastback rear glass slope
  shape.lineTo(-2.28, 0.84); // Rear deck & ducktail
  shape.lineTo(-2.36, 0.52); // Rear taillight fascia
  shape.closePath();

  const bodyGeo = new THREE.ExtrudeGeometry(shape, {
    depth: 1.88,
    bevelEnabled: true,
    bevelThickness: 0.11,
    bevelSize: 0.08,
    bevelSegments: 4,
  });
  bodyGeo.translate(0, 0, -0.94);
  bodyGeo.rotateY(Math.PI / 2); // Align nose toward -Z, rear toward +Z!
  const bodyMesh = new THREE.Mesh(bodyGeo, paintMat);
  car.add(bodyMesh);

  // Muscular flared rear fenders & side skirts
  for (const s of [-1, 1]) {
    const fender = new THREE.Mesh(new THREE.BoxGeometry(0.18, 0.42, 1.55), paintMat);
    fender.position.set(s * 0.99, 0.54, 1.18);
    car.add(fender);

    const fFender = new THREE.Mesh(new THREE.BoxGeometry(0.14, 0.38, 1.35), paintMat);
    fFender.position.set(s * 0.97, 0.50, -1.28);
    car.add(fFender);

    const skirt = new THREE.Mesh(new THREE.BoxGeometry(0.12, 0.14, 2.35), trimMat);
    skirt.position.set(s * 0.99, 0.28, 0.0);
    car.add(skirt);

    // Sculpted side mirror
    const mirror = new THREE.Mesh(new THREE.BoxGeometry(0.22, 0.11, 0.14), paintMat);
    mirror.position.set(s * 1.06, 0.88, -0.58);
    car.add(mirror);
  }

  // Raked smoked rear fastback glass + front windshield + side windows
  const rearGlass = new THREE.Mesh(new THREE.BoxGeometry(1.52, 0.05, 1.04), glassMat);
  rearGlass.position.set(0, 1.09, 1.34);
  rearGlass.rotation.x = 0.38;
  car.add(rearGlass);

  const frontGlass = new THREE.Mesh(new THREE.BoxGeometry(1.50, 0.05, 0.92), glassMat);
  frontGlass.position.set(0, 1.06, -0.56);
  frontGlass.rotation.x = -0.54;
  car.add(frontGlass);

  for (const s of [-1, 1]) {
    const sideWin = new THREE.Mesh(new THREE.BoxGeometry(0.05, 0.34, 1.32), glassMat);
    sideWin.position.set(s * 0.86, 1.04, 0.28);
    sideWin.rotation.z = s * 0.24;
    car.add(sideWin);
  }

  // Wide low-profile rear wing / spoiler
  const wing = new THREE.Mesh(new THREE.BoxGeometry(1.94, 0.06, 0.26), paintMat);
  wing.position.set(0, 0.96, 2.18);
  wing.rotation.x = 0.08;
  car.add(wing);
  for (const s of [-0.72, 0.72]) {
    const strut = new THREE.Mesh(new THREE.BoxGeometry(0.06, 0.12, 0.18), trimMat);
    strut.position.set(s, 0.89, 2.16);
    car.add(strut);
  }

  // Recessed rear fascia housing + blazing 1980s twin horizontal crimson taillight clusters
  const fascia = new THREE.Mesh(new THREE.BoxGeometry(1.92, 0.28, 0.08), trimMat);
  fascia.position.set(0, 0.66, 2.34);
  car.add(fascia);

  const tailLights = [];
  for (const s of [-1, 1]) {
    const tl = new THREE.Mesh(new THREE.BoxGeometry(0.62, 0.14, 0.06), tailMat);
    tl.position.set(s * 0.59, 0.67, 2.37);
    car.add(tl);
    tailLights.push(tl);

    const ind = new THREE.Mesh(new THREE.BoxGeometry(0.18, 0.045, 0.07), amberMat);
    ind.position.set(s * 0.44, 0.60, 2.375);
    car.add(ind);

    // Front headlights
    const hl = new THREE.Mesh(new THREE.BoxGeometry(0.42, 0.11, 0.06), headMat);
    hl.position.set(s * 0.62, 0.56, -2.34);
    car.add(hl);
  }

  // Rear diffuser + twin chrome exhaust tips
  const diff = new THREE.Mesh(new THREE.BoxGeometry(1.66, 0.16, 0.14), trimMat);
  diff.position.set(0, 0.30, 2.31);
  car.add(diff);
  for (const x of [-0.58, -0.42]) {
    const pipe = new THREE.Mesh(new THREE.CylinderGeometry(0.048, 0.048, 0.22, 14), chromeMat);
    pipe.rotation.x = Math.PI / 2;
    pipe.position.set(x, 0.26, 2.38);
    car.add(pipe);
  }

  // 4 real rotating 3D wheels
  const wheels = [];
  const frontPivots = [];
  const wheelCoords = [
    [-0.96, 0.36, -1.36, true],
    [0.96, 0.36, -1.36, true],
    [-1.00, 0.36, 1.32, false],
    [1.00, 0.36, 1.32, false],
  ];
  for (const [wx, wy, wz, isFront] of wheelCoords) {
    const pivot = new THREE.Group();
    pivot.position.set(wx, wy, wz);
    const w = buildWheel();
    pivot.add(w);
    car.add(pivot);
    wheels.push(w);
    if (isFront) frontPivots.push(pivot);
  }

  // Downward-aimed Crimson Taillight SpotLight illuminating ONLY the wet 3D road behind coupe (zero trunk specular dot!)
  const tailGlow = new THREE.SpotLight(0xe5281e, 18, 16, 1.05, 0.85, 1.5);
  tailGlow.position.set(0, 0.56, 2.52);
  tailGlow.target.position.set(0, 0, 6.2);
  car.add(tailGlow, tailGlow.target);

  // Real dynamic Warm Molten-Gold Headlight SpotLights illuminating wet 3D highway ahead
  const headSpotL = new THREE.SpotLight(0xffe0a4, 46, 85, 0.56, 0.72, 1.3);
  headSpotL.position.set(-0.62, 0.62, -2.25);
  headSpotL.target.position.set(-1.4, 0.0, -34);
  car.add(headSpotL, headSpotL.target);

  const headSpotR = new THREE.SpotLight(0xffe0a4, 46, 85, 0.56, 0.72, 1.3);
  headSpotR.position.set(0.62, 0.62, -2.25);
  headSpotR.target.position.set(1.4, 0.0, -34);
  car.add(headSpotR, headSpotR.target);

  // Sculpted 1986 fastback rear louvers over smoked glass for authentic GT silhouette
  for (let i = 0; i < 4; i++) {
    const slat = new THREE.Mesh(new THREE.BoxGeometry(1.48, 0.025, 0.14), trimMat);
    slat.position.set(0, 1.19 - i * 0.075, 1.02 + i * 0.21);
    slat.rotation.x = 0.26;
    car.add(slat);
  }

  return { group: car, wheels, frontPivots, tailMat, tailGlow };
}

function buildTrafficSedan3D() {
  const car = new THREE.Group();
  const paintMat = new THREE.MeshPhysicalMaterial({
    color: 0x262320,
    metalness: 0.62,
    roughness: 0.26,
    clearcoat: 0.9,
    clearcoatRoughness: 0.09,
    envMapIntensity: 1.8,
  });
  const glassMat = new THREE.MeshPhysicalMaterial({
    color: 0x0a0908, metalness: 0.1, roughness: 0.06, clearcoat: 1.0, envMapIntensity: 2.4,
  });
  const tailMat = new THREE.MeshStandardMaterial({
    color: 0xff281e, emissive: 0xdc2219, emissiveIntensity: 3.4, roughness: 0.2,
  });

  // Classic boxy 1984 Soviet/European sedan silhouette
  const lower = new THREE.Mesh(new THREE.BoxGeometry(1.92, 0.56, 4.45), paintMat);
  lower.position.y = 0.56;
  car.add(lower);

  const cabin = new THREE.Mesh(new THREE.BoxGeometry(1.66, 0.52, 2.25), paintMat);
  cabin.position.set(0, 1.06, 0.12);
  car.add(cabin);

  const rGlass = new THREE.Mesh(new THREE.BoxGeometry(1.52, 0.40, 0.08), glassMat);
  rGlass.position.set(0, 1.06, 1.24);
  rGlass.rotation.x = 0.22;
  car.add(rGlass);

  for (const s of [-0.66, 0.66]) {
    const tl = new THREE.Mesh(new THREE.BoxGeometry(0.46, 0.15, 0.06), tailMat);
    tl.position.set(s, 0.64, 2.24);
    car.add(tl);
  }
  const wheels = [];
  for (const [wx, wz] of [[-0.90, -1.32], [0.90, -1.32], [-0.90, 1.32], [0.90, 1.32]]) {
    const w = buildWheel();
    w.position.set(wx, 0.35, wz);
    car.add(w);
    wheels.push(w);
  }
  const glow = new THREE.SpotLight(0xe0281e, 14, 14, 1.0, 0.85, 1.5);
  glow.position.set(0, 0.52, 2.40);
  glow.target.position.set(0, 0, 5.8);
  car.add(glow, glow.target);

  return { group: car, wheels };
}

function initNocturne3D(cv) {
  const renderer = new THREE.WebGLRenderer({ canvas: cv, antialias: true, powerPreference: 'high-performance' });
  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
  renderer.setSize(cv.clientWidth || 1280, cv.clientHeight || 720, false);
  renderer.toneMapping = THREE.ACESFilmicToneMapping;
  renderer.toneMappingExposure = 1.22;
  renderer.outputColorSpace = THREE.SRGBColorSpace;

  const scene = new THREE.Scene();
  scene.background = new THREE.Color(0x0b0907);
  scene.fog = new THREE.FogExp2(0x120d09, 0.0072);
  scene.environment = buildNocturnalEnv(renderer);

  const camera = new THREE.PerspectiveCamera(58, (cv.clientWidth || 1280) / (cv.clientHeight || 720), 0.2, 360);
  camera.position.set(0, 2.15, 6.2);

  // Real Post-Processing Composer + Cinematic UnrealBloomPass!
  const composer = new EffectComposer(renderer);
  composer.addPass(new RenderPass(scene, camera));
  const bloomPass = new UnrealBloomPass(
    new THREE.Vector2(cv.clientWidth || 1280, cv.clientHeight || 720),
    0.46, 0.48, 0.58
  );
  composer.addPass(bloomPass);

  // Ambient + Moonlit Bone Hemisphere Light
  scene.add(new THREE.HemisphereLight(0x635544, 0x16120e, 0.65));
  const rimDir = new THREE.DirectionalLight(0xeab844, 0.55);
  rimDir.position.set(-18, 24, -40);
  scene.add(rimDir);

  // Distant 3D Panoramic Soviet Brutalist Midnight Skyline Cylinder
  const texLoader = new THREE.TextureLoader();
  const skyTex = texLoader.load('assets/nocturne_sky.webp');
  skyTex.colorSpace = THREE.SRGBColorSpace;
  skyTex.wrapS = THREE.RepeatWrapping;
  skyTex.repeat.set(3, 1);
  const skyDome = new THREE.Mesh(
    new THREE.CylinderGeometry(240, 240, 125, 48, 1, true),
    new THREE.MeshBasicMaterial({ map: skyTex, side: THREE.BackSide, fog: false })
  );
  skyDome.position.set(0, 44, -20);
  scene.add(skyDome);

  // Real 3D Curved Wet-Asphalt Boulevard (Dynamically bent along Ichor's `curve` spline!)
  const ROAD_W = 16.4;
  const ROAD_LEN = 220;
  const ROAD_SEGS = 64;
  const roadGeo = new THREE.PlaneGeometry(ROAD_W, ROAD_LEN, 4, ROAD_SEGS);
  roadGeo.rotateX(-Math.PI / 2);
  roadGeo.translate(0, 0, -ROAD_LEN * 0.44);
  const roadBaseX = new Float32Array(roadGeo.attributes.position.count);
  const roadBaseZ = new Float32Array(roadGeo.attributes.position.count);
  for (let i = 0; i < roadGeo.attributes.position.count; i++) {
    roadBaseX[i] = roadGeo.attributes.position.getX(i);
    roadBaseZ[i] = roadGeo.attributes.position.getZ(i);
  }

  const asphTex = texLoader.load('assets/asphalt_tex.webp');
  asphTex.colorSpace = THREE.SRGBColorSpace;
  asphTex.wrapS = asphTex.wrapT = THREE.RepeatWrapping;
  asphTex.repeat.set(3, 36);
  const roughTex = makeWetRoughnessTexture();

  const roadMat = new THREE.MeshPhysicalMaterial({
    map: asphTex,
    roughnessMap: roughTex,
    roughness: 0.72,
    metalness: 0.18,
    clearcoat: 0.55,
    clearcoatRoughness: 0.32,
    envMapIntensity: 1.4,
  });
  const roadMesh = new THREE.Mesh(roadGeo, roadMat);
  scene.add(roadMesh);

  // Infinite dark wet concrete verge ground plane
  const ground = new THREE.Mesh(
    new THREE.PlaneGeometry(520, 520),
    new THREE.MeshStandardMaterial({ color: 0x0a0807, roughness: 0.88, metalness: 0.05 })
  );
  ground.rotation.x = -Math.PI / 2;
  ground.position.y = -0.06;
  scene.add(ground);

  // Dashed archival-bone 3D lane lines + concrete curb blocks + red roadside reflectors
  const laneMarkMat = new THREE.MeshBasicMaterial({ color: 0x8f8576 });
  const curbMat = new THREE.MeshStandardMaterial({ color: 0x3b342c, roughness: 0.85 });
  const refMat = new THREE.MeshStandardMaterial({ color: 0xc8281e, emissive: 0xc8281e, emissiveIntensity: 2.2 });
  const laneStrips = [];
  const curbBlocks = [];
  for (let i = 0; i < 36; i++) {
    for (const lx of [-2.75, 2.75]) {
      const m = new THREE.Mesh(new THREE.BoxGeometry(0.14, 0.02, 2.6), laneMarkMat);
      scene.add(m);
      laneStrips.push({ mesh: m, lx, idx: i });
    }
    for (const side of [-1, 1]) {
      const cg = new THREE.Group();
      const cb = new THREE.Mesh(new THREE.BoxGeometry(0.45, 0.22, 5.2), curbMat);
      cb.position.y = 0.11;
      cg.add(cb);
      if (i % 2 === 0) {
        const post = new THREE.Mesh(new THREE.BoxGeometry(0.12, 0.72, 0.12), curbMat);
        post.position.set(side * 0.25, 0.36, 0);
        cg.add(post);
        const cap = new THREE.Mesh(new THREE.BoxGeometry(0.14, 0.12, 0.14), refMat);
        cap.position.set(side * 0.25, 0.62, 0);
        cg.add(cap);
      }
      scene.add(cg);
      curbBlocks.push({ mesh: cg, side, idx: i });
    }
  }

  // Real 3D Soviet Brutalist Panelka Towers + Concrete Highway Arch Overpasses + Sodium Streetlamps
  const { map: bldgMap, emissiveMap: bldgEm } = makePanelkaTextures();
  const bldgMat = new THREE.MeshStandardMaterial({
    map: bldgMap,
    emissive: 0xffffff,
    emissiveMap: bldgEm,
    emissiveIntensity: 1.5,
    roughness: 0.84,
    metalness: 0.08,
  });
  const concreteMat = new THREE.MeshStandardMaterial({ color: 0x24201c, roughness: 0.88, metalness: 0.06 });
  const poleMat = new THREE.MeshStandardMaterial({ color: 0x35302a, metalness: 0.7, roughness: 0.35 });
  const lampBulbMat = new THREE.MeshStandardMaterial({ color: 0xffe6a6, emissive: 0xeab844, emissiveIntensity: 4.5 });
  const beaconMat = new THREE.MeshStandardMaterial({ color: 0xff2b20, emissive: 0xe6241b, emissiveIntensity: 4.6 });

  const envProps = [];
  const movingLampLights = [];
  for (let i = 0; i < 4; i++) {
    const pl = new THREE.PointLight(0xe8a836, 13, 30, 1.7);
    scene.add(pl);
    movingLampLights.push(pl);
  }

  for (let i = 0; i < 16; i++) {
    const side = (i % 2 === 0) ? -1 : 1;
    const isArch = (i % 6 === 3);
    const g = new THREE.Group();
    let lampLocal = null;

    if (isArch) {
      // Monumental Soviet Concrete Brutalist Overpass Portal you physically drive underneath!
      for (const ps of [-1, 1]) {
        const pillar = new THREE.Mesh(new THREE.BoxGeometry(1.6, 8.6, 2.2), concreteMat);
        pillar.position.set(ps * 9.8, 4.3, 0);
        g.add(pillar);
      }
      const beam = new THREE.Mesh(new THREE.BoxGeometry(21.4, 1.5, 2.6), concreteMat);
      beam.position.set(0, 8.8, 0);
      g.add(beam);
      // Warm sodium soffit light strip under overpass
      const strip = new THREE.Mesh(new THREE.BoxGeometry(12.0, 0.14, 0.36), lampBulbMat);
      strip.position.set(0, 7.98, 0);
      g.add(strip);
      lampLocal = new THREE.Vector3(0, 7.6, 0);
    } else {
      // Sculpted Multi-Story Brutalist Concrete Tower
      const bw = 12 + (i % 3) * 4;
      const bh = 18 + (i % 4) * 7;
      const bd = 12 + (i % 2) * 4;
      const tower = new THREE.Mesh(new THREE.BoxGeometry(bw, bh, bd), bldgMat);
      tower.position.set(side * (15.5 + bw * 0.5), bh * 0.5, 0);
      g.add(tower);
      // Red rooftop aviation warning beacon
      const beacon = new THREE.Mesh(new THREE.SphereGeometry(0.26, 10, 10), beaconMat);
      beacon.position.set(side * (15.5 + bw * 0.35), bh + 0.45, 0);
      g.add(beacon);

      // Curved Soviet Steel Sodium Streetlamp overhanging the wet road!
      const pole = new THREE.Mesh(new THREE.CylinderGeometry(0.08, 0.12, 8.2, 8), poleMat);
      pole.position.set(side * 8.9, 4.1, 0);
      g.add(pole);
      const arm = new THREE.Mesh(new THREE.BoxGeometry(2.6, 0.10, 0.10), poleMat);
      arm.position.set(side * 7.7, 8.15, 0);
      g.add(arm);
      const head = new THREE.Mesh(new THREE.BoxGeometry(0.75, 0.14, 0.32), lampBulbMat);
      head.position.set(side * 6.5, 8.05, 0);
      g.add(head);
      lampLocal = new THREE.Vector3(side * 6.5, 7.8, 0);
    }
    scene.add(g);
    envProps.push({ group: g, isArch, side, lampLocal });
  }

  // Player 3D Coupe + 3 Sparse Photorealistic-PBR 3D Traffic Sedans
  const player = buildPlayerCoupe3D();
  scene.add(player.group);

  const trafficPool = [];
  for (let i = 0; i < 10; i++) {
    const t = buildTrafficSedan3D();
    t.group.visible = false;
    scene.add(t.group);
    trafficPool.push(t);
  }

  // 10 Luminous 3D Molten-Gold Liquid Ichor Spheres with Counter-Rotating Constructivist Rings
  const orbGoldMat = new THREE.MeshPhysicalMaterial({
    color: 0xffd268, emissive: 0xe09f24, emissiveIntensity: 2.6, metalness: 0.9, roughness: 0.08, clearcoat: 1.0,
  });
  const orbRareMat = new THREE.MeshPhysicalMaterial({
    color: 0xff5a45, emissive: 0xdc261c, emissiveIntensity: 3.0, metalness: 0.85, roughness: 0.1, clearcoat: 1.0,
  });
  const ringGoldMat = new THREE.MeshStandardMaterial({
    color: 0xe8dfce, emissive: 0xd49f2a, emissiveIntensity: 1.4, metalness: 0.9, roughness: 0.2,
  });
  const orbPool = [];
  for (let i = 0; i < 12; i++) {
    const og = new THREE.Group();
    const core = new THREE.Mesh(new THREE.IcosahedronGeometry(0.32, 3), orbGoldMat);
    const ring = new THREE.Mesh(new THREE.TorusGeometry(0.52, 0.026, 10, 32), ringGoldMat);
    og.add(core, ring);
    og.visible = false;
    scene.add(og);
    orbPool.push({ group: og, core, ring });
  }

  // Real 3D Volumetric Falling Rain (750 real 3D line streaks in world space!)
  const RAIN_N = 750;
  const rainPos = new Float32Array(RAIN_N * 6);
  const rainMeta = [];
  for (let i = 0; i < RAIN_N; i++) {
    const rx = (Math.random() - 0.5) * 34;
    const ry = Math.random() * 16;
    const rz = 8 - Math.random() * 68;
    rainMeta.push({ x: rx, y: ry, z: rz, vy: 0.42 + Math.random() * 0.28 });
  }
  const rainGeo = new THREE.BufferGeometry();
  rainGeo.setAttribute('position', new THREE.BufferAttribute(rainPos, 3));
  const rainLines = new THREE.LineSegments(
    rainGeo,
    new THREE.LineBasicMaterial({ color: 0xe8dfce, transparent: true, opacity: 0.24 })
  );
  scene.add(rainLines);

  // Subtle Audio Engine (Soft Midnight Rain + Warm Idle + Golden Chime)
  let nExp = null, nMem = null, nSteer = 0, nStarted = false, nAudio = null, nMuted = true;
  let camMode = 0; // 0: Cinema Chase, 1: Low Bumper, 2: Hero 3/4 Angle
  const keys = {};

  function initAudio() {
    if (nAudio) return;
    const AC = window.AudioContext || window.webkitAudioContext;
    if (!AC) return;
    const ac = new AC();
    const buf = ac.createBuffer(1, ac.sampleRate * 2, ac.sampleRate);
    const d = buf.getChannelData(0);
    for (let i = 0; i < d.length; i++) d[i] = (Math.random() * 2 - 1) * 0.16;
    const src = ac.createBufferSource(); src.buffer = buf; src.loop = true;
    const flt = ac.createBiquadFilter(); flt.type = 'bandpass'; flt.frequency.value = 920; flt.Q.value = 0.55;
    const rg = ac.createGain(); rg.gain.value = 0.14;
    src.connect(flt); flt.connect(rg); rg.connect(ac.destination); src.start();
    const osc = ac.createOscillator(); osc.type = 'sawtooth'; osc.frequency.value = 42;
    const lpf = ac.createBiquadFilter(); lpf.type = 'lowpass'; lpf.frequency.value = 115;
    const eg = ac.createGain(); eg.gain.value = 0.05;
    osc.connect(lpf); lpf.connect(eg); eg.connect(ac.destination); osc.start();
    nAudio = { ac, osc, rg, eg };
  }
  function playSfx(bits) {
    if (nMuted || !nAudio || bits === 0) return;
    const ac = nAudio.ac, now = ac.currentTime;
    if (bits & 1) {
      const o = ac.createOscillator(), g = ac.createGain();
      o.type = 'sine'; o.frequency.setValueAtTime(523.25, now); o.frequency.exponentialRampToValueAtTime(783.99, now + 0.16);
      g.gain.setValueAtTime(0.085, now); g.gain.exponentialRampToValueAtTime(0.001, now + 0.36);
      o.connect(g); g.connect(ac.destination); o.start(); o.stop(now + 0.38);
    }
    if (bits & 2) {
      const o = ac.createOscillator(), g = ac.createGain();
      o.type = 'triangle'; o.frequency.setValueAtTime(293.66, now); o.frequency.exponentialRampToValueAtTime(440.0, now + 0.14);
      g.gain.setValueAtTime(0.055, now); g.gain.exponentialRampToValueAtTime(0.001, now + 0.22);
      o.connect(g); g.connect(ac.destination); o.start(); o.stop(now + 0.24);
    }
  }

  window.toggleGameAudio = function () {
    if (!nAudio) initAudio();
    nMuted = !nMuted;
    if (nAudio) {
      if (!nMuted && nAudio.ac.state === 'suspended') nAudio.ac.resume();
      nAudio.rg.gain.value = nMuted ? 0 : 0.14;
      nAudio.eg.gain.value = nMuted ? 0 : 0.05;
    }
    const el = document.getElementById('g-snd');
    if (el) el.textContent = nMuted ? 'SOUND: OFF' : 'SOUND: ON';
  };

  window.cycleCamera = function () {
    camMode = (camMode + 1) % 3;
    const names = ['CAM: CHASE 3D', 'CAM: LOW 35MM', 'CAM: HERO 3/4'];
    const el = document.getElementById('g-cam');
    if (el) el.textContent = names[camMode];
  };

  window.startNocturne = function () {
    if (!nExp) return;
    nStarted = true;
    nExp.game_init(BigInt((Date.now() & 0x7fffffff) || 42), 0n);
    const ov = document.getElementById('g-ov');
    if (ov) ov.classList.add('hidden');
  };

  window.addEventListener('keydown', e => {
    if (['ArrowLeft', 'ArrowRight', 'Space'].includes(e.code) && nStarted) e.preventDefault();
    keys[e.code] = true;
    if (e.code === 'KeyC') window.cycleCamera();
    if (!nStarted && (e.code === 'ArrowLeft' || e.code === 'ArrowRight' || e.code === 'KeyA' || e.code === 'KeyD')) {
      window.startNocturne();
    }
  });
  window.addEventListener('keyup', e => { keys[e.code] = false; });
  cv.addEventListener('pointerdown', e => {
    if (!nStarted) { window.startNocturne(); return; }
    const r = cv.getBoundingClientRect();
    nSteer = (e.clientX - r.left) < r.width / 2 ? -1 : 1;
  });
  window.addEventListener('pointerup', () => { nSteer = 0; });

  window.addEventListener('resize', () => {
    const w = cv.clientWidth || 1280, h = cv.clientHeight || 720;
    camera.aspect = w / h;
    camera.updateProjectionMatrix();
    renderer.setSize(w, h, false);
    composer.setSize(w, h);
  });

  // Coordinate mapping from Pure-Ichor Wasm32 fixed-point space to real 3D meters!
  // Ichor worldX in [-800..800] -> [-6.4m..+6.4m]; Ichor z in [0..10000] -> [0m..-180m]
  const bendX = (zMeters, curveVal) => {
    const zn = Math.max(0, -zMeters / 180);
    return curveVal * 0.085 * zn * zn;
  };

  function animate() {
    requestAnimationFrame(animate);
    if (!nExp) return;

    let st = nSteer;
    if (keys.ArrowLeft || keys.KeyA) st = -1;
    else if (keys.ArrowRight || keys.KeyD) st = 1;
    const bst = (keys.Space || keys.ShiftLeft) ? 1 : 0;

    const t0 = performance.now();
    nExp.game_tick(BigInt(st), BigInt(bst));
    const tickMs = performance.now() - t0;

    const m = nMem;
    const px = Number(m[1]), pvx = Number(m[2]), drift = Number(m[3]), spd = Number(m[4]);
    const boost = Number(m[5]), boosting = Number(m[6]), score = Number(m[7]), best = Number(m[8]);
    const combo = Number(m[9]), dist = Number(m[11]), curve = Number(m[12]);
    const shake = Number(m[15]), tick = Number(m[17]), ichorCnt = Number(m[19]), sfx = Number(m[21]);

    playSfx(sfx);
    if (nAudio && !nMuted) nAudio.osc.frequency.value = 38 + spd * 0.14;

    // 1. Dynamically curve 3D wet asphalt mesh along Ichor's spline & scroll wet textures!
    const posAttr = roadGeo.attributes.position;
    for (let i = 0; i < posAttr.count; i++) {
      const bz = roadBaseZ[i];
      posAttr.setX(i, roadBaseX[i] + bendX(bz, curve));
    }
    posAttr.needsUpdate = true;
    const scrollV = (dist * 0.052) % 1;
    asphTex.offset.y = scrollV;
    roughTex.offset.y = scrollV;
    skyDome.rotation.y = -curve * 0.00075 - px * 0.00008;

    // 2. Scroll 3D lane lines & concrete curbs smoothly along curved 3D road
    const zShift = (dist * 0.36) % 6.0;
    for (const ls of laneStrips) {
      const zm = 10 - ls.idx * 6.0 + zShift;
      ls.mesh.position.set(ls.lx + bendX(zm, curve), 0.02, zm);
      ls.mesh.rotation.y = -Math.atan2(bendX(zm - 2, curve) - bendX(zm, curve), 2);
    }
    for (const cb of curbBlocks) {
      const zm = 10 - cb.idx * 6.0 + zShift;
      cb.mesh.position.set(cb.side * (ROAD_W * 0.5 + 0.25) + bendX(zm, curve), 0, zm);
    }

    // 3. Position 3D Brutalist Towers, Overpasses & Sweep Dynamic Sodium Pool Lights!
    const nearLamps = [];
    for (let i = 0; i < 16; i++) {
      const o = 320 + i * 6;
      const pz = Number(m[o + 1]);
      const zm = -pz * 0.018 + 6;
      const p = envProps[i];
      p.group.position.set(bendX(zm, curve), 0, zm);
      p.group.rotation.y = -Math.atan2(bendX(zm - 4, curve) - bendX(zm, curve), 4);
      if (p.lampLocal && zm > -62 && zm < 16) {
        nearLamps.push({ z: Math.abs(zm + 8), wx: p.group.position.x + p.lampLocal.x, wy: p.lampLocal.y, wz: zm });
      }
    }
    nearLamps.sort((a, b) => a.z - b.z);
    for (let i = 0; i < movingLampLights.length; i++) {
      if (i < nearLamps.length) {
        movingLampLights[i].position.set(nearLamps[i].wx, nearLamps[i].wy, nearLamps[i].wz);
        movingLampLights[i].intensity = 13;
      } else {
        movingLampLights[i].intensity = 0;
      }
    }

    // 4. Position 3D Molten-Gold Liquid Ichor Orbs
    for (let i = 0; i < 10; i++) {
      const o = 192 + i * 6;
      const active = Number(m[o]) === 1;
      const op = orbPool[i];
      if (!active) { op.group.visible = false; continue; }
      const ox = Number(m[o + 1]), oz = Number(m[o + 2]), ph = Number(m[o + 3]), rare = Number(m[o + 4]);
      const zm = -oz * 0.018;
      op.group.visible = (zm < 6 && zm > -175);
      op.group.position.set(ox * 0.008 + bendX(zm, curve), 0.95 + Math.sin(ph * 0.03) * 0.22, zm);
      op.core.material = rare ? orbRareMat : orbGoldMat;
      op.ring.rotation.x = tick * 0.03 + i;
      op.ring.rotation.y = tick * 0.045;
    }

    // 5. Position Sparse 3D Traffic Sedans + Spin Wheels
    for (let i = 0; i < 10; i++) {
      const o = 64 + i * 8;
      const active = Number(m[o]) === 1;
      const tp = trafficPool[i];
      if (!active) { tp.group.visible = false; continue; }
      const cx = Number(m[o + 1]), cz = Number(m[o + 2]);
      const zm = -cz * 0.018;
      tp.group.visible = (zm < 10 && zm > -175);
      tp.group.position.set(cx * 0.008 + bendX(zm, curve), 0, zm);
      tp.group.rotation.y = -Math.atan2(bendX(zm - 4, curve) - bendX(zm, curve), 4);
      for (const w of tp.wheels) w.rotation.x -= 0.14;
    }

    // 6. Animate Player 3D Coupe (Real 3D Yaw, Suspension Roll, Pitch, Spinning & Steering Wheels!)
    const playerX = px * 0.008;
    player.group.position.set(playerX, Math.sin(tick * 0.3) * 0.012, 0);
    player.group.rotation.y = -drift * 0.0012;
    player.group.rotation.z = pvx * 0.0011;
    player.group.rotation.x = boosting ? 0.022 : 0;
    for (const w of player.wheels) w.rotation.x -= spd * 0.0024;
    for (const fp of player.frontPivots) fp.rotation.y = -pvx * 0.008;

    // Taillights blaze molten gold in Overdrive, Soviet crimson in Midnight Cruise!
    if (boosting) {
      player.tailMat.color.setHex(0xffd266);
      player.tailMat.emissive.setHex(0xeab844);
      player.tailMat.emissiveIntensity = 4.2;
      player.tailGlow.color.setHex(0xeab844);
      player.tailGlow.intensity = 24;
    } else {
      player.tailMat.color.setHex(0xff261d);
      player.tailMat.emissive.setHex(0xe62219);
      player.tailMat.emissiveIntensity = 3.4;
      player.tailGlow.color.setHex(0xe5281e);
      player.tailGlow.intensity = 18;
    }

    // 7. Real 3D Camera Modes with Smooth Spring Tracking & Dynamic Overdrive FOV!
    const sh = shake > 10 ? (Math.random() - 0.5) * shake * 0.00045 : 0;
    let tgtCamX, tgtCamY, tgtCamZ, lookX, lookY, lookZ;
    if (camMode === 0) {
      tgtCamX = playerX * 0.84 + sh;
      tgtCamY = 2.08 + sh * 0.5;
      tgtCamZ = boosting ? 6.45 : 5.85;
      lookX = playerX * 0.65 + bendX(-26, curve) * 0.5;
      lookY = 1.02;
      lookZ = -22;
    } else if (camMode === 1) {
      tgtCamX = playerX + sh;
      tgtCamY = 1.18;
      tgtCamZ = -0.35;
      lookX = playerX + bendX(-34, curve) * 0.65;
      lookY = 1.08;
      lookZ = -34;
    } else {
      // Dramatic 3/4 cinema side-chase angle showcasing the sculpted 3D coupe!
      tgtCamX = playerX + 3.25;
      tgtCamY = 1.72;
      tgtCamZ = 4.55;
      lookX = playerX - 0.4;
      lookY = 0.85;
      lookZ = -4.0;
    }
    camera.position.x += (tgtCamX - camera.position.x) * 0.12;
    camera.position.y += (tgtCamY - camera.position.y) * 0.12;
    camera.position.z += (tgtCamZ - camera.position.z) * 0.12;
    camera.lookAt(lookX, lookY, lookZ);
    camera.rotation.z += -pvx * 0.00055;
    const tgtFov = boosting ? 67 : (camMode === 1 ? 66 : 58);
    if (Math.abs(camera.fov - tgtFov) > 0.05) {
      camera.fov += (tgtFov - camera.fov) * 0.08;
      camera.updateProjectionMatrix();
    }

    // 8. Real 3D Rain Streaks Streaming Through Headlights & Streetlamps
    const rArr = rainGeo.attributes.position.array;
    const vz = spd * 0.0065;
    for (let i = 0; i < RAIN_N; i++) {
      const rm = rainMeta[i];
      rm.y -= rm.vy;
      rm.z += vz;
      if (rm.y < 0 || rm.z > 10) {
        rm.x = playerX + (Math.random() - 0.5) * 34;
        rm.y = 10 + Math.random() * 8;
        rm.z = -58 + Math.random() * 64;
      }
      const k = i * 6;
      rArr[k] = rm.x; rArr[k + 1] = rm.y; rArr[k + 2] = rm.z;
      rArr[k + 3] = rm.x - 0.06; rArr[k + 4] = rm.y + 0.68; rArr[k + 5] = rm.z - 0.35;
    }
    rainGeo.attributes.position.needsUpdate = true;

    composer.render();

    // HUD updates
    document.getElementById('g-score').textContent = score.toLocaleString();
    document.getElementById('g-best').textContent = best.toLocaleString();
    document.getElementById('g-combo').textContent = combo + 'x';
    document.getElementById('g-ichor').textContent = ichorCnt;
    document.getElementById('g-boost').textContent = Math.round(boost / 10) + '%';
    document.getElementById('g-perf').textContent = tickMs.toFixed(3) + ' ms/tick';
  }

  fetch('nocturne.wasm').then(r => r.arrayBuffer()).then(async buf => {
    const { instance } = await WebAssembly.instantiate(buf);
    nExp = instance.exports;
    nMem = new BigInt64Array(nExp.memory.buffer);
    nExp.game_init(20261228n, 1n);
    const sz = document.getElementById('g-size');
    if (sz) sz.textContent = buf.byteLength.toLocaleString() + ' B';
    requestAnimationFrame(animate);
  });
}
