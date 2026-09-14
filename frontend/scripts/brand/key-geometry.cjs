// Builds the Hearthkey mark as one compound SVG path: a regular-polygon ring
// (the bow) with a shaft and teeth fused to its right side, and the ring's
// hole as a second, reverse-wound subpath. Works in the browser (window.KeyGeometry)
// and in Node (module.exports) so the output can be tested headlessly.
(function (root, factory) {
  if (typeof module === 'object' && module.exports) module.exports = factory();
  else root.KeyGeometry = factory();
})(typeof self !== 'undefined' ? self : this, function () {
  const TAU = Math.PI * 2;
  const fmt = (n) => String(Math.round(n * 100) / 100);
  const sub = (a, b) => ({ x: a.x - b.x, y: a.y - b.y });
  const add = (a, b) => ({ x: a.x + b.x, y: a.y + b.y });
  const mul = (a, k) => ({ x: a.x * k, y: a.y * k });
  const len = (a) => Math.hypot(a.x, a.y);
  const dist = (a, b) => len(sub(a, b));

  const DEFAULTS = {
    sides: 6, rotation: 0, cx: 90, cy: 128,
    radius: 48, stroke: 24, cornerRadius: 12, innerRadius: 4,
    shaftLength: 140, shaftThickness: 24, shaftOffset: -12, tipRadius: 4, joinRadius: 4,
    teeth: 2, toothWidth: 24, toothDepth: 24, toothGap: 12, toothInset: 12, toothRadius: 4,
    background: 'none', bgColor: '#1c1917', tileRadius: 56,
    gradAngle: 90, color1: '#fbbf24', color2: '#f28c4c', color3: '#b8461b', midStop: 0.5,
  };

  function regularPolygon(cx, cy, circumR, sides, rotDeg) {
    const pts = [];
    for (let k = 0; k < sides; k++) {
      const a = (rotDeg * Math.PI) / 180 + (k * TAU) / sides;
      pts.push({ x: cx + circumR * Math.cos(a), y: cy + circumR * Math.sin(a) });
    }
    return pts;
  }

  // Closed polygon -> path with each corner replaced by an arc of the given
  // radius (clamped so neighbouring arcs never overlap). Orientation-agnostic.
  function roundedPath(pts, radii, collect) {
    const P = [], R = [];
    for (let i = 0; i < pts.length; i++) {
      const last = P[P.length - 1];
      if (last && dist(last, pts[i]) < 1e-6) { R[R.length - 1] = Math.max(R[R.length - 1], radii[i]); continue; }
      P.push(pts[i]); R.push(radii[i]);
    }
    while (P.length > 1 && dist(P[0], P[P.length - 1]) < 1e-6) { P.pop(); R.pop(); }
    const n = P.length;
    if (n < 3) return '';
    const segs = [];
    for (let i = 0; i < n; i++) {
      const p0 = P[(i + n - 1) % n], p1 = P[i], p2 = P[(i + 1) % n];
      const e1 = sub(p0, p1), e2 = sub(p2, p1);
      const l1 = len(e1), l2 = len(e2);
      const v1 = mul(e1, 1 / l1), v2 = mul(e2, 1 / l2);
      const theta = Math.acos(Math.max(-1, Math.min(1, v1.x * v2.x + v1.y * v2.y)));
      let r = R[i];
      if (!(r > 0) || theta > Math.PI - 1e-4 || theta < 1e-4) { segs.push({ t1: p1, t2: p1, r: 0, sweep: 0 }); continue; }
      let d = r / Math.tan(theta / 2);
      const dmax = Math.min(l1, l2) / 2;
      if (d > dmax) { d = dmax; r = d * Math.tan(theta / 2); }
      const cross = v1.x * v2.y - v1.y * v2.x;
      const t1 = add(p1, mul(v1, d)), t2 = add(p1, mul(v2, d));
      segs.push({ t1, t2, r, sweep: cross < 0 ? 1 : 0 });
      if (collect) {
        // Sample the arc so the bounding box includes its bulge, not just the tangent points.
        const bis = add(v1, v2); const bl = len(bis);
        const c = add(p1, mul(bis, (r / Math.sin(theta / 2)) / bl));
        const a1 = Math.atan2(t1.y - c.y, t1.x - c.x), a2 = Math.atan2(t2.y - c.y, t2.x - c.x);
        let da = a2 - a1; if (da > Math.PI) da -= TAU; if (da < -Math.PI) da += TAU;
        for (let k = 0; k <= 4; k++) { const a = a1 + (da * k) / 4; collect.push({ x: c.x + r * Math.cos(a), y: c.y + r * Math.sin(a) }); }
      }
    }
    if (collect) segs.forEach((g) => { if (!(g.r > 0)) collect.push(g.t1); });
    let s = 'M' + fmt(segs[0].t1.x) + ' ' + fmt(segs[0].t1.y);
    segs.forEach((g, i) => {
      if (i > 0) s += 'L' + fmt(g.t1.x) + ' ' + fmt(g.t1.y);
      if (g.r > 0) s += 'A' + fmt(g.r) + ' ' + fmt(g.r) + ' 0 0 ' + g.sweep + ' ' + fmt(g.t2.x) + ' ' + fmt(g.t2.y);
    });
    return s + 'Z';
  }

  // Rightmost intersection of the horizontal line y with the polygon outline.
  function rightmostHit(pts, y) {
    let best = null;
    const n = pts.length;
    for (let i = 0; i < n; i++) {
      const p = pts[i], q = pts[(i + 1) % n];
      if (p.y === q.y || (p.y - y) * (q.y - y) > 0) continue;
      const t = (y - p.y) / (q.y - p.y);
      const x = p.x + t * (q.x - p.x);
      if (!best || x > best.x) best = { x, y, edge: i, t };
    }
    return best;
  }

  function build(params) {
    const p = Object.assign({}, DEFAULTS, params);
    const n = Math.max(3, Math.round(p.sides));
    const cosHalf = Math.cos(Math.PI / n);
    const apothem = p.radius * cosHalf;
    const outer = regularPolygon(p.cx, p.cy, (apothem + p.stroke / 2) / cosHalf, n, p.rotation);
    const innerApothem = apothem - p.stroke / 2;

    const yT = p.cy + p.shaftOffset;
    const yB = yT + p.shaftThickness;
    const xEnd = p.cx + p.shaftLength;
    const A = rightmostHit(outer, yB); // where the shaft's bottom edge leaves the bow
    const B = rightmostHit(outer, yT); // where the shaft's top edge leaves the bow

    const pts = [], radii = [];
    const push = (pt, r) => { pts.push(pt); radii.push(r); };

    if (A && B && xEnd > Math.max(A.x, B.x)) {
      // Perimeter parameter of each vertex and of the two hits, so we can walk
      // the long way round the bow from A to B.
      const cum = [0];
      for (let i = 0; i < n; i++) cum.push(cum[i] + dist(outer[i], outer[(i + 1) % n]));
      const per = cum[n];
      const sOf = (h) => cum[h.edge] + h.t * (cum[h.edge + 1] - cum[h.edge]);
      const sA = sOf(A), sB = sOf(B);
      const fwd = ((sB - sA) % per + per) % per;
      push(A, p.joinRadius);
      if (fwd >= per - fwd) {
        for (let k = 1; k <= n; k++) {
          const v = (A.edge + k) % n;
          const dv = ((cum[v] - sA) % per + per) % per;
          if (dv > 1e-9 && dv < fwd - 1e-9) push(outer[v], p.cornerRadius);
        }
      } else {
        const back = per - fwd;
        for (let k = 0; k < n; k++) {
          const v = (A.edge - k + n) % n;
          const dv = ((sA - cum[v]) % per + per) % per;
          if (dv > 1e-9 && dv < back - 1e-9) push(outer[v], p.cornerRadius);
        }
      }
      push(B, p.joinRadius);
    } else {
      // Shaft does not reach the bow: emit the bow alone and the shaft as its own subpath.
      outer.forEach((v) => push(v, p.cornerRadius));
    }

    const shaft = [], shaftR = [];
    const spush = (pt, r) => { shaft.push(pt); shaftR.push(r); };
    spush({ x: xEnd, y: yT }, p.tipRadius);
    spush({ x: xEnd, y: yB }, p.tipRadius);
    const xMin = A && B ? Math.max(A.x, B.x) : p.cx;
    for (let i = 0; i < Math.round(p.teeth); i++) {
      const xr = xEnd - p.toothInset - i * (p.toothWidth + p.toothGap);
      const xl = xr - p.toothWidth;
      if (xl <= xMin + 1e-6 || p.toothDepth <= 0) break;
      spush({ x: xr, y: yB }, p.toothRadius);
      spush({ x: xr, y: yB + p.toothDepth }, p.toothRadius);
      spush({ x: xl, y: yB + p.toothDepth }, p.toothRadius);
      spush({ x: xl, y: yB }, p.toothRadius);
    }

    let d;
    const samples = [];
    if (A && B && xEnd > Math.max(A.x, B.x)) {
      shaft.forEach((pt, i) => push(pt, shaftR[i]));
      d = roundedPath(pts, radii, samples);
    } else {
      const xs = p.cx + apothem;
      d = roundedPath(pts, radii, samples) + roundedPath(
        [{ x: xs, y: yT }].concat(shaft, [{ x: xs, y: yB }]),
        [0].concat(shaftR, [0]), samples);
    }

    if (innerApothem > 0) {
      const inner = regularPolygon(p.cx, p.cy, innerApothem / cosHalf, n, p.rotation).reverse();
      d += roundedPath(inner, inner.map(() => p.innerRadius));
    }

    const bbox = samples.reduce((b, q) => ({
      x1: Math.min(b.x1, q.x), y1: Math.min(b.y1, q.y), x2: Math.max(b.x2, q.x), y2: Math.max(b.y2, q.y),
    }), { x1: Infinity, y1: Infinity, x2: -Infinity, y2: -Infinity });
    return { d, bbox, params: p };
  }

  // Gradient line for a bounding box: angle 0 runs left to right, 90 top to bottom.
  function gradientFor(bbox, angleDeg) {
    const a = (angleDeg * Math.PI) / 180;
    const w = bbox.x2 - bbox.x1, h = bbox.y2 - bbox.y1;
    const cx = (bbox.x1 + bbox.x2) / 2, cy = (bbox.y1 + bbox.y2) / 2;
    const half = (Math.abs(Math.cos(a)) * w + Math.abs(Math.sin(a)) * h) / 2;
    return {
      x1: Math.round((cx - Math.cos(a) * half) * 100) / 100, y1: Math.round((cy - Math.sin(a) * half) * 100) / 100,
      x2: Math.round((cx + Math.cos(a) * half) * 100) / 100, y2: Math.round((cy + Math.sin(a) * half) * 100) / 100,
    };
  }

  // opts.fill: 'gradient' (default) or a CSS colour for a solid mark.
  // opts.tight: viewBox hugs the key (plus opts.pad) and no background is drawn.
  // opts.size: width/height attributes; omit or 0 for none.
  function svg(params, opts) {
    const o = Object.assign({ size: 256, fill: 'gradient', tight: false, pad: 0 }, opts);
    const { d, bbox, params: p } = build(params);
    const g = gradientFor(bbox, p.gradAngle);
    const solid = o.fill !== 'gradient';
    let vb = '0 0 256 256', sizeAttrs = '';
    if (o.tight) {
      const x = bbox.x1 - o.pad, y = bbox.y1 - o.pad, w = bbox.x2 - bbox.x1 + 2 * o.pad, h = bbox.y2 - bbox.y1 + 2 * o.pad;
      vb = [x, y, w, h].map(fmt).join(' ');
      if (o.size) sizeAttrs = ' width="' + fmt((o.size * w) / h) + '" height="' + o.size + '"';
    } else if (o.size) sizeAttrs = ' width="' + o.size + '" height="' + o.size + '"';
    let bg = '';
    if (!o.tight && p.background === 'disc') bg = '  <circle cx="128" cy="128" r="128" fill="' + p.bgColor + '"/>\n';
    else if (!o.tight && p.background === 'tile') bg = '  <rect width="256" height="256" rx="' + fmt(p.tileRadius) + '" fill="' + p.bgColor + '"/>\n';
    const defs = solid ? '' :
      '  <defs>\n' +
      '    <linearGradient id="hk-ember" gradientUnits="userSpaceOnUse" x1="' + g.x1 + '" y1="' + g.y1 + '" x2="' + g.x2 + '" y2="' + g.y2 + '">\n' +
      '      <stop offset="0" stop-color="' + p.color1 + '"/>\n' +
      '      <stop offset="' + fmt(p.midStop) + '" stop-color="' + p.color2 + '"/>\n' +
      '      <stop offset="1" stop-color="' + p.color3 + '"/>\n' +
      '    </linearGradient>\n' +
      '  </defs>\n';
    return '<svg xmlns="http://www.w3.org/2000/svg" viewBox="' + vb + '"' + sizeAttrs + '>\n' + defs + bg +
      '  <path fill-rule="evenodd" fill="' + (solid ? o.fill : 'url(#hk-ember)') + '" d="' + d + '"/>\n' +
      '</svg>\n';
  }

  return { DEFAULTS, build, svg, gradientFor, roundedPath, regularPolygon, fmt };
});
