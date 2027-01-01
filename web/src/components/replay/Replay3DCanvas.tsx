import { translate, type Message, categoryLabel } from '../../i18n';
import React, { useEffect, useMemo, useRef, useState } from 'react';
import * as THREE from 'three';
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js';
import type {
  CustomLayer,
  DecodedMatch,
  NEMapBundle,
  ReplayControlState,
} from '../../types';
import {
  sampleBallisticAtTime,
  type BallisticTrajectory,
} from '../../utils/ballistics';
import type { SelectedReplayEntity } from '../../utils/replayAnalytics';
import { formatCraftName } from '../../utils/mapRender';
import { resolveMapAssetUrls, sampleTrackAtTime } from '../../utils/tactical';

export type Camera3DMode = 'orbit' | 'chase' | 'iso';

interface Replay3DCanvasProps {
  match: DecodedMatch;
  bundle?: NEMapBundle;
  isNE: boolean;
  myTeam: number;
  bounds: { minKm: number; spanKm: number; cx: number; cz: number };
  capturedMapKey?: string | null;
  rc: ReplayControlState;
  cameraMode: Camera3DMode;
  elevScale: number;
  showCurtains: boolean;
  showDomes: boolean;
  comparePlayerId?: number | null;
  selectedEntity: SelectedReplayEntity | null;
  replayLayers: CustomLayer[];
  ballistics: BallisticTrajectory[];
  showBallisticArcs: boolean;
  showMunitionLabels: boolean;
  jumpTarget?: { x: number; z: number; altM?: number; seq: number } | null;
  onSelectEntity: (entity: SelectedReplayEntity) => void;
}

interface ProjectedTag {
  key: string;
  x: number;
  y: number;
  text: string;
  sub?: string;
  color: string;
  isFocus?: boolean;
  isSelected?: boolean;
  isCompare?: boolean;
  entity: SelectedReplayEntity;
}

const tagLayer = (tag: ProjectedTag): number => (tag.isSelected ? 30 : tag.isFocus ? 25 : tag.isCompare ? 20 : 10);

interface TerrainSampler {
  width: number;
  height: number;
  minM: number;
  stepM: number;
  minKm: number;
  spanKm: number;
  elevM: Float32Array;
}

function sampleTerrainM(sampler: TerrainSampler | null, xKm: number, zKm: number, fallbackM = 0): number {
  if (!sampler) return fallbackM;
  const u = (xKm - sampler.minKm) / sampler.spanKm;
  const v = (sampler.minKm + sampler.spanKm - zKm) / sampler.spanKm;
  if (u < 0 || u > 1 || v < 0 || v > 1) return fallbackM;
  const ix = Math.min(sampler.width - 1, Math.max(0, Math.round(u * (sampler.width - 1))));
  const iy = Math.min(sampler.height - 1, Math.max(0, Math.round(v * (sampler.height - 1))));
  return sampler.elevM[iy * sampler.width + ix] ?? fallbackM;
}

function createFighterGeometry(): THREE.BufferGeometry {
  // Sleek swept-wing fighter pointing along +Z (nose at +1.0, tail at -0.8)
  const positions = new Float32Array([
    // Fuselage top left & right
    0, 0.14, 1.05,  -0.16, 0.02, -0.75,   0, 0.08, -0.85,
    0, 0.14, 1.05,   0, 0.08, -0.85,      0.16, 0.02, -0.75,
    // Fuselage underside
    0, -0.06, 0.95,  0.16, 0.02, -0.75,  -0.16, 0.02, -0.75,
    // Left swept delta wing
    -0.12, 0.04, 0.35,  -0.95, -0.02, -0.55,  -0.14, 0.02, -0.68,
    -0.12, 0.04, 0.35,  -0.14, 0.02, -0.68,   -0.95, -0.02, -0.55,
    // Right swept delta wing
     0.12, 0.04, 0.35,   0.14, 0.02, -0.68,    0.95, -0.02, -0.55,
     0.12, 0.04, 0.35,   0.95, -0.02, -0.55,   0.14, 0.02, -0.68,
    // Twin angled vertical stabilizers
    -0.12, 0.06, -0.35, -0.26, 0.34, -0.82,   -0.12, 0.06, -0.78,
     0.12, 0.06, -0.35,  0.12, 0.06, -0.78,    0.26, 0.34, -0.82,
    // Horizontal stabs
    -0.12, 0.02, -0.52, -0.45, 0.0, -0.85,    -0.12, 0.02, -0.82,
     0.12, 0.02, -0.52,  0.12, 0.02, -0.82,    0.45, 0.0, -0.85,
  ]);
  const geo = new THREE.BufferGeometry();
  geo.setAttribute('position', new THREE.BufferAttribute(positions, 3));
  geo.computeVertexNormals();
  return geo;
}

function createMissileGeometry(): THREE.BufferGeometry {
  // Slender pointed 3D missile dart aligned along +Z (nose at +1.15, tail at -0.85) with cruciform rear fins
  const positions = new Float32Array([
    // Top nose cone
    0, 0, 1.15,   -0.14, 0.14, -0.85,    0.14, 0.14, -0.85,
    // Bottom nose cone
    0, 0, 1.15,    0.14, -0.14, -0.85,  -0.14, -0.14, -0.85,
    // Left flank
    0, 0, 1.15,   -0.14, -0.14, -0.85,  -0.14, 0.14, -0.85,
    // Right flank
    0, 0, 1.15,    0.14, 0.14, -0.85,    0.14, -0.14, -0.85,
    // Horizontal rear stabilizer fins (double sided)
    -0.48, 0, -0.92,   0, 0, -0.25,    0.48, 0, -0.92,
     0.48, 0, -0.92,   0, 0, -0.25,   -0.48, 0, -0.92,
    // Vertical rear stabilizer fins (double sided)
    0, -0.48, -0.92,   0, 0, -0.25,    0, 0.48, -0.92,
    0,  0.48, -0.92,   0, 0, -0.25,    0, -0.48, -0.92,
  ]);
  const geo = new THREE.BufferGeometry();
  geo.setAttribute('position', new THREE.BufferAttribute(positions, 3));
  geo.computeVertexNormals();
  return geo;
}

function disposeObject3D(obj: THREE.Object3D) {
  obj.traverse((child) => {
    const mesh = child as THREE.Mesh;
    if (mesh.geometry) mesh.geometry.dispose();
    const mat = mesh.material;
    if (Array.isArray(mat)) {
      mat.forEach((m) => m.dispose());
    } else if (mat) {
      mat.dispose();
    }
  });
}

function buildHemisphereDome(radius: number, color: string, opacity: number): THREE.Group {
  const grp = new THREE.Group();
  const geo = new THREE.SphereGeometry(radius, 24, 14, 0, Math.PI * 2, 0, Math.PI / 2);
  const fillMat = new THREE.MeshBasicMaterial({
    color,
    transparent: true,
    opacity,
    side: THREE.DoubleSide,
    depthWrite: false,
  });
  grp.add(new THREE.Mesh(geo, fillMat));

  const ringGeo = new THREE.RingGeometry(radius - 0.18, radius, 48);
  ringGeo.rotateX(-Math.PI / 2);
  const ringMat = new THREE.MeshBasicMaterial({
    color,
    transparent: true,
    opacity: Math.min(0.7, opacity * 3.8),
    side: THREE.DoubleSide,
    depthWrite: false,
  });
  const ring = new THREE.Mesh(ringGeo, ringMat);
  ring.position.y = 0.08;
  grp.add(ring);
  return grp;
}

function loadImgAsync(url: string): Promise<HTMLImageElement | null> {
  if (!url) return Promise.resolve(null);
  return new Promise((resolve) => {
    const img = new Image();
    img.crossOrigin = 'anonymous';
    img.onload = () => resolve(img);
    img.onerror = () => resolve(null);
    img.src = url;
  });
}

export const Replay3DCanvas: React.FC<Replay3DCanvasProps> = ({
  match,
  bundle,
  isNE,
  myTeam,
  bounds,
  capturedMapKey,
  rc,
  cameraMode,
  elevScale,
  showCurtains,
  showDomes,
  comparePlayerId,
  selectedEntity,
  replayLayers,
  ballistics,
  showBallisticArcs,
  showMunitionLabels,
  jumpTarget,
  onSelectEntity,
}) => {
  const mountRef = useRef<HTMLDivElement>(null);
  const rendererRef = useRef<THREE.WebGLRenderer | null>(null);
  const sceneRef = useRef<THREE.Scene | null>(null);
  const cameraRef = useRef<THREE.PerspectiveCamera | null>(null);
  const controlsRef = useRef<OrbitControls | null>(null);

  const terrainGroupRef = useRef<THREE.Group | null>(null);
  const staticAssetsGroupRef = useRef<THREE.Group | null>(null);
  const aiLayersGroupRef = useRef<THREE.Group | null>(null);
  const dynamicGroupRef = useRef<THREE.Group | null>(null);
  const terrainSamplerRef = useRef<TerrainSampler | null>(null);
  const pickTargetsRef = useRef<{ pos: THREE.Vector3; entity: SelectedReplayEntity; hitRadiusPx: number }[]>([]);
  const fighterGeoRef = useRef<THREE.BufferGeometry | null>(null);
  const missileGeoRef = useRef<THREE.BufferGeometry | null>(null);
  const focusPos3DRef = useRef<{ pos: THREE.Vector3; headingRad: number } | null>(null);
  const tagButtonsRef = useRef(new Map<string, HTMLButtonElement>());
  const pointerDownRef = useRef<{ x: number; y: number } | null>(null);

  const [tags, setTags] = useState<ProjectedTag[]>([]);
  const [terrainStatus, setTerrainStatus] = useState<Message | 'DEM' | ''>('');
  const [webglError, setWebglError] = useState<string | null>(null);

  // Latest props ref for 60fps animation loop without recreating WebGL context
  const stateRef = useRef({
    cameraMode,
    elevScale,
    bounds,
    selectedEntity,
    rc,
  });
  stateRef.current = { cameraMode, elevScale, bounds, selectedEntity, rc };

  const mapAssets = useMemo(() => {
    if (!isNE) return null;
    return resolveMapAssetUrls(bundle, match.header.mapId || 'city');
  }, [isNE, bundle, match.header.mapId]);

  // 1. Initialize WebGLRenderer, Scene, Camera, Controls, Lighting (once per mount)
  useEffect(() => {
    const el = mountRef.current;
    if (!el) return;

    let renderer: THREE.WebGLRenderer;
    try {
      renderer = new THREE.WebGLRenderer({
        antialias: true,
        alpha: false,
        powerPreference: 'high-performance',
      });
    } catch (err) {
      setWebglError(err instanceof Error ? err.message : translate('WebGL initialization failed'));
      return;
    }

    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2.5));
    renderer.setSize(Math.max(1, el.clientWidth), Math.max(1, el.clientHeight));
    renderer.toneMapping = THREE.ACESFilmicToneMapping;
    renderer.toneMappingExposure = 1.12;
    el.innerHTML = '';
    el.appendChild(renderer.domElement);
    rendererRef.current = renderer;

    const scene = new THREE.Scene();
    scene.background = new THREE.Color('#040b16');
    scene.fog = new THREE.FogExp2('#050e1c', 0.0022);
    sceneRef.current = scene;

    const camera = new THREE.PerspectiveCamera(
      48,
      Math.max(1, el.clientWidth) / Math.max(1, el.clientHeight),
      0.2,
      1200,
    );
    camera.position.set(bounds.cx, 78, -bounds.cz + 105);
    cameraRef.current = camera;

    const controls = new OrbitControls(camera, renderer.domElement);
    controls.enableDamping = true;
    controls.dampingFactor = 0.08;
    controls.maxPolarAngle = Math.PI * 0.485;
    controls.minDistance = 3;
    controls.maxDistance = 420;
    controls.target.set(bounds.cx, 1.5, -bounds.cz);
    controls.update();
    controlsRef.current = controls;

    // Chase and Iso steer the camera every frame, so let go while fingers are moving it and for a moment after
    let touchHoldUntil = 0;
    const holdForTouch = (e: PointerEvent) => {
      if (e.pointerType === 'touch') touchHoldUntil = performance.now() + 2500;
    };
    renderer.domElement.addEventListener('pointerdown', holdForTouch);
    renderer.domElement.addEventListener('pointermove', holdForTouch);

    // Ace Combat / Tacview tactical lighting
    const hemi = new THREE.HemisphereLight('#bfe4ff', '#0b1829', 1.15);
    scene.add(hemi);
    const sun = new THREE.DirectionalLight('#fff6e5', 1.25);
    sun.position.set(95, 140, 80);
    scene.add(sun);
    const rim = new THREE.DirectionalLight('#38bdf8', 0.45);
    rim.position.set(-110, 60, -90);
    scene.add(rim);

    // Scene hierarchy groups
    const terrainGroup = new THREE.Group();
    const staticAssetsGroup = new THREE.Group();
    const aiLayersGroup = new THREE.Group();
    const dynamicGroup = new THREE.Group();
    scene.add(terrainGroup, staticAssetsGroup, aiLayersGroup, dynamicGroup);
    terrainGroupRef.current = terrainGroup;
    staticAssetsGroupRef.current = staticAssetsGroup;
    aiLayersGroupRef.current = aiLayersGroup;
    dynamicGroupRef.current = dynamicGroup;

    fighterGeoRef.current = createFighterGeometry();
    missileGeoRef.current = createMissileGeometry();

    // ResizeObserver + DPR sync
    const sync3DSize = () => {
      const w = Math.max(1, Math.round(el.clientWidth));
      const h = Math.max(1, Math.round(el.clientHeight));
      renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 3));
      renderer.setSize(w, h);
      camera.aspect = w / h;
      camera.updateProjectionMatrix();
    };
    const ro = new ResizeObserver(() => sync3DSize());
    ro.observe(el);
    window.addEventListener('resize', sync3DSize);

    // Render loop + smooth Chase/Iso camera + Retina HTML tag projection
    let rafId = 0;
    let lastTagPush = 0;
    const tmpVec = new THREE.Vector3();
    const desiredCamPos = new THREE.Vector3();
    const desiredTarget = new THREE.Vector3();

    const animate = (now: number) => {
      rafId = requestAnimationFrame(animate);

      const { cameraMode: mode } = stateRef.current;
      const focus = performance.now() < touchHoldUntil ? null : focusPos3DRef.current;
      if (mode === 'chase' && focus) {
        // Ace Combat behind-the-tail chase camera
        const backDist = 11.5;
        const upDist = 3.8;
        desiredCamPos.set(
          focus.pos.x - Math.sin(focus.headingRad) * backDist,
          Math.max(1.2, focus.pos.y + upDist),
          focus.pos.z + Math.cos(focus.headingRad) * backDist,
        );
        desiredTarget.set(
          focus.pos.x + Math.sin(focus.headingRad) * 8,
          focus.pos.y,
          focus.pos.z - Math.cos(focus.headingRad) * 8,
        );
        camera.position.lerp(desiredCamPos, 0.09);
        controls.target.lerp(desiredTarget, 0.14);
      } else if (mode === 'iso' && focus && stateRef.current.rc.playing) {
        desiredTarget.copy(focus.pos);
        const offset = new THREE.Vector3(38, 36, 42);
        desiredCamPos.copy(focus.pos).add(offset);
        camera.position.lerp(desiredCamPos, 0.06);
        controls.target.lerp(desiredTarget, 0.1);
      }

      controls.update();
      renderer.render(scene, camera);

      // Update sharp HTML-projected labels at ~20fps so React never bottlenecks 60fps WebGL
      if (now - lastTagPush > 50) {
        lastTagPush = now;
        const w = renderer.domElement.clientWidth;
        const h = renderer.domElement.clientHeight;
        const nextTags: ProjectedTag[] = [];
        const pts = pickTargetsRef.current;
        const candidates: { prio: number; tag: ProjectedTag }[] = [];
        for (let i = 0; i < pts.length; i++) {
          const item = pts[i];
          if (
            item.entity.kind !== 'player' &&
            item.entity.kind !== 'death' &&
            item.entity.kind !== 'nuke' &&
            item.entity.kind !== 'munition'
          ) {
            const sel = stateRef.current.selectedEntity;
            const isSel =
              (sel?.kind === 'sam' && item.entity.kind === 'sam' && sel.sam.key === item.entity.sam.key) ||
              (sel?.kind === 'base' && item.entity.kind === 'base' && sel.base.key === item.entity.base.key) ||
              (sel?.kind === 'ship' && item.entity.kind === 'ship' && sel.ship.key === item.entity.ship.key) ||
              (sel?.kind === 'airfield' && item.entity.kind === 'airfield' && sel.airfield.id === item.entity.airfield.id) ||
              (sel?.kind === 'aew' && item.entity.kind === 'aew' && sel.aew.key === item.entity.aew.key);
            if (!isSel) continue;
          }
          tmpVec.copy(item.pos).project(camera);
          if (tmpVec.z > 1 || tmpVec.z < -1) continue;
          const sx = (tmpVec.x * 0.5 + 0.5) * w;
          const sy = (-tmpVec.y * 0.5 + 0.5) * h;
          if (sx < -40 || sx > w + 40 || sy < -30 || sy > h + 30) continue;

          const meta = (item as { _tag?: Omit<ProjectedTag, 'x' | 'y'> })._tag;
          if (meta) {
            const prio = meta.isSelected
              ? 105
              : meta.isFocus
                ? 100
                : meta.isCompare
                  ? 95
                  : item.entity.kind === 'munition'
                    ? item.entity.trajectory.killedFocus
                      ? 98
                      : item.entity.trajectory.isLethal
                        ? 89
                        : 72
                    : item.entity.kind === 'nuke'
                      ? 92
                      : item.entity.kind === 'death'
                        ? 90
                        : 50;
            candidates.push({ prio, tag: { ...meta, x: sx, y: sy } });
          }
        }
        candidates.sort((a, b) => b.prio - a.prio);
        const allowOverlap = stateRef.current.rc.labelMode === 'all';
        for (const c of candidates) {
          if (!allowOverlap && c.prio < 90) {
            const collides = nextTags.some(
              (placed) => Math.abs(placed.x - c.tag.x) < 135 && Math.abs(placed.y - c.tag.y) < 24,
            );
            if (collides) continue;
          } else if (!allowOverlap && c.prio >= 90) {
            // Keep critical tags (focus, selected, lethal missile, death, nuke) visible, but nudge vertically if overlapping!
            for (let attempt = 0; attempt < 4; attempt++) {
              const overlap = nextTags.find(
                (placed) => Math.abs(placed.x - c.tag.x) < 135 && Math.abs(placed.y - c.tag.y) < 26,
              );
              if (!overlap) break;
              c.tag.y = overlap.y + (attempt % 2 === 0 ? 27 : -27);
            }
          }
          nextTags.push(c.tag);
        }
        setTags(nextTags);
      }
    };

    rafId = requestAnimationFrame(animate);

    return () => {
      cancelAnimationFrame(rafId);
      ro.disconnect();
      window.removeEventListener('resize', sync3DSize);
      controls.dispose();
      if (terrainGroupRef.current) disposeObject3D(terrainGroupRef.current);
      if (staticAssetsGroupRef.current) disposeObject3D(staticAssetsGroupRef.current);
      if (aiLayersGroupRef.current) disposeObject3D(aiLayersGroupRef.current);
      if (dynamicGroupRef.current) disposeObject3D(dynamicGroupRef.current);
      fighterGeoRef.current?.dispose();
      missileGeoRef.current?.dispose();
      renderer.dispose();
      rendererRef.current = null;
      sceneRef.current = null;
      cameraRef.current = null;
      controlsRef.current = null;
    };
  }, []);

  // 2. Camera mode presets & jumpTarget transitions
  useEffect(() => {
    const cam = cameraRef.current;
    const ctrl = controlsRef.current;
    if (!cam || !ctrl) return;
    if (cameraMode === 'iso') {
      const target = focusPos3DRef.current?.pos ?? new THREE.Vector3(bounds.cx, 1, -bounds.cz);
      ctrl.target.copy(target);
      cam.position.set(target.x + 52, Math.max(40, target.y + 42), target.z + 58);
      ctrl.update();
    }
  }, [cameraMode, bounds.cx, bounds.cz]);

  useEffect(() => {
    if (!jumpTarget) return;
    const cam = cameraRef.current;
    const ctrl = controlsRef.current;
    if (!cam || !ctrl) return;
    const groundM = sampleTerrainM(terrainSamplerRef.current, jumpTarget.x, jumpTarget.z, 0);
    const y = (Math.max(groundM, jumpTarget.altM ?? groundM) / 1000) * elevScale;
    const target = new THREE.Vector3(jumpTarget.x, y, -jumpTarget.z);
    ctrl.target.copy(target);
    const dist = Math.min(55, Math.max(22, cam.position.distanceTo(target)));
    cam.position.set(target.x + dist * 0.55, target.y + dist * 0.65, target.z + dist * 0.72);
    ctrl.update();
  }, [jumpTarget, elevScale]);

  // 3. Build 3D Terrain Mesh (16-bit displaced War Thunder heightmap + 4K map texture)
  useEffect(() => {
    const grp = terrainGroupRef.current;
    const renderer = rendererRef.current;
    if (!grp || !renderer) return;

    let cancelled = false;
    disposeObject3D(grp);
    grp.clear();
    terrainSamplerRef.current = null;

    const spanKm = isNE && mapAssets ? mapAssets.spanKm : bounds.spanKm;
    const minKm = isNE && mapAssets ? mapAssets.minKm : bounds.minKm;
    const centerX = isNE && mapAssets ? minKm + spanKm / 2 : bounds.cx;
    const centerZ = isNE && mapAssets ? minKm + spanKm / 2 : bounds.cz;
    const segs = isNE ? 192 : 48;

    const planeGeo = new THREE.PlaneGeometry(spanKm, spanKm, segs, segs);
    planeGeo.rotateX(-Math.PI / 2);

    const terrainMat = new THREE.MeshStandardMaterial({
      color: isNE ? '#3b5169' : '#0b1d33',
      roughness: 0.88,
      metalness: 0.06,
      wireframe: false,
    });
    const terrainMesh = new THREE.Mesh(planeGeo, terrainMat);
    terrainMesh.position.set(centerX, 0, -centerZ);
    grp.add(terrainMesh);

    // Tactical reference grid
    const gridHelper = new THREE.GridHelper(spanKm, 16, '#0ea5e9', '#13314f');
    gridHelper.position.set(centerX, isNE ? 0.08 : 0.05, -centerZ);
    const gMats = Array.isArray(gridHelper.material) ? gridHelper.material : [gridHelper.material];
    gMats.forEach((m) => {
      m.transparent = true;
      m.opacity = isNE ? 0.22 : 0.42;
      m.depthWrite = false;
    });
    grp.add(gridHelper);

    if (isNE && mapAssets) {
      // Translucent ocean surface plane
      const waterY = ((bundle?.waterM ?? 0) / 1000) * elevScale + 0.02;
      const waterGeo = new THREE.PlaneGeometry(spanKm, spanKm);
      waterGeo.rotateX(-Math.PI / 2);
      const waterMat = new THREE.MeshStandardMaterial({
        color: '#07223e',
        roughness: 0.32,
        metalness: 0.28,
        transparent: true,
        opacity: 0.52,
      });
      const waterMesh = new THREE.Mesh(waterGeo, waterMat);
      waterMesh.position.set(centerX, waterY, -centerZ);
      grp.add(waterMesh);

      setTerrainStatus('Loading 4K texture & 16-bit elevation...');

      void (async () => {
        const [baseImg, topoImg, heightImg, metaJson] = await Promise.all([
          loadImgAsync(mapAssets.imageUrl),
          rc.showTopo !== false ? loadImgAsync(mapAssets.topoUrl) : Promise.resolve(null),
          loadImgAsync(mapAssets.heightUrl),
          fetch(mapAssets.heightMetaUrl)
            .then((r) => (r.ok ? r.json() : null))
            .catch(() => null),
        ]);
        if (cancelled) return;

        // Composite crisp 2048px surface texture
        if (baseImg) {
          const texSize = 2048;
          const texCanvas = document.createElement('canvas');
          texCanvas.width = texSize;
          texCanvas.height = texSize;
          const tctx = texCanvas.getContext('2d');
          if (tctx) {
            tctx.imageSmoothingEnabled = true;
            tctx.imageSmoothingQuality = 'high';
            tctx.drawImage(baseImg, 0, 0, texSize, texSize);
            if (topoImg && (rc.topoAlpha ?? 0.45) > 0.02) {
              tctx.globalAlpha = Math.min(0.65, rc.topoAlpha ?? 0.45);
              tctx.drawImage(topoImg, 0, 0, texSize, texSize);
              tctx.globalAlpha = 1;
            }
          }
          const tex = new THREE.CanvasTexture(texCanvas);
          tex.colorSpace = THREE.SRGBColorSpace;
          tex.anisotropy = Math.min(16, renderer.capabilities.getMaxAnisotropy());
          terrainMat.map = tex;
          terrainMat.color.set('#ffffff');
          terrainMat.needsUpdate = true;
        }

        // Decode 16-bit lossless WebP heightmap and displace vertices
        if (heightImg && metaJson?.height_encoding) {
          const enc = metaJson.height_encoding as { min_m: number; step_m: number };
          const minM = Number(enc.min_m ?? 0);
          const stepM = Number(enc.step_m ?? 0.25) || 0.25;
          const sampleDim = segs + 1;
          const hc = document.createElement('canvas');
          hc.width = sampleDim;
          hc.height = sampleDim;
          const hctx = hc.getContext('2d', { willReadFrequently: true });
          if (hctx) {
            hctx.drawImage(heightImg, 0, 0, sampleDim, sampleDim);
            const imgData = hctx.getImageData(0, 0, sampleDim, sampleDim).data;
            const elevM = new Float32Array(sampleDim * sampleDim);
            const posAttr = planeGeo.attributes.position as THREE.BufferAttribute;

            for (let iy = 0; iy < sampleDim; iy++) {
              for (let ix = 0; ix < sampleDim; ix++) {
                const idx = iy * sampleDim + ix;
                const off = idx * 4;
                const r = imgData[off];
                const g = imgData[off + 1];
                const hM = minM + (r * 256 + g) * stepM;
                elevM[idx] = hM;
                const y3d = (Math.max(bundle?.waterM ?? -10, hM) / 1000) * elevScale;
                posAttr.setY(idx, y3d);
              }
            }
            posAttr.needsUpdate = true;
            planeGeo.computeVertexNormals();
            terrainSamplerRef.current = {
              width: sampleDim,
              height: sampleDim,
              minM,
              stepM,
              minKm,
              spanKm,
              elevM,
            };
            setTerrainStatus('DEM');
          }
        } else {
          setTerrainStatus('4K Tactical Surface');
        }
      })();
    } else if (capturedMapKey) {
      void loadImgAsync(`/api/maps/captured/${encodeURIComponent(capturedMapKey)}.png`).then((capImg) => {
        if (cancelled || !capImg) return;
        const tex = new THREE.CanvasTexture(capImg);
        tex.colorSpace = THREE.SRGBColorSpace;
        tex.anisotropy = Math.min(8, renderer.capabilities.getMaxAnisotropy());
        terrainMat.map = tex;
        terrainMat.color.set('#ffffff');
        terrainMat.needsUpdate = true;
        setTerrainStatus('Captured WT Map Surface');
      });
    } else {
      setTerrainStatus('Ace Combat Holographic Grid');
    }

    return () => {
      cancelled = true;
    };
  }, [isNE, mapAssets, bounds.minKm, bounds.spanKm, bounds.cx, bounds.cz, bundle?.waterM, elevScale, rc.showTopo, rc.topoAlpha, capturedMapKey]);

  // 4. Build Static NE Ground Assets (SAMs, Threat Domes, Airfields, Bases, Coastal ASM, Ships, AEWs)
  useEffect(() => {
    const grp = staticAssetsGroupRef.current;
    if (!grp) return;
    disposeObject3D(grp);
    grp.clear();

    if (!isNE || !bundle) return;

    const showSams = rc.showSams !== false;
    const showRings = rc.showRings !== false && showDomes;
    const showAirfields = rc.showAirfields !== false;
    const showBases = rc.showBases !== false;

    const yAt = (x: number, z: number, elevM?: number) => {
      const m = Math.max(elevM ?? 0, sampleTerrainM(terrainSamplerRef.current, x, z, elevM ?? 0));
      return (m / 1000) * elevScale;
    };

    // SAM sites + 3D Threat Domes
    if (showSams) {
      for (const s of bundle.sams ?? []) {
        const isEnemy = s.team !== myTeam;
        const isSelected = selectedEntity?.kind === 'sam' && selectedEntity.sam.key === s.key;
        const baseY = yAt(s.x, s.z, s.y);
        const col = isSelected ? '#facc15' : !isEnemy ? '#38bdf8' : s.isLong ? '#f97316' : '#ef4444';

        const cone = new THREE.Mesh(
          new THREE.ConeGeometry(isSelected ? 1.05 : 0.72, isSelected ? 2.1 : 1.5, 6),
          new THREE.MeshStandardMaterial({ color: col, emissive: col, emissiveIntensity: isSelected ? 0.7 : 0.35 }),
        );
        cone.position.set(s.x, baseY + 0.85, -s.z);
        grp.add(cone);

        if ((isEnemy && showRings) || isSelected) {
          const shDome = buildHemisphereDome(12, isSelected ? '#facc15' : '#ef4444', isSelected ? 0.14 : 0.06);
          shDome.position.set(s.x, baseY, -s.z);
          grp.add(shDome);
          if (s.isLong && s.rangeKm > 14) {
            const lrDome = buildHemisphereDome(s.rangeKm, isSelected ? '#fde047' : '#f97316', isSelected ? 0.1 : 0.035);
            lrDome.position.set(s.x, baseY, -s.z);
            grp.add(lrDome);
          }
        }
      }
    }

    // Airfields & Runways
    if (showAirfields) {
      for (const af of bundle.airfields ?? []) {
        const isFriendly = af.team === myTeam;
        const isSelected = selectedEntity?.kind === 'airfield' && selectedEntity.airfield.id === af.id;
        const baseY = yAt(af.x, af.z, 20);
        const col = isSelected ? '#facc15' : isFriendly ? '#22d3ee' : '#fb7185';
        const marker = new THREE.Mesh(
          new THREE.BoxGeometry(af.car ? 2.4 : 1.3, 0.35, af.car ? 0.9 : 1.3),
          new THREE.MeshStandardMaterial({ color: col, emissive: col, emissiveIntensity: 0.4 }),
        );
        marker.position.set(af.x, baseY + 0.25, -af.z);
        grp.add(marker);

        if (af.runway && af.runway.length >= 2) {
          const pts = [
            new THREE.Vector3(af.runway[0][0], baseY + 0.3, -af.runway[0][1]),
            new THREE.Vector3(af.runway[1][0], baseY + 0.3, -af.runway[1][1]),
          ];
          const line = new THREE.Line(
            new THREE.BufferGeometry().setFromPoints(pts),
            new THREE.LineBasicMaterial({ color: col }),
          );
          grp.add(line);
        }
      }
    }

    // Bases, Coastal ASM, AEWs, Ships
    if (showBases) {
      for (const b of bundle.bases ?? []) {
        const isEnemy = b.team !== myTeam;
        const isCoastal = b.kind === 'Coastal ASM';
        const isSelected = selectedEntity?.kind === 'base' && selectedEntity.base.key === b.key;
        const baseY = yAt(b.x, b.z, b.y);
        const col = isSelected
          ? '#ffffff'
          : isCoastal
            ? isEnemy
              ? '#f43f5e'
              : '#2dd4bf'
            : isEnemy
              ? '#facc15'
              : '#38bdf8';

        const geo = isCoastal ? new THREE.OctahedronGeometry(0.85) : new THREE.BoxGeometry(0.95, 0.7, 0.95);
        const mesh = new THREE.Mesh(
          geo,
          new THREE.MeshStandardMaterial({ color: col, emissive: col, emissiveIntensity: isCoastal ? 0.45 : 0.25 }),
        );
        mesh.position.set(b.x, baseY + 0.45, -b.z);
        grp.add(mesh);
      }

      for (const r of bundle.aews ?? []) {
        const isEnemy = r.team !== myTeam;
        const baseY = yAt(r.x, r.z, r.y);
        const col = isEnemy ? '#c084fc' : '#22d3ee';
        const mesh = new THREE.Mesh(
          new THREE.TetrahedronGeometry(1.0),
          new THREE.MeshStandardMaterial({ color: col, emissive: col, emissiveIntensity: 0.45 }),
        );
        mesh.position.set(r.x, baseY + 0.9, -r.z);
        grp.add(mesh);
      }

      for (const sh of bundle.ships ?? []) {
        const isEnemy = sh.team !== myTeam;
        const waterY = ((bundle.waterM ?? 0) / 1000) * elevScale + 0.25;
        const col = isEnemy ? '#fb7185' : '#38bdf8';
        const mesh = new THREE.Mesh(
          new THREE.BoxGeometry(0.7, 0.4, 1.8),
          new THREE.MeshStandardMaterial({ color: col, emissive: col, emissiveIntensity: 0.35 }),
        );
        mesh.position.set(sh.x, waterY, -sh.z);
        grp.add(mesh);

        if (sh.route && sh.route.length >= 2) {
          const pts = sh.route.map(([px, pz]) => new THREE.Vector3(px, waterY, -pz));
          const line = new THREE.Line(
            new THREE.BufferGeometry().setFromPoints(pts),
            new THREE.LineBasicMaterial({ color: col, transparent: true, opacity: 0.35 }),
          );
          grp.add(line);
        }
      }
    }
  }, [isNE, bundle, myTeam, elevScale, showDomes, rc.showSams, rc.showRings, rc.showAirfields, rc.showBases, selectedEntity]);

  // 5. Render AI Replay Layers in 3D (lifted gently above terrain)
  useEffect(() => {
    const grp = aiLayersGroupRef.current;
    if (!grp) return;
    disposeObject3D(grp);
    grp.clear();
    if (rc.showAiLayers === false) return;

    const liftY = 0.65;
    for (const layer of replayLayers) {
      if (!layer.visible) continue;
      const op = Math.max(0.1, Math.min(1, layer.opacity ?? 0.9));
      for (const shape of layer.shapes ?? []) {
        const col = shape.color || '#00e5ff';
        if ((shape.kind === 'polyline' || shape.kind === 'polygon') && shape.points && shape.points.length >= 2) {
          const pts = shape.points.map(([px, pz]) => {
            const gY = (sampleTerrainM(terrainSamplerRef.current, px, pz, 0) / 1000) * elevScale;
            return new THREE.Vector3(px, gY + liftY, -pz);
          });
          if (shape.kind === 'polygon') pts.push(pts[0].clone());
          const line = new THREE.Line(
            new THREE.BufferGeometry().setFromPoints(pts),
            new THREE.LineBasicMaterial({ color: col, transparent: true, opacity: op }),
          );
          grp.add(line);
        } else if (shape.kind === 'circle' && shape.x !== undefined && shape.z !== undefined) {
          const r = shape.radiusKm ?? 4;
          const gY = (sampleTerrainM(terrainSamplerRef.current, shape.x, shape.z, 0) / 1000) * elevScale;
          const ringGeo = new THREE.RingGeometry(Math.max(0.2, r - 0.3), r, 48);
          ringGeo.rotateX(-Math.PI / 2);
          const ring = new THREE.Mesh(
            ringGeo,
            new THREE.MeshBasicMaterial({ color: col, transparent: true, opacity: op * 0.75, side: THREE.DoubleSide, depthWrite: false }),
          );
          ring.position.set(shape.x, gY + liftY, -shape.z);
          grp.add(ring);
        } else if (shape.kind === 'marker' && shape.x !== undefined && shape.z !== undefined) {
          const gY = (sampleTerrainM(terrainSamplerRef.current, shape.x, shape.z, 0) / 1000) * elevScale;
          const pin = new THREE.Mesh(
            new THREE.OctahedronGeometry(0.95),
            new THREE.MeshStandardMaterial({ color: col, emissive: col, emissiveIntensity: 0.6 }),
          );
          pin.position.set(shape.x, gY + 1.8, -shape.z);
          grp.add(pin);
        }
      }
    }
  }, [replayLayers, rc.showAiLayers, elevScale]);

  // 6. Dynamic Playback Update: 3D Jets, Glowing Ribbons + Altitude Curtains, Kill Arcs, Nukes, Ordnance, Deaths
  useEffect(() => {
    const grp = dynamicGroupRef.current;
    const fighterGeo = fighterGeoRef.current;
    if (!grp || !fighterGeo) return;

    disposeObject3D(grp);
    grp.clear();

    const t = rc.currentTimeSec;
    const trailWindowSec = rc.trailWindowSec ?? (rc.showFullTrail ? -1 : 90);
    const hidden = new Set(rc.hiddenPlayers ?? []);
    const labelMode = (rc.labelMode || (rc.showLabels !== false ? 'smart' : 'off')) as 'smart' | 'focus' | 'all' | 'off';
    const picks: ({ pos: THREE.Vector3; entity: SelectedReplayEntity; hitRadiusPx: number; _tag?: Omit<ProjectedTag, 'x' | 'y'> })[] = [];

    // Seed static pick targets for ground units so clicking SAMs/Bases/Ships/AFs/AEWs works seamlessly in 3D
    if (isNE && bundle) {
      const yAt = (x: number, z: number, elevM?: number) => {
        const m = Math.max(elevM ?? 0, sampleTerrainM(terrainSamplerRef.current, x, z, elevM ?? 0));
        return (m / 1000) * elevScale;
      };
      if (rc.showSams !== false) {
        for (const s of bundle.sams ?? []) {
          picks.push({
            pos: new THREE.Vector3(s.x, yAt(s.x, s.z, s.y) + 1.1, -s.z),
            entity: { kind: 'sam', sam: s },
            hitRadiusPx: 18,
            _tag: { key: `sam_${s.key}`, text: s.lbl, sub: `${s.g}-KP${s.kp}`, color: '#fb923c', isSelected: selectedEntity?.kind === 'sam' && selectedEntity.sam.key === s.key, entity: { kind: 'sam', sam: s } },
          });
        }
      }
      if (rc.showAirfields !== false) {
        for (const af of bundle.airfields ?? []) {
          picks.push({
            pos: new THREE.Vector3(af.x, yAt(af.x, af.z, 20) + 0.5, -af.z),
            entity: { kind: 'airfield', airfield: af },
            hitRadiusPx: 18,
            _tag: { key: `af_${af.id}`, text: af.lbl, sub: `${af.g}-KP${af.kp}`, color: af.team === myTeam ? '#22d3ee' : '#fb7185', isSelected: selectedEntity?.kind === 'airfield' && selectedEntity.airfield.id === af.id, entity: { kind: 'airfield', airfield: af } },
          });
        }
      }
      if (rc.showBases !== false) {
        for (const b of bundle.bases ?? []) {
          picks.push({
            pos: new THREE.Vector3(b.x, yAt(b.x, b.z, b.y) + 0.6, -b.z),
            entity: { kind: 'base', base: b },
            hitRadiusPx: 16,
            _tag: { key: `base_${b.key}`, text: b.lbl, sub: `${b.g}-KP${b.kp}`, color: b.kind === 'Coastal ASM' ? '#f43f5e' : '#facc15', isSelected: selectedEntity?.kind === 'base' && selectedEntity.base.key === b.key, entity: { kind: 'base', base: b } },
          });
        }
        for (const sh of bundle.ships ?? []) {
          const waterY = ((bundle.waterM ?? 0) / 1000) * elevScale + 0.5;
          picks.push({
            pos: new THREE.Vector3(sh.x, waterY, -sh.z),
            entity: { kind: 'ship', ship: sh },
            hitRadiusPx: 16,
            _tag: { key: `ship_${sh.key}`, text: sh.name, sub: sh.role, color: sh.team === myTeam ? '#38bdf8' : '#fb7185', isSelected: selectedEntity?.kind === 'ship' && selectedEntity.ship.key === sh.key, entity: { kind: 'ship', ship: sh } },
          });
        }
        for (const r of bundle.aews ?? []) {
          picks.push({
            pos: new THREE.Vector3(r.x, yAt(r.x, r.z, r.y) + 1.0, -r.z),
            entity: { kind: 'aew', aew: r },
            hitRadiusPx: 16,
            _tag: { key: `aew_${r.key}`, text: r.lbl, sub: `${r.g}-KP${r.kp}`, color: '#c084fc', isSelected: selectedEntity?.kind === 'aew' && selectedEntity.aew.key === r.key, entity: { kind: 'aew', aew: r } },
          });
        }
      }
    }

    // Focus Player Death Markers in 3D (persistent subtle crimson beacons so you can inspect any death in 3D!)
    (match.review?.deathsDetail ?? []).forEach((d, idx) => {
      if (typeof d.x !== 'number' || typeof d.z !== 'number') return;
      const gY = (sampleTerrainM(terrainSamplerRef.current, d.x, d.z, 0) / 1000) * elevScale;
      const dY = Math.max(gY + 0.5, (d.altM / 1000) * elevScale);
      const isActive = Math.abs(t - d.timeSec) <= 18;
      const isSelected = selectedEntity?.kind === 'death' && selectedEntity.index === idx + 1;
      const col = isSelected ? '#facc15' : '#ef4444';

      const beacon = new THREE.Mesh(
        new THREE.OctahedronGeometry(isActive || isSelected ? 1.1 : 0.65),
        new THREE.MeshBasicMaterial({ color: col, wireframe: !isActive && !isSelected }),
      );
      beacon.position.set(d.x, dY, -d.z);
      grp.add(beacon);

      // Vertical drop-line from death altitude down to terrain
      const stick = new THREE.Line(
        new THREE.BufferGeometry().setFromPoints([
          new THREE.Vector3(d.x, gY, -d.z),
          new THREE.Vector3(d.x, dY, -d.z),
        ]),
        new THREE.LineBasicMaterial({ color: col, transparent: true, opacity: isActive || isSelected ? 0.85 : 0.3 }),
      );
      grp.add(stick);

      picks.push({
        pos: new THREE.Vector3(d.x, dY, -d.z),
        entity: { kind: 'death', death: d, index: idx + 1 },
        hitRadiusPx: 18,
        _tag:
          isActive || isSelected
            ? {
                key: `death_${idx}`,
                text: translate('✕ DEATH #{index} ({cat})', { index: idx + 1, cat: categoryLabel(d.cat) }),
                sub: `${d.timeFmt} · ${Math.round(d.altM)}m`,
                color: '#fb7185',
                isSelected,
                entity: { kind: 'death', death: d, index: idx + 1 },
              }
            : undefined,
      });
    });

    // Visible Aircraft + 3D Ribbons + Vertical Altitude Curtains
    let nextFocus: { pos: THREE.Vector3; headingRad: number } | null = null;
    const focusPid = rc.focusPlayerId ?? match.review?.playerId;

    const visibleTracks = (match.tracks ?? []).filter(
      (tr) => !hidden.has(tr.playerId) && (rc.filterTeam === 0 || tr.team === rc.filterTeam),
    );

    for (const tr of visibleTracks) {
      const isFriendly = tr.team === myTeam;
      const isFocus = tr.playerId === focusPid;
      const isCompare = comparePlayerId != null && tr.playerId === comparePlayerId && !isFocus;
      const isSelectedPlayer = selectedEntity?.kind === 'player' && selectedEntity.playerId === tr.playerId;
      const col = isFocus ? '#facc15' : isCompare ? '#34d399' : isFriendly ? '#38bdf8' : '#ff2e97';

      // 3D Trail Ribbon + Vertical Curtain Skirt
      if (trailWindowSec !== 0) {
        const trailStart = trailWindowSec < 0 ? tr.startSec : Math.max(tr.startSec, t - trailWindowSec);
        const segPts: THREE.Vector3[] = [];
        const curtainVerts: number[] = [];

        const flushSegment = () => {
          if (segPts.length >= 2) {
            const lineGeo = new THREE.BufferGeometry().setFromPoints(segPts);
            const lineMat = new THREE.LineBasicMaterial({
              color: col,
              transparent: true,
              opacity: isFocus || isCompare || isSelectedPlayer ? 0.96 : 0.55,
            });
            grp.add(new THREE.Line(lineGeo, lineMat));

            if (showCurtains && curtainVerts.length >= 18) {
              const cGeo = new THREE.BufferGeometry();
              cGeo.setAttribute('position', new THREE.Float32BufferAttribute(curtainVerts, 3));
              const cMat = new THREE.MeshBasicMaterial({
                color: col,
                transparent: true,
                opacity: isFocus ? 0.22 : isCompare ? 0.18 : 0.08,
                side: THREE.DoubleSide,
                depthWrite: false,
              });
              grp.add(new THREE.Mesh(cGeo, cMat));
            }
          }
          segPts.length = 0;
          curtainVerts.length = 0;
        };

        const pts = tr.pts ?? [];
        for (let i = 0; i < pts.length; i++) {
          const p = pts[i];
          if (p.t < trailStart) continue;
          if (p.t > t) break;
          if (p.j) {
            flushSegment();
            continue;
          }
          const y3d = Math.max(0.08, (p.y / 1000) * elevScale);
          const v = new THREE.Vector3(p.x, y3d, -p.z);
          if (segPts.length > 0) {
            const prev = segPts[segPts.length - 1];
            if (prev.distanceToSquared(v) > 2500) {
              flushSegment();
            } else if (showCurtains) {
              const gPrev = (sampleTerrainM(terrainSamplerRef.current, prev.x, -prev.z, 0) / 1000) * elevScale;
              const gCur = (sampleTerrainM(terrainSamplerRef.current, v.x, -v.z, 0) / 1000) * elevScale;
              // 2 triangles forming vertical quad from ribbon down to terrain
              curtainVerts.push(
                prev.x, prev.y, prev.z,
                prev.x, gPrev, prev.z,
                v.x, v.y, v.z,
                v.x, v.y, v.z,
                prev.x, gPrev, prev.z,
                v.x, gCur, v.z,
              );
            }
          }
          segPts.push(v);
        }
        flushSegment();
      }

      // Active 3D Fighter Model at current timestamp
      const sample = sampleTrackAtTime(tr, t);
      if (!sample) continue;

      const y3d = Math.max(0.15, (sample.y / 1000) * elevScale);
      const pos = new THREE.Vector3(sample.x, y3d, -sample.z);
      const headingRad = (sample.headingDeg * Math.PI) / 180;
      const pitchRad = Math.atan2(sample.clmb || 0, Math.max(40, (sample.spd || 300) / 3.6)) * 0.75;

      const jetScale = isFocus || isSelectedPlayer ? 2.1 : isCompare ? 1.85 : 1.5;
      const jetMat = new THREE.MeshStandardMaterial({
        color: col,
        emissive: col,
        emissiveIntensity: isFocus || isSelectedPlayer ? 0.85 : 0.45,
        roughness: 0.3,
        metalness: 0.5,
      });
      const jet = new THREE.Mesh(fighterGeo, jetMat);
      jet.position.copy(pos);
      jet.scale.setScalar(jetScale);
      // Fighter nose is +Z; heading 0 (North) is -Z -> yaw = Math.PI - headingRad
      jet.rotation.order = 'YXZ';
      jet.rotation.y = Math.PI - headingRad;
      jet.rotation.x = -pitchRad;
      grp.add(jet);

      // Vertical altitude drop-stick + ground shadow ring
      const gY = (sampleTerrainM(terrainSamplerRef.current, sample.x, sample.z, 0) / 1000) * elevScale;
      const dropLine = new THREE.Line(
        new THREE.BufferGeometry().setFromPoints([new THREE.Vector3(sample.x, gY + 0.05, -sample.z), pos]),
        new THREE.LineBasicMaterial({ color: col, transparent: true, opacity: isFocus || isSelectedPlayer ? 0.7 : 0.28 }),
      );
      grp.add(dropLine);

      const gRingGeo = new THREE.RingGeometry(0.55, 0.85, 20);
      gRingGeo.rotateX(-Math.PI / 2);
      const gRing = new THREE.Mesh(
        gRingGeo,
        new THREE.MeshBasicMaterial({ color: col, transparent: true, opacity: isFocus ? 0.75 : 0.3, side: THREE.DoubleSide, depthWrite: false }),
      );
      gRing.position.set(sample.x, gY + 0.09, -sample.z);
      grp.add(gRing);

      // Selected / Focus 3D target lock ring
      if (isSelectedPlayer || isFocus) {
        const lockRing = new THREE.Mesh(
          new THREE.RingGeometry(2.6, 2.95, 28),
          new THREE.MeshBasicMaterial({ color: isSelectedPlayer ? '#ffffff' : '#facc15', side: THREE.DoubleSide, transparent: true, opacity: 0.75 }),
        );
        lockRing.position.copy(pos);
        lockRing.rotation.x = -Math.PI / 2;
        grp.add(lockRing);
      }

      if (isFocus) {
        nextFocus = { pos: pos.clone(), headingRad };
      }

      const shortAlt = sample.y >= 1000 ? `${(sample.y / 1000).toFixed(1)}k` : `${Math.round(sample.y)}m`;
      const showTag =
        labelMode === 'all' ||
        isFocus ||
        isCompare ||
        isSelectedPlayer ||
        (labelMode === 'smart' && !isFriendly);

      picks.push({
        pos,
        entity: { kind: 'player', playerId: tr.playerId },
        hitRadiusPx: 22,
        _tag: showTag
          ? {
              key: `p_${tr.playerId}_${tr.entityIndex}`,
              text: `${tr.playerName} · ${shortAlt}`,
              sub: isFocus || isCompare || isSelectedPlayer ? `${formatCraftName(tr.modelName)} · ${Math.round(sample.spd)} km/h` : undefined,
              color: col,
              isFocus,
              isCompare,
              isSelected: isSelectedPlayer,
              entity: { kind: 'player', playerId: tr.playerId },
            }
          : undefined,
      });
    }

    focusPos3DRef.current = nextFocus;

    // 3D Curved Missile / Munition Ballistic Arcs + Live 3D Warheads + Impact Shockwaves
    const renderedKillIds = new Set<string>();
    const missileGeo = missileGeoRef.current;
    if (ballistics.length > 0) {
      for (const traj of ballistics) {
        if (t < traj.launchSec || t > traj.fadeSec) continue;
        const sample = sampleBallisticAtTime(traj, t);
        if (!sample) continue;
        if (traj.id.startsWith('kill_')) renderedKillIds.add(traj.id.slice(5));

        const isSelMun = selectedEntity?.kind === 'munition' && selectedEntity.trajectory.id === traj.id;
        const col = isSelMun ? '#ffffff' : traj.color;
        const curY = Math.max(0.14, (sample.y / 1000) * elevScale);
        const curPos = new THREE.Vector3(sample.x, curY, -sample.z);

        // 1. Curved 3D ballistic trajectory trail up to live missile position
        if (showBallisticArcs || isSelMun) {
          const trailPts: THREE.Vector3[] = [];
          for (const p of traj.pts) {
            if (p.t > t) break;
            const py = Math.max(0.12, (p.y / 1000) * elevScale);
            const v = new THREE.Vector3(p.x, py, -p.z);
            if (trailPts.length === 0 || trailPts[trailPts.length - 1].distanceToSquared(v) > 0.002) {
              trailPts.push(v);
            }
          }
          if (trailPts.length === 0 || trailPts[trailPts.length - 1].distanceToSquared(curPos) > 0.002) {
            trailPts.push(curPos.clone());
          }

          if (trailPts.length >= 2) {
            // Core luminous ballistic arc line
            const arcLine = new THREE.Line(
              new THREE.BufferGeometry().setFromPoints(trailPts),
              new THREE.LineBasicMaterial({
                color: col,
                transparent: true,
                opacity: sample.phase === 'flight' ? 0.96 : sample.fadeAlpha * 0.72,
              }),
            );
            grp.add(arcLine);

            // Volumetric glowing smoke/boost tube for lethal, SAM, nuke, or selected munitions!
            if (isSelMun || traj.killedFocus || traj.isLethal || traj.mClass === 'sam' || traj.mClass === 'nuke') {
              try {
                const curve = new THREE.CatmullRomCurve3(trailPts);
                const tubeR = isSelMun ? 0.24 : traj.killedFocus ? 0.21 : traj.mClass === 'nuke' ? 0.22 : 0.14;
                const tubeGeo = new THREE.TubeGeometry(
                  curve,
                  Math.max(8, Math.min(32, trailPts.length * 2)),
                  tubeR,
                  6,
                  false,
                );
                const tubeMat = new THREE.MeshBasicMaterial({
                  color: col,
                  transparent: true,
                  opacity: sample.phase === 'flight' ? (traj.killedFocus || isSelMun ? 0.52 : 0.36) : sample.fadeAlpha * 0.26,
                  depthWrite: false,
                });
                grp.add(new THREE.Mesh(tubeGeo, tubeMat));
              } catch {
                // Degenerate collinear short segment: core line above already covers it
              }
            }
          }

          // Subtle projected path ahead for active lethal / selected missiles
          if (sample.phase === 'flight' && (traj.isLethal || isSelMun)) {
            const aheadPts: THREE.Vector3[] = [curPos.clone()];
            for (const p of traj.pts) {
              if (p.t <= t) continue;
              aheadPts.push(new THREE.Vector3(p.x, Math.max(0.12, (p.y / 1000) * elevScale), -p.z));
            }
            if (aheadPts.length >= 2) {
              grp.add(
                new THREE.Line(
                  new THREE.BufferGeometry().setFromPoints(aheadPts),
                  new THREE.LineBasicMaterial({
                    color: col,
                    transparent: true,
                    opacity: isSelMun ? 0.45 : 0.24,
                  }),
                ),
              );
            }
          }
        }

        // 2. Live 3D Missile Dart + Glowing Rocket Exhaust Plume (during flight) OR Impact Blast (on hit)
        if (sample.phase === 'flight' && missileGeo) {
          const mGroup = new THREE.Group();
          const mScale = isSelMun ? 1.75 : traj.killedFocus ? 1.55 : traj.isLethal ? 1.3 : 0.95;

          const bodyMesh = new THREE.Mesh(
            missileGeo,
            new THREE.MeshStandardMaterial({
              color: '#f8fafc',
              emissive: col,
              emissiveIntensity: 0.75,
              roughness: 0.25,
              metalness: 0.5,
            }),
          );
          bodyMesh.scale.setScalar(mScale);
          mGroup.add(bodyMesh);

          // Hot white exhaust core + colored afterburner plume behind tail (-Z)
          const coreGlow = new THREE.Mesh(
            new THREE.SphereGeometry(0.28 * mScale, 8, 8),
            new THREE.MeshBasicMaterial({ color: '#ffffff' }),
          );
          coreGlow.position.set(0, 0, -0.92 * mScale);
          mGroup.add(coreGlow);

          const haloGlow = new THREE.Mesh(
            new THREE.SphereGeometry(0.58 * mScale, 10, 8),
            new THREE.MeshBasicMaterial({
              color: col,
              transparent: true,
              opacity: 0.52,
              depthWrite: false,
            }),
          );
          haloGlow.position.set(0, 0, -1.05 * mScale);
          mGroup.add(haloGlow);

          mGroup.position.copy(curPos);
          const tan = new THREE.Vector3(sample.vx, (sample.vy / 1000) * elevScale, -sample.vz);
          if (tan.lengthSq() > 1e-6) {
            tan.normalize();
            mGroup.lookAt(curPos.x + tan.x, curPos.y + tan.y, curPos.z + tan.z);
          }
          grp.add(mGroup);
        } else if (sample.phase === 'fade' && traj.isLethal && traj.mClass !== 'nuke') {
          const age = Math.max(0, t - traj.impactSec);
          const burstR = Math.min(4.2, 0.75 + age * 0.24);
          const burst = new THREE.Mesh(
            new THREE.SphereGeometry(burstR, 12, 10),
            new THREE.MeshBasicMaterial({
              color: traj.killedFocus ? '#ff2e55' : col,
              wireframe: true,
              transparent: true,
              opacity: sample.fadeAlpha * 0.72,
            }),
          );
          burst.position.copy(curPos);
          grp.add(burst);
        }

        // 3. Clickable 3D Pick Target + Sharp HTML Weapon Callout Tag
        const shouldTag =
          showMunitionLabels &&
          labelMode !== 'off' &&
          (isSelMun ||
            traj.killedFocus ||
            (traj.isLethal && (sample.phase === 'flight' || t - traj.impactSec <= 12)) ||
            (traj.firedByFocus && sample.phase === 'flight') ||
            (labelMode === 'all' && sample.phase === 'flight'));

        const altBit = sample.y >= 1000 ? `${(sample.y / 1000).toFixed(1)}k` : `${Math.round(sample.y)}m`;
        picks.push({
          pos: curPos,
          entity: { kind: 'munition', trajectory: traj },
          hitRadiusPx: 18,
          _tag: shouldTag
            ? {
                key: `mun_${traj.id}`,
                text: `${traj.killedFocus ? '⚠ ' : ''}${traj.weaponLabel}`,
                sub:
                  sample.phase === 'flight'
                    ? `${altBit} · ${traj.slantRangeKm.toFixed(1)}km`
                    : translate('{dist}km HIT', { dist: traj.slantRangeKm.toFixed(1) }),
                color: col,
                isSelected: isSelMun,
                entity: { kind: 'munition', trajectory: traj },
              }
            : undefined,
        });
      }
    }

    // Fallback 3D Kill Markers for non-missile kills (guns / crashes / when munitions off)
    if (rc.showKills !== false) {
      for (const k of match.kills ?? []) {
        if (k.timeSec > t || t - k.timeSec > 28) continue;
        if (renderedKillIds.has(k.id)) continue;
        if (!k.hasKPos || !k.hasVPos || k.kx === undefined || k.kz === undefined || k.vx === undefined || k.vz === undefined) continue;
        const age = t - k.timeSec;
        const alpha = Math.max(0.18, 1 - age / 28);
        const kY = Math.max(0.3, ((k.kAlt ?? 1000) / 1000) * elevScale);
        const vY = Math.max(0.3, ((k.vAlt ?? 1000) / 1000) * elevScale);
        const col = k.killerTeam === myTeam ? '#39ff88' : '#ff4757';

        const arc = new THREE.Line(
          new THREE.BufferGeometry().setFromPoints([
            new THREE.Vector3(k.kx, kY, -k.kz),
            new THREE.Vector3(k.vx, vY, -k.vz),
          ]),
          new THREE.LineBasicMaterial({ color: col, transparent: true, opacity: alpha }),
        );
        grp.add(arc);

        const burstR = Math.min(3.8, 0.7 + age * 0.22);
        const burst = new THREE.Mesh(
          new THREE.SphereGeometry(burstR, 12, 10),
          new THREE.MeshBasicMaterial({ color: '#ef4444', wireframe: true, transparent: true, opacity: alpha * 0.65 }),
        );
        burst.position.set(k.vx, vY, -k.vz);
        grp.add(burst);
      }
    }

    // 3D Nuclear Mushroom Columns & Shockwave Domes
    if (rc.showNukes !== false) {
      (match.nukes ?? []).forEach((nb, idx) => {
        if (nb.timeSec > t || t - nb.timeSec > 50) return;
        if (nb.x === undefined || nb.z === undefined) return;
        const age = t - nb.timeSec;
        const alpha = Math.max(0.18, 1 - age / 50);
        const gY = (sampleTerrainM(terrainSamplerRef.current, nb.x, nb.z, 0) / 1000) * elevScale;
        const isBig = nb.weapon.toLowerCase().includes('30kt');
        const domeR = Math.min(isBig ? 14 : 9, 2.0 + age * 0.35);
        const col = isBig ? '#f97316' : '#facc15';

        const shock = buildHemisphereDome(domeR, col, alpha * 0.24);
        shock.position.set(nb.x, gY, -nb.z);
        grp.add(shock);

        // Rising thermal mushroom cap
        const capY = gY + Math.min(isBig ? 18 : 12, 1.5 + age * 0.42);
        const stem = new THREE.Mesh(
          new THREE.CylinderGeometry(0.6, 1.1, Math.max(1, capY - gY), 10),
          new THREE.MeshBasicMaterial({ color: '#fde047', transparent: true, opacity: alpha * 0.45 }),
        );
        stem.position.set(nb.x, gY + (capY - gY) / 2, -nb.z);
        grp.add(stem);

        const cap = new THREE.Mesh(
          new THREE.SphereGeometry(isBig ? 3.2 : 2.3, 14, 10),
          new THREE.MeshBasicMaterial({ color: col, transparent: true, opacity: alpha * 0.65 }),
        );
        cap.scale.set(1.4, 0.7, 1.4);
        cap.position.set(nb.x, capY, -nb.z);
        grp.add(cap);

        picks.push({
          pos: new THREE.Vector3(nb.x, capY + 1, -nb.z),
          entity: { kind: 'nuke', nuke: nb, index: idx + 1 },
          hitRadiusPx: 26,
          _tag: {
            key: `nuke_${idx}`,
            text: translate('☢ NUKE {pilot} ({count}k)', { pilot: nb.killer, count: nb.kills }),
            sub: nb.timeFmt,
            color: '#facc15',
            entity: { kind: 'nuke', nuke: nb, index: idx + 1 },
          },
        });
      });
    }

    pickTargetsRef.current = picks;
  }, [
    match,
    bundle,
    isNE,
    myTeam,
    rc.currentTimeSec,
    rc.trailWindowSec,
    rc.showFullTrail,
    rc.hiddenPlayers,
    rc.filterTeam,
    rc.focusPlayerId,
    rc.labelMode,
    rc.showLabels,
    rc.showKills,
    rc.showNukes,
    rc.showOrdnance,
    rc.showSams,
    rc.showAirfields,
    rc.showBases,
    elevScale,
    showCurtains,
    comparePlayerId,
    selectedEntity,
    ballistics,
    showBallisticArcs,
    showMunitionLabels,
  ]);

  // 3D click picking (screen-space closest projected hit target with generous radius!)
  const handlePointerDown: React.PointerEventHandler<HTMLDivElement> = (e) => {
    pointerDownRef.current = { x: e.clientX, y: e.clientY };
  };

  const handlePointerUp: React.PointerEventHandler<HTMLDivElement> = (e) => {
    const down = pointerDownRef.current;
    pointerDownRef.current = null;
    if (!down || Math.hypot(e.clientX - down.x, e.clientY - down.y) > (e.pointerType === 'touch' ? 10 : 5)) return;

    const renderer = rendererRef.current;
    const camera = cameraRef.current;
    if (!renderer || !camera) return;

    // Labels let touches through so that drags can start on them, so find a tapped one here.
    if (e.pointerType === 'touch') {
      const hit = tags
        .filter((tag) => {
          const r = tagButtonsRef.current.get(tag.key)?.getBoundingClientRect();
          return r && e.clientX >= r.left && e.clientX <= r.right && e.clientY >= r.top && e.clientY <= r.bottom;
        })
        .sort((a, b) => tagLayer(b) - tagLayer(a))[0];
      if (hit) {
        onSelectEntity(hit.entity);
        return;
      }
    }

    const rect = renderer.domElement.getBoundingClientRect();
    const sx = e.clientX - rect.left;
    const sy = e.clientY - rect.top;
    const w = rect.width;
    const h = rect.height;

    const tmp = new THREE.Vector3();
    let best: { entity: SelectedReplayEntity; score: number } | null = null;
    for (const item of pickTargetsRef.current) {
      tmp.copy(item.pos).project(camera);
      if (tmp.z > 1 || tmp.z < -1) continue;
      const px = (tmp.x * 0.5 + 0.5) * w;
      const py = (-tmp.y * 0.5 + 0.5) * h;
      const d = Math.hypot(sx - px, sy - py);
      if (d <= item.hitRadiusPx + (e.pointerType === 'touch' ? 12 : 0)) {
        // Prioritize aircraft/deaths/nukes over ground markers when overlapping
        const prioPenalty = item.entity.kind === 'player' ? 0 : item.entity.kind === 'death' || item.entity.kind === 'nuke' ? 2 : 5;
        const score = d + prioPenalty;
        if (!best || score < best.score) {
          best = { entity: item.entity, score };
        }
      }
    }
    if (best) {
      onSelectEntity(best.entity);
    }
  };

  if (webglError) {
    return (
      <div className="w-full h-full flex items-center justify-center bg-slate-950 text-rose-300 text-xs p-6 text-center">
        {translate('3D Tacview WebGL unavailable:')} {webglError}
      </div>
    );
  }

  return (
    <div
      className="relative w-full h-full overflow-hidden select-none touch-canvas bg-[#040b16]"
      onPointerDown={handlePointerDown}
      onPointerUp={handlePointerUp}
    >
      <div ref={mountRef} className="w-full h-full touch-canvas cursor-grab active:cursor-grabbing" />

      {/* Crisp Retina HTML-Projected 3D Callout Tags & Ace Combat Target Lock Reticles */}
      <div className="absolute inset-0 pointer-events-none overflow-hidden">
        {tags.map((tag) => (
          <button
            key={tag.key}
            ref={(el) => {
              if (el) tagButtonsRef.current.set(tag.key, el);
              else tagButtonsRef.current.delete(tag.key);
            }}
            onClick={(ev) => {
              ev.stopPropagation();
              onSelectEntity(tag.entity);
            }}
            className="absolute pointer-events-auto pointer-coarse:pointer-events-none -translate-x-1/2 -translate-y-full cursor-pointer transition-transform hover:scale-105"
            style={{ left: tag.x, top: tag.y - 10, zIndex: tagLayer(tag) }}
          >
            {(tag.isSelected || tag.isFocus) && (
              <span
                className="block w-5 h-5 mx-auto mb-0.5 rounded-sm border-2 animate-pulse"
                style={{
                  borderColor: tag.isSelected ? '#ffffff' : '#facc15',
                  boxShadow: `0 0 12px ${tag.color}`,
                }}
              />
            )}
            <div
              className="px-1.5 py-0.5 rounded border backdrop-blur-sm text-[10px] font-mono-tac font-bold whitespace-nowrap shadow-lg"
              style={{
                backgroundColor: 'rgba(4, 11, 22, 0.88)',
                borderColor: tag.isSelected ? '#ffffff' : tag.color,
                color: tag.isFocus ? '#fef08a' : tag.isCompare ? '#6ee7b7' : '#f8fafc',
              }}
            >
              <span>{tag.text}</span>
              {tag.sub && <span className="ml-1.5 opacity-80 font-normal text-[9px]">{tag.sub}</span>}
            </div>
          </button>
        ))}
      </div>

      {/* Subtle 3D Viewport Status Pill (anchored top-right, compact so it never collides with top-left Flight HUD) */}
      <div
        className="phone:hidden absolute top-2.5 right-2.5 max-w-[calc(100%-320px)] px-2.5 py-1 rounded-full border backdrop-blur-md text-[10px] font-mono-tac pointer-events-none flex items-center gap-1.5 whitespace-nowrap overflow-hidden z-10"
        style={{ backgroundColor: 'rgba(4, 11, 22, 0.86)', borderColor: 'rgba(56, 189, 248, 0.35)', color: '#bae6fd' }}
      >
        <span className="w-1.5 h-1.5 rounded-full bg-cyan-400 animate-pulse shrink-0" />
        <span className="font-bold shrink-0">3D · {cameraMode.toUpperCase()}</span>
        {terrainStatus && <span className="text-slate-400 truncate">· {terrainStatus === 'DEM' ? `16-bit DEM · ${elevScale}×` : translate(terrainStatus)}</span>}
        <span className="text-slate-500 hidden 2xl:inline shrink-0">{translate('· Drag Orbit · Click Unit')}</span>
      </div>
    </div>
  );
};
