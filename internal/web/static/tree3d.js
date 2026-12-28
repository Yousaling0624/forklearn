'use strict';

/* =========================================================================
 * ForkLearn 3D Exploration Mode (Web)
 *
 * Minimalist solid-surface perspective canvas mirroring the desktop 3D engine:
 *   - root at origin, chapters on a tiered golden-angle dome;
 *   - sections fan radially outward, forks arc outward along neutral curves;
 *   - true perspective projection, Painter's algorithm, atmospheric fade;
 *   - orbit / pan / zoom / pinch, auto-orbit, click-to-fly, hover/detail card,
 *     collapse badges and double-click to enter study.
 * ========================================================================= */
(function () {
  const T3D = {};
  window.ForkLearnTree3D = T3D;

  /* ----------------------------------------------------------------------- */
  /* Constants (mirroring internal/tree/layout3d.go)                         */
  /* ----------------------------------------------------------------------- */
  const GOLDEN_ANGLE = 2.399963229728653;
  const PHASE = 0.55;
  const SEC_BASE_DIST = 200;
  const SEC_ARC = 84;
  const SEC_LANE = 232;
  const SEC_DROOP = 34;
  const FORK_STEP = 208;
  const FORK_LANE = 218;
  const FORK_DROOP = 30;
  const FOV = 0.82;
  const NEAR = 12;
  const MIN_DIST = 190;
  const MAX_DIST = 5600;
  const MIN_PITCH = -1.15;
  const MAX_PITCH = 1.15;
  const DEFAULT_YAW = -0.62;
  const DEFAULT_PITCH = 0.34;
  const TOGGLE_SIZE = 24;
  const ORBIT_SPEED = 0.14;
  const ORBIT_YAW_GAIN = 0.0062;
  const ORBIT_PITCH_GAIN = 0.0048;
  const MAX_YAW_VEL = 3.2;
  const MAX_PITCH_VEL = 2.4;
  const FROM_DAMP = 7.5;
  const INERTIA_DAMP = 4.2;
  const APPEAR_SECONDS = 0.36;
  const CARD_WIDTH = 296;
  const CARD_GAP = 8;
  const FONT = 'Inter, "Noto Sans SC", "Source Han Sans SC", "Microsoft YaHei", system-ui, -apple-system, "Segoe UI", sans-serif';

  /* ----------------------------------------------------------------------- */
  /* Small vec3 + math helpers                                               */
  /* ----------------------------------------------------------------------- */
  const v3 = (x, y, z) => ({ x: x || 0, y: y || 0, z: z || 0 });
  const vAdd = (a, b) => ({ x: a.x + b.x, y: a.y + b.y, z: a.z + b.z });
  const vSub = (a, b) => ({ x: a.x - b.x, y: a.y - b.y, z: a.z - b.z });
  const vScale = (a, k) => ({ x: a.x * k, y: a.y * k, z: a.z * k });
  const vDot = (a, b) => a.x * b.x + a.y * b.y + a.z * b.z;
  const vCross = (a, b) => ({
    x: a.y * b.z - a.z * b.y,
    y: a.z * b.x - a.x * b.z,
    z: a.x * b.y - a.y * b.x,
  });
  const vLen = (a) => Math.hypot(a.x, a.y, a.z);
  const vNorm = (a) => {
    const l = vLen(a);
    return l < 1e-5 ? { x: 0, y: 0, z: 0 } : vScale(a, 1 / l);
  };
  const vLerp = (a, b, t) => vAdd(a, vScale(vSub(b, a), t));
  const vDist = (a, b) => vLen(vSub(a, b));

  function clampPitch(p) { return Math.max(MIN_PITCH, Math.min(MAX_PITCH, p)); }
  function clampDist(d) { return Math.max(MIN_DIST, Math.min(MAX_DIST, d)); }
  function wrapRad(a) {
    const twoPi = Math.PI * 2;
    let v = ((a + Math.PI) % twoPi + twoPi) % twoPi - Math.PI;
    return v;
  }
  function globalClamp(v, lo, hi) { return Math.max(lo, Math.min(hi, v)); }

  /* ----------------------------------------------------------------------- */
  /* Colors                                                                  */
  /* ----------------------------------------------------------------------- */
  let paletteCache = null;

  function parseColor(raw) {
    const s = String(raw || '').trim();
    if (s.charAt(0) === '#') {
      let h = s.slice(1);
      if (h.length === 3) h = h.split('').map((c) => c + c).join('');
      if (h.length === 6 || h.length === 8) {
        return {
          r: parseInt(h.slice(0, 2), 16),
          g: parseInt(h.slice(2, 4), 16),
          b: parseInt(h.slice(4, 6), 16),
          a: h.length === 8 ? parseInt(h.slice(6, 8), 16) / 255 : 1,
        };
      }
    }
    const m = s.match(/^rgba?\(([^)]+)\)$/i);
    if (m) {
      const parts = m[1].split(/[\s,/]+/).filter(Boolean).map(parseFloat);
      return {
        r: parts[0] || 0,
        g: parts[1] || 0,
        b: parts[2] || 0,
        a: parts.length > 3 ? parts[3] : 1,
      };
    }
    return { r: 0, g: 0, b: 0, a: 1 };
  }

  function rgba(c, alpha) {
    const a = alpha == null ? c.a : alpha;
    return `rgba(${Math.round(c.r)},${Math.round(c.g)},${Math.round(c.b)},${Math.round(a * 1000) / 1000})`;
  }
  function withAlpha(c, a) { return { r: c.r, g: c.g, b: c.b, a: a }; }
  function mixCol(a, b, t) {
    return {
      r: a.r + (b.r - a.r) * t,
      g: a.g + (b.g - a.g) * t,
      b: a.b + (b.b - a.b) * t,
      a: a.a + (b.a - a.a) * t,
    };
  }
  function fade(c, pal, fog, alpha) {
    let r = c.r, g = c.g, b = c.b;
    let a = c.a == null ? 1 : c.a;
    if (fog > 0) {
      const f = Math.min(fog * 0.55, 0.55);
      r += (pal.bg.r - r) * f;
      g += (pal.bg.g - g) * f;
      b += (pal.bg.b - b) * f;
    }
    if (alpha < 0.999) a *= alpha;
    return { r, g, b, a };
  }

  function readPalette() {
    const theme = document.documentElement.getAttribute('data-theme') || 'light';
    if (paletteCache && paletteCache.theme === theme) return paletteCache.pal;
    const cs = getComputedStyle(document.documentElement);
    const read = (name, fallback) => parseColor((cs.getPropertyValue(name) || '').trim() || fallback);
    const pal = {
      bg: read('--bg-canvas', '#fafafa'),
      card: read('--surface', '#ffffff'),
      rootBg: read('--tree-root-bg', '#111111'),
      rootText: read('--tree-root-text', '#ffffff'),
      rootMeta: read('--tree-root-meta', '#a1a1aa'),
      rootBorder: read('--tree-root-border', '#27272a'),
      textPrimary: read('--text', '#111111'),
      textSecondary: read('--text-2', '#6b6b6b'),
      textTertiary: read('--text-3', '#9a9a9a'),
      separator: read('--tree-card-border', '#e4e4e7'),
      hoverBorder: read('--border-strong', '#dcdce0'),
      accent: read('--accent', '#2563eb'),
      accentSoft: read('--accent-soft', 'rgba(37, 99, 235, 0.10)'),
      accentBorder: read('--accent-border', 'rgba(37, 99, 235, 0.28)'),
      controlBg: read('--surface-hover', '#f4f4f5'),
      dotMastered: read('--tree-accent-mastered', '#10b981'),
      dotLearning: read('--accent', '#2563eb'),
      dotTodo: read('--tree-accent-todo', '#d4d4d8'),
      dotPending: read('--warning', '#b45309'),
      edge: read('--tree3d-edge', '#d9d9de'),
      forkEdge: read('--tree3d-fork-edge', '#b4b4be'),
      grid: read('--tree3d-grid', '#e4e4e7'),
      shadow: theme === 'dark' ? { r: 0, g: 0, b: 0, a: 0.42 } : { r: 0, g: 0, b: 0, a: 0.10 },
    };
    paletteCache = { theme: theme, pal: pal };
    return pal;
  }

  /* ----------------------------------------------------------------------- */
  /* 3D layout (mirroring internal/tree/layout3d.go)                         */
  /* ----------------------------------------------------------------------- */
  function cardSizeFor(node) {
    const sz = TREE_CARD_SIZES[node && node.kind] || TREE_CARD_SIZES.section;
    return { w: sz.w, h: sz.h };
  }

  function buildEdge3D(parent, child) {
    const chord = vSub(child.pos, parent.pos);
    const chordLen = vLen(chord);
    let arch = Math.max(24, Math.min(92, chordLen * 0.12));
    const isFork = child.node.kind === 'fork';
    if (isFork) arch *= 1.12;
    const c1 = vAdd(vAdd(parent.pos, vScale(chord, 0.28)), { x: 0, y: arch, z: 0 });
    const c2 = vAdd(vSub(child.pos, vScale(chord, 0.30)), { x: 0, y: arch * 1.25, z: 0 });
    return {
      fromId: parent.node.id,
      toId: child.node.id,
      from: parent.pos,
      to: child.pos,
      ctrl1: c1,
      ctrl2: c2,
      onActivePath: !!parent.onActivePath && !!child.onActivePath,
      isFork: isFork,
    };
  }

  function bounds3D(boxes) {
    if (!boxes.length) return { center: v3(0, 0, 0), radius: 1 };
    const minP = { x: boxes[0].pos.x, y: boxes[0].pos.y, z: boxes[0].pos.z };
    const maxP = { x: boxes[0].pos.x, y: boxes[0].pos.y, z: boxes[0].pos.z };
    for (let i = 1; i < boxes.length; i++) {
      const p = boxes[i].pos;
      if (p.x < minP.x) minP.x = p.x;
      if (p.y < minP.y) minP.y = p.y;
      if (p.z < minP.z) minP.z = p.z;
      if (p.x > maxP.x) maxP.x = p.x;
      if (p.y > maxP.y) maxP.y = p.y;
      if (p.z > maxP.z) maxP.z = p.z;
    }
    const center = vLerp(minP, maxP, 0.5);
    let radius = 0;
    for (const b of boxes) {
      const cardHalf = Math.hypot(b.w, b.h) * 0.5;
      const d = vLen(vSub(b.pos, center)) + cardHalf;
      if (d > radius) radius = d;
    }
    if (radius < 1) radius = 1;
    return { center: center, radius: radius };
  }

  function computeLayout3D() {
    const nodes = state.nodes || [];
    const byId = new Map();
    for (const n of nodes) byId.set(n.id, n);
    const cmp = (a, b) => (a.order_index - b.order_index) || (a.created_at - b.created_at) || String(a.id).localeCompare(String(b.id));
    const activePath = new Set();
    {
      let cur = byId.get(state.activeNodeId);
      const seen = new Set();
      while (cur && !seen.has(cur.id)) {
        seen.add(cur.id);
        activePath.add(cur.id);
        cur = (cur.parent_id && byId.has(cur.parent_id)) ? byId.get(cur.parent_id) : null;
      }
    }
    if (!nodes.length) {
      return { rootId: '', nodes: [], byId: new Map(), edges: [], activePath: activePath, center: v3(0, 0, 0), radius: 1 };
    }
    let root = nodes.find((n) => n.kind === 'root') || nodes[0];

    const children = new Map();
    for (const n of nodes) {
      if (n.id === root.id) continue;
      let pid = n.parent_id;
      if (!pid || !byId.has(pid) || pid === n.id) pid = root.id;
      if (!children.has(pid)) children.set(pid, []);
      children.get(pid).push(n);
    }
    for (const arr of children.values()) arr.sort(cmp);

    const exCounts = state.exerciseCounts || {};
    const stats = new Map();
    const visited = new Set();
    const zeroStats = () => ({ forks: 0, ex: 0, chapters: 0, mastered: 0, leaves: 0 });
    const walk = (id) => {
      if (visited.has(id)) return stats.get(id) || zeroStats();
      visited.add(id);
      const n = byId.get(id);
      if (!n) return zeroStats();
      const st = zeroStats();
      st.ex = exCounts[id] || 0;
      let hasSectionChild = false;
      const kids = children.get(id) || [];
      for (const ch of kids) {
        if (ch.kind === 'section') hasSectionChild = true;
        const cs = walk(ch.id);
        st.forks += (ch.kind === 'fork' ? 1 : 0) + cs.forks;
        st.ex += cs.ex;
        st.chapters += cs.chapters;
        st.mastered += cs.mastered;
        st.leaves += cs.leaves;
      }
      if (n.kind === 'chapter') st.chapters++;
      if (n.kind === 'section' || (n.kind === 'chapter' && !hasSectionChild)) {
        st.leaves++;
        if (n.learn_status === 'mastered') st.mastered++;
      }
      if (st.forks < 0) st.forks = 0;
      stats.set(id, st);
      return st;
    };
    walk(root.id);

    const collapsed = state.treeCollapsed || new Set();
    const boxes = [];
    const boxById = new Map();

    const place = (n, pos, depth, chapterOrdinal) => {
      const sz = cardSizeFor(n);
      const st = stats.get(n.id) || zeroStats();
      const kids = children.get(n.id) || [];
      const box = {
        node: n,
        pos: pos,
        w: sz.w,
        h: sz.h,
        depth: depth,
        chapterOrdinal: chapterOrdinal,
        hasChildren: kids.length > 0,
        collapsed: collapsed.has(n.id),
        directChildren: kids.length,
        forkCount: st.forks,
        directExerciseCount: exCounts[n.id] || 0,
        exerciseCount: st.ex,
        chapterCount: st.chapters,
        masteredCount: st.mastered,
        totalLeafCount: st.leaves,
        onActivePath: activePath.has(n.id),
        isActive: state.activeNodeId === n.id,
      };
      boxes.push(box);
      boxById.set(n.id, box);
      return box;
    };

    place(root, v3(0, 0, 0), 0, 0);

    const placeSubtree = (n, pos, outDir, depth, ordinal) => {
      place(n, pos, depth, ordinal);
      if (collapsed.has(n.id)) return;
      const kids = children.get(n.id) || [];
      if (!kids.length) return;
      let od = vNorm(outDir);
      if (vLen(od) < 0.5) od = { x: 1, y: 0, z: 0 };
      const tangent = { x: -od.z, y: 0, z: od.x };
      const k = kids.length;
      const half = (k - 1) / 2;
      const maxT = Math.max(half, 1);
      let baseDist = FORK_STEP, arc = 0, lane = FORK_LANE, droop = FORK_DROOP;
      if (n.kind === 'chapter') {
        baseDist = SEC_BASE_DIST;
        arc = SEC_ARC;
        lane = SEC_LANE;
        droop = SEC_DROOP;
      }
      for (let j = 0; j < k; j++) {
        const ch = kids[j];
        const t = j - half;
        const u = t / maxT;
        const out = baseDist + (1 - u * u) * arc;
        const lateral = t * lane;
        const vertical = -u * u * droop;
        const childPos = vAdd(vAdd(vAdd(pos, vScale(od, out)), vScale(tangent, lateral)), { x: 0, y: vertical, z: 0 });
        placeSubtree(ch, childPos, od, depth + 1, ordinal);
      }
    };

    if (!collapsed.has(root.id)) {
      const rootKids = children.get(root.id) || [];
      const n = rootKids.length;
      const spreadY = 64 + 20 * Math.sqrt(n);
      const baseR = 238 + 16 * Math.sqrt(n);
      let chapterOrd = 0;
      for (let i = 0; i < n; i++) {
        const ch = rootKids[i];
        const t = n > 1 ? i / (n - 1) : 0.5;
        const y = spreadY * (1 - 2 * t);
        const theta = i * GOLDEN_ANGLE + PHASE;
        const r = baseR * (0.9 + 0.1 * (i % 2));
        const pos = { x: Math.cos(theta) * r, y: y, z: Math.sin(theta) * r };
        const outDir = { x: Math.cos(theta), y: 0, z: Math.sin(theta) };
        let ordinal = 0;
        if (ch.kind === 'chapter') {
          chapterOrd++;
          ordinal = chapterOrd;
        }
        placeSubtree(ch, pos, outDir, 1, ordinal);
      }
    }

    const edges = [];
    for (const box of boxes) {
      if (box.node.id === root.id) continue;
      let pid = box.node.parent_id;
      if (!pid || !boxById.has(pid)) pid = root.id;
      const parent = boxById.get(pid);
      if (!parent) continue;
      edges.push(buildEdge3D(parent, box));
    }

    const bounds = bounds3D(boxes);
    return {
      rootId: root.id,
      nodes: boxes,
      byId: boxById,
      edges: edges,
      activePath: activePath,
      center: bounds.center,
      radius: bounds.radius,
    };
  }

  /* ----------------------------------------------------------------------- */
  /* Camera + projection                                                     */
  /* ----------------------------------------------------------------------- */
  function normalizeCamera(cam) {
    const c = cam || {};
    return {
      yaw: c.yaw || 0,
      pitch: clampPitch(c.pitch || 0),
      dist: clampDist(c.dist || 1200),
      target: c.target ? { x: c.target.x, y: c.target.y, z: c.target.z } : v3(0, 0, 0),
      fov: c.fov > 0 ? c.fov : FOV,
      near: c.near > 0 ? c.near : NEAR,
    };
  }
  function cloneCam(cam) {
    return {
      yaw: cam.yaw,
      pitch: clampPitch(cam.pitch),
      dist: clampDist(cam.dist),
      target: { x: cam.target.x, y: cam.target.y, z: cam.target.z },
      fov: cam.fov > 0 ? cam.fov : FOV,
      near: cam.near > 0 ? cam.near : NEAR,
    };
  }
  function cameraFrame(cam, viewW, viewH) {
    cam = normalizeCamera(cam);
    const cp = Math.cos(cam.pitch);
    const sp = Math.sin(cam.pitch);
    const sy = Math.sin(cam.yaw);
    const cy = Math.cos(cam.yaw);
    const offset = { x: cp * sy, y: sp, z: cp * cy };
    const pos = vAdd(cam.target, vScale(offset, cam.dist));
    const fwd = vScale(offset, -1);
    let right = vNorm(vCross(fwd, { x: 0, y: 1, z: 0 }));
    if (vLen(right) < 0.5) right = { x: 1, y: 0, z: 0 };
    const up = vNorm(vCross(right, fwd));
    const focal = (viewH / 2) / Math.tan(cam.fov / 2);
    return { pos: pos, right: right, up: up, fwd: fwd, focal: focal, viewW: viewW, viewH: viewH, near: cam.near, cam: cam };
  }

  function projectPoint(frame, p) {
    const rel = vSub(p, frame.pos);
    const z = vDot(rel, frame.fwd);
    if (z <= frame.near) return { ok: false, x: 0, y: 0, depth: z, scale: 0 };
    const x = vDot(rel, frame.right);
    const y = vDot(rel, frame.up);
    const scale = frame.focal / z;
    return {
      ok: true,
      x: frame.viewW / 2 + x * scale,
      y: frame.viewH / 2 - y * scale,
      depth: z,
      scale: scale,
    };
  }

  function fitCamera3D(layout, viewW, viewH, yaw, pitch) {
    if (!(viewW > 0)) viewW = 960;
    if (!(viewH > 0)) viewH = 540;
    const halfV = FOV / 2;
    const aspect = viewW / viewH;
    const halfH = Math.atan(Math.tan(halfV) * aspect);
    let half = Math.min(halfV, halfH) * 0.84;
    if (half < 0.12) half = 0.12;
    let radius = layout.radius || 1;
    if (radius < 180) radius = 180;
    const dist = clampDist(radius / Math.sin(half));
    return {
      yaw: yaw,
      pitch: clampPitch(pitch),
      dist: dist,
      target: { x: layout.center.x, y: layout.center.y, z: layout.center.z },
      fov: FOV,
      near: NEAR,
    };
  }

  function fogAtDepth(depth, camDist, radius) {
    if (!(radius > 0)) radius = 1;
    const near = camDist - radius * 0.55;
    const far = camDist + radius * 0.85;
    if (far <= near) return 0;
    return globalClamp((depth - near) / (far - near), 0, 1);
  }

  function lerp2(x0, y0, x1, y1, t) { return [x0 + (x1 - x0) * t, y0 + (y1 - y0) * t]; }

  function snapRectEdge(cx, cy, halfW, halfH, dx, dy) {
    if (halfW < 1) halfW = 1;
    if (halfH < 1) halfH = 1;
    if (dx === 0 && dy === 0) return { x: cx, y: cy };
    let tx = Infinity;
    let ty = Infinity;
    if (dx !== 0) tx = halfW / Math.abs(dx);
    if (dy !== 0) ty = halfH / Math.abs(dy);
    const t = Math.min(tx, ty);
    return { x: cx + dx * t, y: cy + dy * t };
  }

  function projectLayout(layout, cam, viewW, viewH) {
    cam = normalizeCamera(cam);
    const res = { viewW: viewW, viewH: viewH, camera: cam, nodes: [], byId: new Map(), edges: [] };
    if (!(viewW > 0) || !(viewH > 0)) return res;
    const frame = cameraFrame(cam, viewW, viewH);
    for (const box of layout.nodes) {
      const pr = projectPoint(frame, box.pos);
      if (!pr.ok) continue;
      const pn = {
        box: box,
        x: pr.x,
        y: pr.y,
        w: box.w * pr.scale,
        h: box.h * pr.scale,
        depth: pr.depth,
        scale: pr.scale,
        fog: fogAtDepth(pr.depth, cam.dist, layout.radius),
      };
      res.nodes.push(pn);
      res.byId.set(box.node.id, pn);
    }
    res.nodes.sort((a, b) => b.depth - a.depth);
    for (const e of layout.edges) {
      const pf = res.byId.get(e.fromId);
      const pt = res.byId.get(e.toId);
      if (!pf || !pt) continue;
      let c1x, c1y, c2x, c2y;
      const p1 = projectPoint(frame, e.ctrl1);
      if (!p1.ok) { const l = lerp2(pf.x, pf.y, pt.x, pt.y, 1 / 3); c1x = l[0]; c1y = l[1]; } else { c1x = p1.x; c1y = p1.y; }
      const p2 = projectPoint(frame, e.ctrl2);
      if (!p2.ok) { const l = lerp2(pf.x, pf.y, pt.x, pt.y, 2 / 3); c2x = l[0]; c2y = l[1]; } else { c2x = p2.x; c2y = p2.y; }
      const f = snapRectEdge(pf.x, pf.y, pf.w / 2, pf.h / 2, c1x - pf.x, c1y - pf.y);
      const t = snapRectEdge(pt.x, pt.y, pt.w / 2, pt.h / 2, c2x - pt.x, c2y - pt.y);
      const depth = (pf.depth + pt.depth) / 2;
      res.edges.push({
        edge: e,
        fromX: f.x, fromY: f.y,
        toX: t.x, toY: t.y,
        ctrl1X: c1x, ctrl1Y: c1y,
        ctrl2X: c2x, ctrl2Y: c2y,
        depth: depth,
        fog: fogAtDepth(depth, cam.dist, layout.radius),
      });
    }
    res.edges.sort((a, b) => b.depth - a.depth);
    return res;
  }

  function pointInRect(x, y, rx, ry, rw, rh) {
    return x >= rx && x <= rx + rw && y >= ry && y <= ry + rh;
  }
  function hitTest(proj, x, y) {
    if (!proj) return null;
    for (let i = proj.nodes.length - 1; i >= 0; i--) {
      const pn = proj.nodes[i];
      if (pointInRect(x, y, pn.x - pn.w / 2, pn.y - pn.h / 2, pn.w, pn.h)) return pn;
    }
    return null;
  }
  function toggleRect(pn) {
    if (!pn.box.hasChildren) return null;
    const size = TOGGLE_SIZE * pn.scale;
    return {
      x: pn.x + pn.w / 2 - (TOGGLE_SIZE + 10) * pn.scale,
      y: pn.y - size / 2,
      w: size,
      h: size,
    };
  }
  function hitTestToggle(proj, x, y) {
    const pn = hitTest(proj, x, y);
    if (!pn) return null;
    const tr = toggleRect(pn);
    if (tr && pointInRect(x, y, tr.x, tr.y, tr.w, tr.h)) return pn;
    return null;
  }

  /* ----------------------------------------------------------------------- */
  /* Runtime state                                                           */
  /* ----------------------------------------------------------------------- */
  const RT = {
    raf: 0,
    cursor: null,
    curInit: false,
    velYaw: 0,
    velPitch: 0,
    courseId: '',
    prevVisible: null,
    appearing: new Map(),
    drag: null,
    pointers: new Map(),
    pinch: null,
    suppressClick: false,
    lastFrameMs: 0,
    lastW: 0,
    lastH: 0,
    canvas: null,
    viewport: null,
    host: null,
    card: null,
    orbitBtn: null,
    zoomEl: null,
    zoomText: '',
    proj: null,
    lastCardKey: '',
    lastClick: null,
    disposers: [],
    themeObserver: null,
  };

  function camState() {
    if (!state.tree3DCam) {
      state.tree3DCam = {
        yaw: DEFAULT_YAW, pitch: DEFAULT_PITCH, dist: 1200,
        tx: 0, ty: 0, tz: 0, fitDist: 0,
      };
    }
    return state.tree3DCam;
  }
  function goalCamera() {
    const c = camState();
    return normalizeCamera({
      yaw: c.yaw,
      pitch: c.pitch,
      dist: c.dist,
      target: { x: c.tx, y: c.ty, z: c.tz },
      fov: FOV,
      near: NEAR,
    });
  }
  function setGoalCamera(cam) {
    const c = camState();
    c.yaw = cam.yaw;
    c.pitch = cam.pitch;
    c.dist = cam.dist;
    c.tx = cam.target.x;
    c.ty = cam.target.y;
    c.tz = cam.target.z;
  }
  function currentCamera() {
    if (RT.curInit && RT.cursor) return normalizeCamera(RT.cursor);
    return goalCamera();
  }
  function resetGoalsToDefault() {
    const c = camState();
    c.yaw = DEFAULT_YAW;
    c.pitch = DEFAULT_PITCH;
    c.dist = 1200;
    c.tx = 0;
    c.ty = 0;
    c.tz = 0;
    c.fitDist = 0;
  }
  function viewportSize() {
    if (RT.viewport) {
      const r = RT.viewport.getBoundingClientRect();
      const w = Math.round(r.width);
      const h = Math.round(r.height);
      if (w > 1 && h > 1) return { w: w, h: h };
    }
    return { w: 0, h: 0 };
  }
  function applyFit(yaw, pitch, snap, layout, w, h) {
    const L = layout || computeLayout3D();
    if (!L.nodes.length) return null;
    let vw = w, vh = h;
    if (!(vw > 1 && vh > 1)) {
      const size = viewportSize();
      vw = size.w > 1 ? size.w : 960;
      vh = size.h > 1 ? size.h : 540;
    }
    const fit = fitCamera3D(L, vw, vh, yaw, pitch);
    camState().fitDist = fit.dist;
    setGoalCamera(fit);
    RT.velYaw = 0;
    RT.velPitch = 0;
    if (snap) {
      RT.cursor = cloneCam(fit);
      RT.curInit = true;
    }
    return fit;
  }
  function zoomPercent() {
    const c = camState();
    if (!(c.dist > 0)) return 100;
    const base = c.fitDist > 0 ? c.fitDist : 1200;
    return globalClamp(Math.round(base / c.dist * 100), 1, 999);
  }
  function updateOrbitButton() {
    if (!RT.orbitBtn) return;
    RT.orbitBtn.classList.toggle('active', !!state.tree3DOrbit);
    RT.orbitBtn.setAttribute('aria-pressed', state.tree3DOrbit ? 'true' : 'false');
  }
  function updateZoomLabel() {
    const txt = zoomPercent() + '%';
    if (RT.zoomEl && RT.zoomText !== txt) {
      RT.zoomText = txt;
      RT.zoomEl.textContent = txt;
    }
  }

  /* ----------------------------------------------------------------------- */
  /* Loop scheduling                                                         */
  /* ----------------------------------------------------------------------- */
  function kick() {
    if (!RT.canvas || !RT.canvas.isConnected) return;
    if (!RT.raf) RT.raf = requestAnimationFrame(frame);
  }

  function cleanup() {
    if (RT.raf) {
      cancelAnimationFrame(RT.raf);
      RT.raf = 0;
    }
    for (const fn of RT.disposers) {
      try { fn(); } catch (err) { /* ignore */ }
    }
    RT.disposers = [];
    RT.canvas = null;
    RT.viewport = null;
    RT.host = null;
    RT.card = null;
    RT.orbitBtn = null;
    RT.zoomEl = null;
    RT.zoomText = '';
    RT.proj = null;
    RT.drag = null;
    RT.pinch = null;
    RT.pointers.clear();
    RT.lastCardKey = '';
  }

  /* ----------------------------------------------------------------------- */
  /* Drawing                                                                 */
  /* ----------------------------------------------------------------------- */
  function roundRectPath(ctx, x, y, w, h, r) {
    r = Math.max(0, Math.min(r, w / 2, h / 2));
    ctx.beginPath();
    ctx.moveTo(x + r, y);
    ctx.lineTo(x + w - r, y);
    ctx.arcTo(x + w, y, x + w, y + r, r);
    ctx.lineTo(x + w, y + h - r);
    ctx.arcTo(x + w, y + h, x + w - r, y + h, r);
    ctx.lineTo(x + r, y + h);
    ctx.arcTo(x, y + h, x, y + h - r, r);
    ctx.lineTo(x, y + r);
    ctx.arcTo(x, y, x + r, y, r);
    ctx.closePath();
  }

  function drawFloorGrid(ctx, pal, layout, frame, cam, w, h) {
    if (!(w > 0) || !(h > 0) || !layout.nodes.length) return;
    let minY = 0;
    for (const b of layout.nodes) {
      const y = b.pos.y - b.h / 2;
      if (y < minY) minY = y;
    }
    const floorY = minY - 110;
    const radius = Math.max(layout.radius || 1, 320);
    const step = 180;
    const cells = globalClamp(Math.ceil(radius / step * 1.18), 3, 8);
    const extent = step * cells;
    const cx = layout.center.x;
    const cz = layout.center.z;
    const lineCol = withAlpha(pal.grid, pal.grid.a * 0.62);
    const dotCol = withAlpha(pal.grid, 0.95);
    const fogNear = cam.dist - layout.radius * 0.55;
    const fogFar = cam.dist + layout.radius * 0.85;
    const project = (x, z) => projectPoint(frame, { x: x, y: floorY, z: z });

    ctx.save();
    ctx.lineWidth = 1;
    ctx.strokeStyle = rgba(lineCol);
    ctx.beginPath();
    for (let i = -cells; i <= cells; i++) {
      const off = i * step;
      let a = project(cx - extent, cz + off);
      let b = project(cx + extent, cz + off);
      if (a.ok && b.ok) { ctx.moveTo(a.x, a.y); ctx.lineTo(b.x, b.y); }
      a = project(cx + off, cz - extent);
      b = project(cx + off, cz + extent);
      if (a.ok && b.ok) { ctx.moveTo(a.x, a.y); ctx.lineTo(b.x, b.y); }
    }
    ctx.stroke();

    for (let i = -cells; i <= cells; i++) {
      const gx = cx + i * step;
      for (let j = -cells; j <= cells; j++) {
        const gz = cz + j * step;
        const pr = project(gx, gz);
        if (!pr.ok) continue;
        if (pr.x < -24 || pr.x > w + 24 || pr.y < -24 || pr.y > h + 24) continue;
        let col = dotCol;
        if (fogFar > fogNear) {
          const t = globalClamp((pr.depth - fogNear) / (fogFar - fogNear), 0, 1);
          col = mixCol(dotCol, pal.bg, t * 0.72);
        }
        const d = globalClamp(1.9 * pr.scale, 1.1, 2.2);
        ctx.fillStyle = rgba(col);
        ctx.beginPath();
        ctx.arc(pr.x, pr.y, d / 2, 0, Math.PI * 2);
        ctx.fill();
      }
    }
    ctx.restore();
  }

  function drawEdge(ctx, pe, pal) {
    let col = pal.edge;
    let width = 1.5;
    if (pe.edge.isFork) {
      col = pal.forkEdge;
      width = 1.3;
    }
    if (pe.edge.onActivePath) {
      col = pal.accent;
      width = 2.2;
    }
    col = fade(col, pal, pe.fog, 1);
    ctx.save();
    ctx.strokeStyle = rgba(col);
    ctx.fillStyle = rgba(col);
    ctx.lineWidth = width;
    ctx.lineCap = 'round';
    ctx.lineJoin = 'round';
    if (pe.edge.isFork && !pe.edge.onActivePath) ctx.setLineDash([6, 5]);
    else ctx.setLineDash([]);
    ctx.beginPath();
    ctx.moveTo(pe.fromX, pe.fromY);
    ctx.bezierCurveTo(pe.ctrl1X, pe.ctrl1Y, pe.ctrl2X, pe.ctrl2Y, pe.toX, pe.toY);
    ctx.stroke();
    ctx.setLineDash([]);
    const dotR = (pe.edge.onActivePath ? 3.0 : 2.4) / 2;
    ctx.beginPath();
    ctx.arc(pe.fromX, pe.fromY, dotR, 0, Math.PI * 2);
    ctx.fill();
    ctx.beginPath();
    ctx.arc(pe.toX, pe.toY, dotR, 0, Math.PI * 2);
    ctx.fill();
    ctx.restore();
  }

  function fitText(ctx, text, maxW) {
    if (!(maxW > 0)) return '';
    if (ctx.measureText(text).width <= maxW) return text;
    let s = String(text);
    while (s.length > 1 && ctx.measureText(s + '…').width > maxW) s = s.slice(0, -1);
    return s + '…';
  }

  function drawText(ctx, text, x, top, size, weight, color, maxW) {
    ctx.font = `${weight} ${size}px ${FONT}`;
    let str = String(text == null ? '' : text);
    if (maxW != null) str = fitText(ctx, str, maxW);
    if (!str) return;
    ctx.fillStyle = rgba(color);
    ctx.textAlign = 'left';
    ctx.textBaseline = 'middle';
    ctx.fillText(str, x, top + size * 0.64);
  }

  function drawToggle(ctx, pn, pal, alpha) {
    const box = pn.box;
    if (!box.hasChildren) return;
    const tr = toggleRect(pn);
    if (!tr || tr.w < 6 || tr.h < 6) return;
    const sc = pn.scale;
    const collapsed = box.collapsed;
    const rad = globalClamp(6 * sc, 3, 7);
    const bg = collapsed ? pal.accentSoft : pal.controlBg;
    const fg = collapsed ? pal.accent : pal.textSecondary;
    const border = collapsed ? pal.accentBorder : pal.separator;
    ctx.save();
    roundRectPath(ctx, tr.x, tr.y, tr.w, tr.h, rad);
    ctx.fillStyle = rgba(fade(bg, pal, pn.fog, alpha));
    ctx.fill();
    ctx.lineWidth = 1;
    ctx.strokeStyle = rgba(fade(border, pal, pn.fog, alpha));
    ctx.stroke();
    let glyph = '−';
    let size = 11.5 * sc;
    if (collapsed) {
      glyph = '+' + Math.min(box.directChildren, 99);
      size = 9.5 * sc;
    }
    size = globalClamp(size, 6.5, 12.5);
    ctx.font = `500 ${size}px ${FONT}`;
    const gw = ctx.measureText(glyph).width;
    ctx.fillStyle = rgba(fade(fg, pal, pn.fog, alpha));
    ctx.textAlign = 'left';
    ctx.textBaseline = 'middle';
    ctx.fillText(glyph, tr.x + (tr.w - gw) / 2, tr.y + tr.h / 2 + size * 0.04);
    ctx.restore();
  }

  function drawCard(ctx, pn, pal, hovered, alpha) {
    const box = pn.box;
    const node = box.node;
    const kind = node.kind;
    const sc = pn.scale;
    if (!(sc > 0) || alpha <= 0.01) return;
    const w = pn.w, h = pn.h;
    if (w < 3 || h < 2) return;
    const x = pn.x - w / 2;
    const y = pn.y - h / 2;
    const fog = pn.fog;
    const fc = (c) => fade(c, pal, fog, alpha);

    const pending = !!(node.is_fallback_node || node.gen_status === 'failed');
    let radius = 9 * sc;
    if (kind === 'root') radius = 10 * sc;
    radius = Math.max(2.5, Math.min(radius, h * 0.34));

    // Soft elevation shadow.
    let shCol, shBlur, shOy;
    if (box.isActive) {
      shCol = withAlpha(pal.accent, 0.30);
      shBlur = 14 * sc;
      shOy = 2.5 * sc;
    } else if (hovered) {
      shCol = withAlpha(pal.shadow, Math.min(1, pal.shadow.a * 1.8));
      shBlur = 12 * sc;
      shOy = 3 * sc;
    } else if (kind === 'root') {
      shCol = withAlpha(pal.shadow, Math.min(1, pal.shadow.a * 1.6));
      shBlur = 12 * sc;
      shOy = 3 * sc;
    } else {
      shCol = pal.shadow;
      shBlur = 7 * sc;
      shOy = 1.6 * sc;
    }
    ctx.save();
    ctx.shadowColor = rgba(fc(shCol));
    ctx.shadowBlur = shBlur;
    ctx.shadowOffsetY = shOy;
    const fill = kind === 'root' ? pal.rootBg : pal.card;
    roundRectPath(ctx, x, y, w, h, radius);
    ctx.fillStyle = rgba(fc(fill));
    ctx.fill();
    ctx.restore();

    // Hairline border / active accent.
    let border = pal.separator;
    let bw = 1;
    if (kind === 'root') border = pal.rootBorder;
    if (box.onActivePath) {
      border = pal.accentBorder;
      bw = 1.4;
    }
    if (hovered && !box.isActive) {
      border = pal.hoverBorder;
      bw = 1.25;
    }
    if (box.isActive) {
      border = pal.accent;
      bw = 1.8;
    }
    roundRectPath(ctx, x + bw / 2, y + bw / 2, Math.max(0, w - bw), Math.max(0, h - bw), Math.max(1, radius - bw / 2));
    ctx.lineWidth = bw;
    ctx.strokeStyle = rgba(fc(border));
    ctx.stroke();

    if (sc < 0.26) return;

    const padL = 16 * sc;
    let padR = 14 * sc;
    if (box.hasChildren) padR = (TOGGLE_SIZE + 14) * sc;
    const contentW = w - padL - padR;

    ctx.save();
    roundRectPath(ctx, x, y, w, h, radius);
    ctx.clip();

    if (contentW >= 12 * sc) {
      const dotD = globalClamp(6 * sc, 3, 6.5);
      let dotColor = pal.dotTodo;
      if (node.learn_status === 'mastered') dotColor = pal.dotMastered;
      else if (node.learn_status === 'learning') dotColor = pal.dotLearning;
      if (pending) dotColor = pal.dotPending;
      const metaSize = globalClamp(10 * sc, 7, 11.5);
      const titleText = cleanTitle(node.title);

      if (kind === 'root') {
        const metaText = t('rootOverline');
        const statsText = (box.chapterCount > 0 || box.totalLeafCount > 0)
          ? t('rootStats', box.chapterCount, box.masteredCount, box.totalLeafCount)
          : '';
        const statsSize = globalClamp(9.5 * sc, 6.5, 11);
        const titleSize = globalClamp(15 * sc, 8.5, 18);
        const metaLH = metaSize * 1.32;
        const titleLH = titleSize * 1.32;
        const gap = 6 * sc;
        const totalH = metaLH + gap + titleLH;
        const top = y + (h - totalH) / 2;
        let metaMaxW = contentW;
        let statsDrawn = '';
        let statsW = 0;
        if (statsText && contentW > 118 * sc) {
          ctx.font = `500 ${statsSize}px ${FONT}`;
          const candidate = fitText(ctx, statsText, contentW * 0.64);
          const candW = ctx.measureText(candidate).width;
          if (candW > 0 && contentW - candW - 8 * sc >= 28 * sc) {
            statsDrawn = candidate;
            statsW = candW;
            metaMaxW = contentW - candW - 8 * sc;
          }
        }
        drawText(ctx, metaText, x + padL, top, metaSize, 500, fc(pal.rootMeta), metaMaxW);
        if (statsDrawn) {
          drawText(ctx, statsDrawn, x + w - padR - statsW, top + (metaLH - statsSize * 1.32) / 2, statsSize, 500, fc(pal.rootMeta), null);
        }
        drawText(ctx, titleText, x + padL, top + metaLH + gap, titleSize, 600, fc(pal.rootText), contentW);
      } else if (kind === 'chapter') {
        let accCol = pal.dotTodo;
        if (pending) accCol = pal.dotPending;
        else if (box.isActive) accCol = pal.accent;
        else if (node.learn_status === 'mastered') accCol = pal.dotMastered;
        else if (node.learn_status === 'learning') accCol = pal.dotLearning;
        const barW = Math.max(1.6, 3 * sc);
        roundRectPath(ctx, x + 0.8 * sc, y + 10 * sc, barW, Math.max(0, h - 20 * sc), barW / 2);
        ctx.fillStyle = rgba(fc(accCol));
        ctx.fill();

        const overline = boxMetaLabel(box);
        const pillText = box.directChildren > 0 ? t('sectionsCount', box.directChildren) : '';
        const pillSize = globalClamp(9.5 * sc, 6.5, 11);
        let pillStr = '';
        let pillW = 0;
        if (pillText) {
          ctx.font = `500 ${pillSize}px ${FONT}`;
          pillStr = fitText(ctx, pillText, 64 * sc);
          pillW = ctx.measureText(pillStr).width + 12 * sc;
        }
        const hasProgress = box.directChildren > 0 && box.totalLeafCount > 0;
        const topPad = 12 * sc;
        const bottomReserve = hasProgress ? 19 * sc : 12 * sc;
        const availH = h - topPad - bottomReserve;
        const titleSize = globalClamp(13.5 * sc, 8, 16);
        const metaLH = metaSize * 1.32;
        const titleLH = titleSize * 1.32;
        let metaMaxW = contentW - dotD - 5 * sc;
        if (pillStr) metaMaxW -= pillW + 6 * sc;
        metaMaxW = Math.max(16 * sc, metaMaxW);
        const gap = 5 * sc;
        const blockH = metaLH + gap + titleLH;
        let top = y + topPad + (availH - blockH) / 2;
        if (top < y + 6 * sc) top = y + 6 * sc;

        ctx.beginPath();
        ctx.arc(x + padL + dotD / 2, top + metaLH / 2, dotD / 2, 0, Math.PI * 2);
        ctx.fillStyle = rgba(fc(dotColor));
        ctx.fill();
        drawText(ctx, overline, x + padL + dotD + 5 * sc, top, metaSize, 500, fc(pal.textSecondary), metaMaxW);
        if (pillStr) {
          const pillH = 16 * sc;
          const pillX = x + w - padR - pillW;
          const pillY = top + (metaLH - pillH) / 2;
          roundRectPath(ctx, pillX, pillY, pillW, pillH, 5 * sc);
          ctx.fillStyle = rgba(fc(pal.controlBg));
          ctx.fill();
          drawText(ctx, pillStr, pillX + 6 * sc, pillY + (pillH - pillSize * 1.32) / 2, pillSize, 500, fc(pal.textSecondary), null);
        }
        drawText(ctx, titleText, x + padL, top + metaLH + gap, titleSize, 600, fc(box.isActive ? pal.accent : pal.textPrimary), contentW);
        if (hasProgress) {
          const ratio = globalClamp(box.masteredCount / Math.max(1, box.totalLeafCount), 0, 1);
          const trackW = contentW;
          const trackH = Math.max(1.5, 2.5 * sc);
          const trackY = y + h - 11 * sc;
          roundRectPath(ctx, x + padL, trackY, trackW, trackH, trackH / 2);
          ctx.fillStyle = rgba(fc(pal.controlBg));
          ctx.fill();
          if (ratio > 0) {
            roundRectPath(ctx, x + padL, trackY, trackW * ratio, trackH, trackH / 2);
            ctx.fillStyle = rgba(fc(accCol));
            ctx.fill();
          }
        }
      } else if (kind === 'section') {
        const parts = [t('sectionOverline')];
        if (!pending && node.gen_status === 'done') parts.push(t('alreadyCompiled'));
        if (box.forkCount > 0) parts.push('⎇' + box.forkCount);
        if (box.exerciseCount > 0) parts.push('✎' + box.exerciseCount);
        const titleSize = globalClamp(13 * sc, 8, 15.5);
        const metaLH = metaSize * 1.32;
        const titleLH = titleSize * 1.32;
        const gap = 5 * sc;
        const blockH = metaLH + gap + titleLH;
        const top = y + (h - blockH) / 2;
        ctx.beginPath();
        ctx.arc(x + padL + dotD / 2, top + metaLH / 2, dotD / 2, 0, Math.PI * 2);
        ctx.fillStyle = rgba(fc(dotColor));
        ctx.fill();
        drawText(ctx, parts.join(' · '), x + padL + dotD + 5 * sc, top, metaSize, 500, fc(pal.textTertiary), contentW - dotD - 5 * sc);
        drawText(ctx, titleText, x + padL, top + metaLH + gap, titleSize, 500, fc(box.isActive ? pal.accent : pal.textPrimary), contentW);
      } else {
        // Fork branch: clean solid surface with neutral ⎇ meta.
        const metaText = '⎇ ' + t('forkBranch');
        const titleSize = globalClamp(12.5 * sc, 8, 15);
        const metaLH = metaSize * 1.32;
        const titleLH = titleSize * 1.32;
        const gap = 4 * sc;
        const blockH = metaLH + gap + titleLH;
        const top = y + (h - blockH) / 2;
        ctx.beginPath();
        ctx.arc(x + padL + dotD / 2, top + metaLH / 2, dotD / 2, 0, Math.PI * 2);
        ctx.fillStyle = rgba(fc(dotColor));
        ctx.fill();
        drawText(ctx, metaText, x + padL + dotD + 5 * sc, top, metaSize, 500, fc(pal.textSecondary), contentW - dotD - 5 * sc);
        drawText(ctx, titleText, x + padL, top + metaLH + gap, titleSize, 500, fc(box.isActive ? pal.accent : pal.textPrimary), contentW);
      }
    }
    ctx.restore();

    drawToggle(ctx, pn, pal, alpha);
  }

  /* ----------------------------------------------------------------------- */
  /* Hover / detail card                                                     */
  /* ----------------------------------------------------------------------- */
  function boxMetaLabel(box) {
    const node = box.node;
    switch (node.kind) {
      case 'root': return t('rootOverline');
      case 'chapter':
        return titleHasChapterNumber(node.title) ? kindLabel('chapter') : t('chapterN', box.chapterOrdinal || 1);
      case 'fork': return '⎇ ' + t('forkBranch');
      default: return t('sectionOverline');
    }
  }

  function learnStatusLabel(status) {
    if (status === 'mastered') return t('statusMastered');
    if (status === 'learning') return t('statusLearning');
    return t('statusTodo');
  }

  function buildCardHTML(node, box, interactive) {
    const pending = !!(node.is_fallback_node || node.gen_status === 'failed');
    const status = node.learn_status || 'todo';
    const dotCls = pending ? 'status-pending' : ('status-' + status);
    const summary = String(node.summary || '').trim();
    const quote = !summary ? String(node.quote_text || '').trim() : '';
    const gen = (!pending && node.kind !== 'fork' && node.gen_status === 'done') ? t('alreadyCompiled') : '';
    const stats = [learnStatusLabel(node.learn_status)];
    if (box.forkCount > 0) stats.push(t('forkCountN', box.forkCount));
    if (box.exerciseCount > 0) stats.push(t('exerciseCountN', box.exerciseCount));
    let body = '';
    if (summary) {
      body = `<div class="tree3d-card-summary">${esc(summary)}</div>`;
    } else if (quote) {
      body = `<div class="tree3d-card-summary">${esc(t('quotePrefix') + truncate(quote, 80))}</div>`;
    }
    const actions = interactive
      ? `<div class="tree3d-card-actions">
          <button class="btn small secondary" data-action="open-node" data-node-id="${esc(node.id)}">${esc(t('enterStudy'))}</button>
          <button class="btn small" data-action="new-fork" data-node-id="${esc(node.id)}">${esc(t('newBranch'))}</button>
        </div>`
      : '';
    return `<div class="tree3d-card-head">
        <span class="status-dot ${esc(dotCls)}"></span>
        <span class="tree3d-card-overline">${esc(boxMetaLabel(box))}</span>
        ${gen ? `<span class="tree3d-card-gen">${esc(gen)}</span>` : ''}
      </div>
      <div class="tree3d-card-title">${esc(cleanTitle(node.title))}</div>
      ${body}
      <div class="tree3d-card-meta">${stats.map((s) => `<span>${esc(s)}</span>`).join('')}</div>
      ${actions}`;
  }

  function updateCard(proj, hoverId, detailId, w, h) {
    const card = RT.card;
    if (!card) return;
    const id = hoverId || detailId;
    const pn = (id && proj) ? proj.byId.get(id) : null;
    if (!pn) {
      if (card.style.display !== 'none') card.style.display = 'none';
      return;
    }
    const box = pn.box;
    const node = box.node;
    const interactive = detailId === id;
    const pending = !!(node.is_fallback_node || node.gen_status === 'failed');
    const key = [
      id, interactive ? '1' : '0', node.title || '', node.learn_status || '', node.gen_status || '',
      pending ? 'p' : '', node.summary || '', node.quote_text || '', box.forkCount, box.exerciseCount,
      box.chapterOrdinal || 0, box.chapterCount || 0, box.masteredCount || 0, box.totalLeafCount || 0,
      lang,
    ].join('|');
    if (key !== RT.lastCardKey) {
      RT.lastCardKey = key;
      card.innerHTML = buildCardHTML(node, box, interactive);
      card.classList.toggle('interactive', interactive);
    }
    let left = pn.x - CARD_WIDTH / 2;
    if (w > 0 && left + CARD_WIDTH > w - 16) left = w - CARD_WIDTH - 16;
    if (left < 16) left = 16;
    const top = pn.y - pn.h / 2;
    const bottom = pn.y + pn.h / 2;
    if (top >= 156 || h <= 0) {
      card.style.top = 'auto';
      card.style.bottom = Math.max(8, h - top + CARD_GAP) + 'px';
    } else {
      card.style.bottom = 'auto';
      card.style.top = Math.max(8, bottom + CARD_GAP) + 'px';
    }
    card.style.left = Math.round(left) + 'px';
    card.style.width = CARD_WIDTH + 'px';
    if (card.style.display === 'none') card.style.display = 'flex';
  }

  /* ----------------------------------------------------------------------- */
  /* Frame loop (camera state machine + painter)                             */
  /* ----------------------------------------------------------------------- */
  function frame() {
    RT.raf = 0;
    const canvas = RT.canvas;
    if (!canvas || !canvas.isConnected || !state.tree3D || state.view !== 'tree' || !RT.viewport) return;

    const rect = RT.viewport.getBoundingClientRect();
    const w = Math.round(rect.width);
    const h = Math.round(rect.height);
    if (!(w > 1) || !(h > 1)) return;

    const nowMs = performance.now();
    let dt = RT.lastFrameMs ? (nowMs - RT.lastFrameMs) / 1000 : 0.016;
    if (!(dt > 0)) dt = 0;
    if (dt > 0.05) dt = 0.05;
    RT.lastFrameMs = nowMs;
    RT.lastW = w;
    RT.lastH = h;

    let layout = computeLayout3D();
    let keep = false;

    // Course switch / first entry / explicit refit requests.
    const courseChanged = RT.courseId !== state.activeCourseId;
    if (courseChanged) {
      RT.courseId = state.activeCourseId;
      RT.prevVisible = null;
      RT.appearing.clear();
      state.tree3DDetailId = '';
      state.tree3DHoverId = '';
    }
    const shouldReset = !!state.treeNeedsFit || courseChanged;
    if (shouldReset) {
      state.treeNeedsFit = false;
      state.tree3DOrbit = false;
      updateOrbitButton();
      RT.velYaw = 0;
      RT.velPitch = 0;
    }
    const entry = !RT.curInit || !RT.cursor;
    if (entry) {
      RT.cursor = goalCamera();
      RT.curInit = true;
      if (layout.nodes.length) applyFit(DEFAULT_YAW, DEFAULT_PITCH, true, layout, w, h);
      else resetGoalsToDefault();
      RT.cursor = goalCamera();
    } else if (shouldReset) {
      if (layout.nodes.length) applyFit(DEFAULT_YAW, DEFAULT_PITCH, false, layout, w, h);
      else {
        resetGoalsToDefault();
        RT.cursor = goalCamera();
      }
    }
    const cur = RT.cursor;

    // Slow, dignified auto-orbit.
    const dragging = !!RT.drag;
    const orbitOn = !!state.tree3DOrbit;
    const orbiting = orbitOn && !dragging && !RT.pinch;
    if (orbiting) {
      cur.yaw += dt * ORBIT_SPEED;
      keep = true;
    }

    // Damped inertia after an orbit drag.
    let inertia = !dragging && !orbitOn && (RT.velYaw !== 0 || RT.velPitch !== 0);
    if (inertia) {
      if (dt > 0) {
        cur.yaw += RT.velYaw * dt;
        cur.pitch = clampPitch(cur.pitch + RT.velPitch * dt);
        const decay = Math.exp(-dt * INERTIA_DAMP);
        RT.velYaw *= decay;
        RT.velPitch *= decay;
      }
      if (Math.abs(RT.velYaw) < 0.015 && Math.abs(RT.velPitch) < 0.015) {
        RT.velYaw = 0;
        RT.velPitch = 0;
        inertia = false;
      }
      const c = camState();
      c.yaw = cur.yaw;
      c.pitch = cur.pitch;
      if (inertia) keep = true;
    }

    // Drag edits the camera directly for 1:1 response.
    if (dragging) {
      const c = camState();
      if (RT.drag.pan) {
        cur.target = { x: c.tx, y: c.ty, z: c.tz };
      } else {
        cur.yaw = c.yaw;
        cur.pitch = c.pitch;
      }
    }

    // Ease toward the goal camera.
    if (!dragging && !inertia) {
      const goal = goalCamera();
      let k = 1 - Math.exp(-dt * FROM_DAMP);
      if (k > 0.6) k = 0.6;
      if (orbiting) {
        cur.pitch += (goal.pitch - cur.pitch) * k;
        cur.dist += (goal.dist - cur.dist) * k;
        cur.target = vLerp(cur.target, goal.target, k);
        if (Math.abs(goal.pitch - cur.pitch) > 0.0005 || Math.abs(goal.dist - cur.dist) > 0.05 || vDist(goal.target, cur.target) > 0.03) {
          keep = true;
        }
      } else {
        const dyaw = wrapRad(goal.yaw - cur.yaw);
        const dpitch = goal.pitch - cur.pitch;
        const ddist = goal.dist - cur.dist;
        const dtg = vSub(goal.target, cur.target);
        const converged = Math.abs(dyaw) < 0.0004 && Math.abs(dpitch) < 0.0004 && Math.abs(ddist) < 0.05 && vLen(dtg) < 0.03;
        if (converged) {
          cur.yaw = goal.yaw;
          cur.pitch = goal.pitch;
          cur.dist = goal.dist;
          cur.target = { x: goal.target.x, y: goal.target.y, z: goal.target.z };
        } else {
          cur.yaw += dyaw * k;
          cur.pitch += dpitch * k;
          cur.dist += ddist * k;
          cur.target = vAdd(cur.target, vScale(dtg, k));
          keep = true;
        }
      }
    }
    cur.pitch = clampPitch(cur.pitch);
    cur.dist = clampDist(cur.dist);
    cur.fov = FOV;
    cur.near = NEAR;

    // Project with the current camera.
    const proj = projectLayout(layout, cur, w, h);
    RT.proj = proj;

    // Track newly visible nodes for a gentle sprout animation.
    const firstLayout = RT.prevVisible === null;
    if (firstLayout) RT.prevVisible = new Set();
    const prev = RT.prevVisible;
    const visibleNow = new Set();
    for (const box of layout.nodes) {
      const id = box.node.id;
      visibleNow.add(id);
      if (firstLayout || prev.has(id)) continue;
      if (!box.node.parent_id) continue;
      const parent = layout.byId.get(box.node.parent_id);
      RT.appearing.set(id, { from: parent ? parent.pos : box.pos, start: nowMs });
    }
    for (const id of Array.from(RT.appearing.keys())) {
      if (!visibleNow.has(id)) RT.appearing.delete(id);
    }
    RT.prevVisible = visibleNow;

    // Paint.
    const pal = readPalette();
    const dpr = Math.max(1, Math.min(window.devicePixelRatio || 1, 2.5));
    const bw = Math.max(1, Math.round(w * dpr));
    const bh = Math.max(1, Math.round(h * dpr));
    if (canvas.width !== bw || canvas.height !== bh) {
      canvas.width = bw;
      canvas.height = bh;
    }
    const ctx = canvas.getContext('2d');
    if (!ctx) return;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);
    ctx.fillStyle = rgba(pal.bg);
    ctx.fillRect(0, 0, w, h);

    const camFrame = cameraFrame(cur, w, h);
    drawFloorGrid(ctx, pal, layout, camFrame, cur, w, h);

    const hoverId = state.tree3DHoverId || '';
    const detailId = state.tree3DDetailId || '';
    const edges = proj.edges;
    const nodes = proj.nodes;
    let ei = 0, ni = 0;
    while (ei < edges.length || ni < nodes.length) {
      if (ni >= nodes.length || (ei < edges.length && edges[ei].depth >= nodes[ni].depth)) {
        drawEdge(ctx, edges[ei], pal);
        ei++;
        continue;
      }
      const pn = nodes[ni++];
      const id = pn.box.node.id;
      let drawPn = pn;
      let alpha = 1;
      const anim = RT.appearing.get(id);
      if (anim) {
        const t = (nowMs - anim.start) / 1000 / APPEAR_SECONDS;
        if (t >= 1) {
          RT.appearing.delete(id);
        } else {
          if (t < 0) t = 0;
          const e = 1 - Math.pow(1 - t, 3);
          const fx = pn.x, fy = pn.y;
          let px = fx, py = fy;
          const fromProj = projectPoint(camFrame, anim.from);
          if (fromProj.ok) { px = fromProj.x; py = fromProj.y; }
          const k = 0.55 + 0.45 * e;
          drawPn = {
            box: pn.box,
            x: px + (fx - px) * e,
            y: py + (fy - py) * e,
            w: pn.w * k,
            h: pn.h * k,
            depth: pn.depth,
            scale: pn.scale * k,
            fog: pn.fog,
          };
          alpha = 0.12 + 0.88 * e;
        }
      }
      const rx = drawPn.x - drawPn.w / 2;
      const ry = drawPn.y - drawPn.h / 2;
      if (rx + drawPn.w < -40 || rx > w + 40 || ry + drawPn.h < -40 || ry > h + 40) continue;
      drawCard(ctx, drawPn, pal, id === hoverId || id === detailId, alpha);
    }

    updateCard(proj, hoverId, detailId, w, h);
    updateZoomLabel();

    if (RT.appearing.size > 0) keep = true;
    if (keep) {
      if (!RT.raf) RT.raf = requestAnimationFrame(frame);
    }
  }

  /* ----------------------------------------------------------------------- */
  /* Camera helpers                                                          */
  /* ----------------------------------------------------------------------- */
  function panByPixels(dx, dy) {
    const cam = (RT.curInit && RT.cursor) ? normalizeCamera(RT.cursor) : goalCamera();
    const h = RT.lastH > 1 ? RT.lastH : (viewportSize().h || 540);
    const w = RT.lastW > 1 ? RT.lastW : (viewportSize().w || 960);
    const focal = (h / 2) / Math.tan(FOV / 2);
    if (focal <= 1) return;
    const fr = cameraFrame(cam, w, h);
    const units = cam.dist / focal;
    const delta = vAdd(vScale(fr.right, -dx * units), vScale(fr.up, dy * units));
    const t = vAdd(cam.target, delta);
    const c = camState();
    c.tx = t.x;
    c.ty = t.y;
    c.tz = t.z;
    if (RT.curInit && RT.cursor) RT.cursor.target = { x: t.x, y: t.y, z: t.z };
  }

  function flyTo(nodeId) {
    const layout = computeLayout3D();
    const box = layout.byId.get(nodeId);
    if (!box) return;
    const c = camState();
    c.tx = box.pos.x;
    c.ty = box.pos.y;
    c.tz = box.pos.z;
    const curDist = c.dist;
    let next = Math.min(curDist * 0.62, 940);
    if (curDist < 360) next = curDist;
    else if (next < 360) next = 360;
    c.dist = clampDist(next);
    RT.velYaw = 0;
    RT.velPitch = 0;
  }

  function applyOrbit(on) {
    if (!!state.tree3DOrbit === on) return;
    RT.velYaw = 0;
    RT.velPitch = 0;
    const c = camState();
    if (RT.curInit && RT.cursor) {
      RT.cursor.yaw = wrapRad(RT.cursor.yaw);
      if (on) {
        c.yaw = RT.cursor.yaw;
        c.pitch = RT.cursor.pitch;
      } else {
        c.yaw = RT.cursor.yaw;
      }
    }
    if (on) state.tree3DHoverId = '';
    state.tree3DOrbit = on;
    updateOrbitButton();
    kick();
  }

  /* ----------------------------------------------------------------------- */
  /* Pointer interaction                                                     */
  /* ----------------------------------------------------------------------- */
  function updateHoverFromPoint(p) {
    const proj = RT.proj;
    if (!proj) return;
    let nextId = '';
    if (!hitTestToggle(proj, p.x, p.y)) {
      const hit = hitTest(proj, p.x, p.y);
      if (hit) nextId = hit.box.node.id;
    }
    if ((state.tree3DHoverId || '') !== nextId) {
      state.tree3DHoverId = nextId;
      kick();
    }
  }

  function handleClickAt(x, y) {
    const proj = RT.proj;
    if (!proj) return;
    const toggle = hitTestToggle(proj, x, y);
    if (toggle) {
      const id = toggle.box.node.id;
      if (state.treeCollapsed.has(id)) state.treeCollapsed.delete(id);
      else state.treeCollapsed.add(id);
      RT.lastClick = null;
      return;
    }
    const hit = hitTest(proj, x, y);
    if (hit) {
      const id = hit.box.node.id;
      const now = performance.now();
      const isDouble = !!(RT.lastClick && RT.lastClick.id === id && now - RT.lastClick.t <= 380);
      RT.lastClick = isDouble ? null : { id: id, t: now };
      state.tree3DDetailId = id;
      flyTo(id);
      if (isDouble) {
        if (typeof openNode === 'function') openNode(id);
      } else if (typeof selectNode === 'function') {
        selectNode(id);
      }
      return;
    }
    state.tree3DDetailId = '';
    state.tree3DHoverId = '';
    RT.lastClick = null;
  }

  function attachCanvasEvents(canvas) {
    const on = (el, type, fn, opts) => {
      el.addEventListener(type, fn, opts);
      RT.disposers.push(() => el.removeEventListener(type, fn, opts));
    };
    const localPoint = (e) => {
      const r = canvas.getBoundingClientRect();
      return { x: e.clientX - r.left, y: e.clientY - r.top };
    };

    on(canvas, 'contextmenu', (e) => e.preventDefault());

    on(canvas, 'pointerdown', (e) => {
      if (e.pointerType === 'mouse' && e.button !== 0 && e.button !== 1 && e.button !== 2) return;
      if (e.button === 2) e.preventDefault();
      try { canvas.setPointerCapture(e.pointerId); } catch (err) { /* ignore */ }
      const p = localPoint(e);
      RT.pointers.set(e.pointerId, p);
      if (RT.pointers.size >= 2) {
        RT.drag = null;
        RT.suppressClick = true;
        RT.velYaw = 0;
        RT.velPitch = 0;
        const pts = Array.from(RT.pointers.values());
        const dx = pts[1].x - pts[0].x;
        const dy = pts[1].y - pts[0].y;
        RT.pinch = {
          dist: Math.hypot(dx, dy),
          x: (pts[0].x + pts[1].x) / 2,
          y: (pts[0].y + pts[1].y) / 2,
        };
        state.tree3DHoverId = '';
        canvas.classList.remove('dragging');
        kick();
        return;
      }
      if (RT.pinch) return;
      const pan = e.button === 1 || e.button === 2 || e.shiftKey;
      const c = camState();
      RT.velYaw = 0;
      RT.velPitch = 0;
      if (pan) {
        if (RT.curInit && RT.cursor) {
          c.tx = RT.cursor.target.x;
          c.ty = RT.cursor.target.y;
          c.tz = RT.cursor.target.z;
        }
        RT.drag = {
          pointerId: e.pointerId, pan: true, moved: false,
          startX: p.x, startY: p.y, lastX: p.x, lastY: p.y,
        };
      } else {
        let startYaw, startPitch;
        if (RT.curInit && RT.cursor) {
          if (state.tree3DOrbit) {
            // Bake the orbiting yaw into the goal so the drag edits from here.
            RT.cursor.yaw = wrapRad(RT.cursor.yaw);
            c.yaw = RT.cursor.yaw;
            c.pitch = RT.cursor.pitch;
          }
          startYaw = RT.cursor.yaw;
          startPitch = RT.cursor.pitch;
        } else {
          const goal = goalCamera();
          startYaw = goal.yaw;
          startPitch = goal.pitch;
        }
        RT.drag = {
          pointerId: e.pointerId, pan: false, moved: false,
          startX: p.x, startY: p.y, lastX: p.x, lastY: p.y,
          startYaw: startYaw, startPitch: startPitch,
          lastMoveAt: 0, lastMoveYaw: startYaw, lastMovePitch: startPitch,
        };
      }
      kick();
    });

    on(canvas, 'pointermove', (e) => {
      const p = localPoint(e);
      if (RT.pointers.has(e.pointerId)) RT.pointers.set(e.pointerId, p);
      if (RT.pinch && RT.pointers.size >= 2) {
        const pts = Array.from(RT.pointers.values());
        const dx = pts[1].x - pts[0].x;
        const dy = pts[1].y - pts[0].y;
        const dist = Math.hypot(dx, dy);
        if (dist > 0.01 && RT.pinch.dist > 0.01) {
          const scale = dist / RT.pinch.dist;
          const c = camState();
          c.dist = clampDist(c.dist / scale);
          RT.pinch.dist = dist;
          RT.pinch.x = (pts[0].x + pts[1].x) / 2;
          RT.pinch.y = (pts[0].y + pts[1].y) / 2;
          kick();
        }
        return;
      }
      const drag = RT.drag;
      if (!drag || drag.pointerId !== e.pointerId) {
        if (!RT.pinch && e.pointerType !== 'touch' && !state.tree3DOrbit) {
          updateHoverFromPoint(p);
        }
        return;
      }
      const dx = p.x - drag.startX;
      const dy = p.y - drag.startY;
      if (!drag.moved && dx * dx + dy * dy > 16) {
        drag.moved = true;
        if (state.tree3DHoverId) state.tree3DHoverId = '';
        canvas.classList.add('dragging');
      }
      if (!drag.moved) return;
      if (drag.pan) {
        panByPixels(p.x - drag.lastX, p.y - drag.lastY);
        drag.lastX = p.x;
        drag.lastY = p.y;
        kick();
        return;
      }
      const yaw = drag.startYaw - dx * ORBIT_YAW_GAIN;
      const pitch = clampPitch(drag.startPitch + dy * ORBIT_PITCH_GAIN);
      const c = camState();
      c.yaw = yaw;
      c.pitch = pitch;
      if (RT.curInit && RT.cursor) {
        RT.cursor.yaw = yaw;
        RT.cursor.pitch = pitch;
      }
      const now = performance.now();
      if (drag.lastMoveAt) {
        const dtS = (now - drag.lastMoveAt) / 1000;
        if (dtS > 0.0005 && dtS < 0.25) {
          RT.velYaw = globalClamp((yaw - drag.lastMoveYaw) / dtS, -MAX_YAW_VEL, MAX_YAW_VEL);
          RT.velPitch = globalClamp((pitch - drag.lastMovePitch) / dtS, -MAX_PITCH_VEL, MAX_PITCH_VEL);
        }
      }
      drag.lastMoveAt = now;
      drag.lastMoveYaw = yaw;
      drag.lastMovePitch = pitch;
      kick();
    });

    const endPointer = (e, cancelled) => {
      const p = localPoint(e);
      const hadPointer = RT.pointers.delete(e.pointerId);
      try {
        if (canvas.hasPointerCapture && canvas.hasPointerCapture(e.pointerId)) {
          canvas.releasePointerCapture(e.pointerId);
        }
      } catch (err) { /* ignore */ }
      if (RT.pinch) {
        if (RT.pointers.size < 2) RT.pinch = null;
        return;
      }
      const drag = RT.drag;
      if (drag && drag.pointerId === e.pointerId) {
        RT.drag = null;
        canvas.classList.remove('dragging');
        if (cancelled) {
          RT.velYaw = 0;
          RT.velPitch = 0;
          RT.suppressClick = false;
          kick();
          return;
        }
        if (RT.suppressClick) {
          if (RT.pointers.size === 0) RT.suppressClick = false;
          kick();
          return;
        }
        if (drag.moved) {
          if (drag.pan || state.tree3DOrbit || !drag.lastMoveAt) {
            RT.velYaw = 0;
            RT.velPitch = 0;
          }
          kick();
          return;
        }
        if (drag.pan) return;
        RT.velYaw = 0;
        RT.velPitch = 0;
        handleClickAt(p.x, p.y);
        kick();
        return;
      }
      if (RT.pointers.size === 0 && RT.suppressClick) {
        RT.suppressClick = false;
        kick();
      }
    };
    on(canvas, 'pointerup', (e) => endPointer(e, false));
    on(canvas, 'pointercancel', (e) => endPointer(e, true));

    on(canvas, 'pointerleave', (e) => {
      if (RT.drag || RT.pinch) return;
      if (e.pointerType === 'touch') return;
      if (state.tree3DHoverId) {
        state.tree3DHoverId = '';
        kick();
      }
    });

    on(canvas, 'wheel', (e) => {
      e.preventDefault();
      if (e.deltaY === 0) return;
      if (state.tree3DHoverId) state.tree3DHoverId = '';
      const c = camState();
      const factor = Math.exp(e.deltaY * 0.0012);
      c.dist = clampDist(c.dist * factor);
      kick();
    }, { passive: false });

    on(canvas, 'selectstart', (e) => e.preventDefault());
  }

  /* ----------------------------------------------------------------------- */
  /* Mount / render                                                          */
  /* ----------------------------------------------------------------------- */
  T3D.renderTreeView = function () {
    cleanup();
    const main = document.getElementById('main');
    if (!main) return;
    const orbitActive = !!state.tree3DOrbit;
    main.innerHTML = `<div class="tree-view tree3d-view">
      <div class="tree-toolbar tree3d-toolbar">
        <button class="btn" data-action="tree-expand">${esc(t('treeExpand'))}</button>
        <button class="btn" data-action="tree-collapse">${esc(t('treeCollapse'))}</button>
        <button class="btn" data-action="tree-center">${esc(t('treeCenter'))}</button>
        <button class="btn${orbitActive ? ' active' : ''}" id="tree3d-orbit-btn" data-action="tree-orbit" aria-pressed="${orbitActive ? 'true' : 'false'}">${esc(t('treeOrbit'))}</button>
        <button class="btn" data-action="tree-reset">${esc(t('treeResetView'))}</button>
        <span class="tree-toolbar-sep"></span>
        <button class="btn" data-action="tree-mode-2d">${esc(t('tree2D'))}</button>
        <button class="btn active" data-action="tree-mode-3d">${esc(t('tree3D'))}</button>
        <span class="tree-toolbar-sep"></span>
        <button class="btn tree3d-zoom-btn" data-action="tree-zoom-out">−</button>
        <span class="tree3d-zoom-label" id="tree3d-zoom-label">${zoomPercent()}%</span>
        <button class="btn tree3d-zoom-btn" data-action="tree-zoom-in">+</button>
        <span class="tree-hint">${esc(t('tree3DHint'))}</span>
      </div>
      <div class="tree-viewport tree3d-viewport" id="tree3d-viewport">
        <canvas class="tree3d-canvas" id="tree3d-canvas" aria-label="${esc(t('tree3D'))}"></canvas>
      </div>
      <div class="tree3d-card-host" id="tree3d-card-host"><div class="tree3d-card" style="display:none"></div></div>
    </div>`;

    const canvas = document.getElementById('tree3d-canvas');
    const viewport = document.getElementById('tree3d-viewport');
    const host = document.getElementById('tree3d-card-host');
    if (!canvas || !viewport) return;
    RT.canvas = canvas;
    RT.viewport = viewport;
    RT.host = host;
    RT.card = host ? host.querySelector('.tree3d-card') : null;
    RT.orbitBtn = document.getElementById('tree3d-orbit-btn');
    RT.zoomEl = document.getElementById('tree3d-zoom-label');
    RT.zoomText = zoomPercent() + '%';
    RT.lastW = 0;
    RT.lastH = 0;
    RT.lastFrameMs = 0;
    RT.proj = null;
    RT.lastCardKey = '';
    RT.drag = null;
    RT.pinch = null;
    RT.pointers.clear();
    RT.suppressClick = false;
    RT.cursor = RT.curInit && RT.cursor ? normalizeCamera(RT.cursor) : null;

    attachCanvasEvents(canvas);

    if (typeof ResizeObserver !== 'undefined') {
      const ro = new ResizeObserver(() => kick());
      ro.observe(viewport);
      RT.disposers.push(() => ro.disconnect());
    }
    const onResize = () => kick();
    window.addEventListener('resize', onResize);
    RT.disposers.push(() => window.removeEventListener('resize', onResize));

    kick();
  };

  /* ----------------------------------------------------------------------- */
  /* Public commands (called from app.js actions)                            */
  /* ----------------------------------------------------------------------- */
  T3D.enterMode = function () {
    cleanup();
    RT.cursor = null;
    RT.curInit = false;
    RT.velYaw = 0;
    RT.velPitch = 0;
    RT.appearing.clear();
    RT.prevVisible = null;
    RT.courseId = state.activeCourseId || '';
    RT.lastFrameMs = 0;
    RT.lastW = 0;
    RT.lastH = 0;
    RT.lastClick = null;
    RT.suppressClick = false;
    state.tree3DOrbit = false;
    state.tree3DDetailId = '';
    state.tree3DHoverId = '';
    const c = camState();
    c.yaw = DEFAULT_YAW;
    c.pitch = DEFAULT_PITCH;
    c.dist = 1200;
    c.tx = 0;
    c.ty = 0;
    c.tz = 0;
    c.fitDist = 0;
  };

  T3D.stop = function () {
    cleanup();
  };

  T3D.fitView = function () {
    const layout = computeLayout3D();
    const yaw = (RT.curInit && RT.cursor) ? RT.cursor.yaw : DEFAULT_YAW;
    const pitch = (RT.curInit && RT.cursor) ? RT.cursor.pitch : DEFAULT_PITCH;
    if (layout.nodes.length) applyFit(yaw, pitch, !(RT.curInit && RT.cursor), layout);
    kick();
  };

  T3D.refit = function () {
    T3D.fitView();
  };

  T3D.resetView = function () {
    state.tree3DOrbit = false;
    updateOrbitButton();
    RT.velYaw = 0;
    RT.velPitch = 0;
    const layout = computeLayout3D();
    if (!layout.nodes.length) {
      resetGoalsToDefault();
      if (RT.curInit) RT.cursor = goalCamera();
      kick();
      return;
    }
    if (RT.cursor && RT.curInit) RT.cursor.yaw = wrapRad(RT.cursor.yaw);
    applyFit(DEFAULT_YAW, DEFAULT_PITCH, !(RT.curInit && RT.cursor), layout);
    kick();
  };

  T3D.centerActive = function () {
    const layout = computeLayout3D();
    const box = layout.byId.get(state.activeNodeId) || layout.byId.get(layout.rootId);
    if (!box) return;
    const c = camState();
    c.tx = box.pos.x;
    c.ty = box.pos.y;
    c.tz = box.pos.z;
    kick();
  };

  T3D.toggleOrbit = function () {
    applyOrbit(!state.tree3DOrbit);
  };

  T3D.setOrbit = function (on) {
    applyOrbit(!!on);
  };

  T3D.zoomBy = function (factor) {
    if (!(factor > 0)) return;
    const c = camState();
    c.dist = clampDist(c.dist / factor);
    kick();
  };

  T3D.toggleNode = function (nodeId) {
    if (!nodeId) return;
    if (state.treeCollapsed.has(nodeId)) state.treeCollapsed.delete(nodeId);
    else state.treeCollapsed.add(nodeId);
    kick();
  };

  T3D.getCamera = function () {
    return currentCamera();
  };
  T3D.computeLayout = computeLayout3D;
  T3D.project = projectLayout;
  T3D.isMounted = function () {
    return !!(RT.canvas && RT.canvas.isConnected);
  };

  /* Keep the canvas palette in sync when the global theme flips. */
  if (typeof MutationObserver !== 'undefined' && document.documentElement) {
    RT.themeObserver = new MutationObserver(() => {
      paletteCache = null;
      kick();
    });
    RT.themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
  }
})();
