'use strict';
/* Deskly: движок обоев, эффектов и виджетов. Общий для рабочего стола и для превью в настройках. */
const $esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const clamp = (v, a, b) => Math.max(a, Math.min(b, v));
function rng(seed) { let s = seed >>> 0; return () => { s = (s + 0x6D2B79F5) | 0; let t = Math.imul(s ^ (s >>> 15), 1 | s); t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t; return ((t ^ (t >>> 14)) >>> 0) / 4294967296; }; }
const hsl = (h, s, l, a = 1) => `hsla(${((h % 360) + 360) % 360},${clamp(s, 0, 100)}%,${clamp(l, 0, 100)}%,${a})`;
function mkCanvas(w, h) { const c = document.createElement('canvas'); c.width = Math.max(1, Math.round(w)); c.height = Math.max(1, Math.round(h)); return c; }

/* ---------- Встроенные обои ---------- */
const BUILTIN = [
  { id: 'forest',  name: 'Туманный лес',    p: { base: 'forest', hue: 256, sat: 26, light: 46, fog: 70, seed: 3 } },
  { id: 'pine',    name: 'Зимняя хвоя',     p: { base: 'forest', hue: 212, sat: 34, light: 60, fog: 80, seed: 11 } },
  { id: 'green',   name: 'Изумрудная чаща', p: { base: 'forest', hue: 158, sat: 26, light: 38, fog: 50, seed: 21 } },
  { id: 'aurora',  name: 'Северное сияние', p: { base: 'mountains', hue: 205, sat: 48, light: 20, fog: 25, stars: 80, aurora: 85, seed: 5 } },
  { id: 'dawn',    name: 'Рассвет в горах', p: { base: 'mountains', hue: 325, sat: 48, light: 60, fog: 65, sun: 60, seed: 9 } },
  { id: 'neon',    name: 'Ночной город',    p: { base: 'city', hue: 268, sat: 52, light: 26, fog: 45, stars: 30, moon: 60, seed: 4 } },
  { id: 'rain',    name: 'Город под дождём',p: { base: 'city', hue: 222, sat: 32, light: 32, fog: 80, rain: 70, lightning: 20, seed: 8 } },
  { id: 'sunset',  name: 'Красный закат',   p: { base: 'ocean', hue: 345, sat: 72, light: 48, fog: 15, sun: 100, seed: 2 } },
  { id: 'moonsea', name: 'Лунное море',     p: { base: 'ocean', hue: 228, sat: 42, light: 22, fog: 30, stars: 70, moon: 90, seed: 6 } },
  { id: 'space',   name: 'Глубокий космос', p: { base: 'space', hue: 276, sat: 58, light: 20, fog: 0, stars: 100, meteors: 50, seed: 7 } },
];
function wallById(state, id) {
  return BUILTIN.find(w => w.id === id) || (state.library || []).find(w => w.id === id) || BUILTIN[0];
}
function wallHue(w) { return w.p ? w.p.hue : (w.hue ?? 256); }

/* ---------- Процедурные сцены ---------- */
let _puff;
function puffSprite() {
  if (_puff) return _puff;
  const c = mkCanvas(256, 256), g = c.getContext('2d'), r = rng(99);
  for (let i = 0; i < 46; i++) {
    const a = r() * 6.28, d = Math.pow(r(), 0.7) * 72, x = 128 + Math.cos(a) * d, y = 128 + Math.sin(a) * d * 0.7, R = 22 + r() * 34;
    const gr = g.createRadialGradient(x, y, 0, x, y, R); gr.addColorStop(0, 'rgba(255,255,255,.10)'); gr.addColorStop(1, 'rgba(255,255,255,0)');
    g.fillStyle = gr; g.fillRect(x - R, y - R, 2 * R, 2 * R);
  }
  return _puff = c;
}
function tintSprite(src, color) { const c = mkCanvas(src.width, src.height), g = c.getContext('2d'); g.drawImage(src, 0, 0); g.globalCompositeOperation = 'source-in'; g.fillStyle = color; g.fillRect(0, 0, c.width, c.height); return c; }

function drawPine(g, r, x, base, h, h0, s, l) {
  const w = h * (0.21 + r() * 0.07), top = base - h, n = Math.max(9, Math.round(h / 5.5));
  g.fillStyle = hsl(h0, s, l * 0.55); g.fillRect(x - h * 0.007, top, h * 0.014 + 0.5, h);
  g.lineCap = 'round';
  for (let i = 0; i < n; i++) {
    const t = i / n, y = top + h * (0.015 + t * 0.95), half = w * Math.pow(t, 0.66) * (0.72 + r() * 0.5) + h * 0.006;
    for (let side = -1; side <= 1; side += 2) {
      const k = Math.max(2, Math.round(half / 5));
      for (let j = 0; j < k; j++) {
        const u = (j + r()) / k, len = half * (1 - u * 0.25);
        const x0 = x + side * len * u * 0.5, y0 = y + len * u * 0.16, x1 = x + side * len * (0.55 + 0.45 * u), y1 = y + len * (0.30 + r() * 0.22);
        g.strokeStyle = hsl(h0 + r() * 8 - 4, s, l * (0.55 + r() * 0.62) + (side < 0 ? l * 0.14 : 0) + (1 - t) * l * 0.12);
        g.lineWidth = Math.max(0.9, h * 0.0095 * (0.6 + r()));
        g.beginPath(); g.moveTo(x0, y0); g.quadraticCurveTo((x0 + x1) / 2, y0 + len * 0.05, x1, y1); g.stroke();
      }
    }
  }
}
function ridge(r, w, base, amp, rough) {
  let pts = [0, 0].map(() => (r() - 0.5) * amp), a = amp;
  for (let i = 0; i < 8; i++) { const o = []; for (let j = 0; j < pts.length - 1; j++) { o.push(pts[j], (pts[j] + pts[j + 1]) / 2 + (r() - 0.5) * a); } o.push(pts[pts.length - 1]); pts = o; a *= rough; }
  return pts.map((v, i) => [i / (pts.length - 1) * w, base + v]);
}

class Scene {
  constructor(params) { this.p = Object.assign({ hue: 256, sat: 30, light: 40, fog: 50, stars: 0, moon: 0, sun: 0, aurora: 0, meteors: 0, rain: 0, lightning: 0, seed: 1 }, params); this.meteor = null; this.flash = 0; }
  resize(w, h) { w = Math.round(w); h = Math.round(h); if (this.w === w && this.h === h) return; this.w = w; this.h = h; this.build(); }
  build() {
    const { w, h, p } = this, r = rng(p.seed * 7919), H = p.hue, S = p.sat, L = p.light;
    this.layers = [];
    const sky = this.sky = mkCanvas(w, h), g = sky.getContext('2d'), gr = g.createLinearGradient(0, 0, 0, h);
    if (p.base === 'ocean') { gr.addColorStop(0, hsl(H - 60, S * 0.75, L * 0.62)); gr.addColorStop(0.32, hsl(H - 22, S, L * 0.95)); gr.addColorStop(0.56, hsl(H + 14, S * 1.1, L * 1.2)); gr.addColorStop(1, hsl(H, S, L * 0.3)); }
    else if (p.base === 'space') { gr.addColorStop(0, hsl(H - 30, S, L * 0.22)); gr.addColorStop(1, hsl(H + 20, S, L * 0.4)); }
    else if (p.base === 'mountains') { gr.addColorStop(0, hsl(H - 40, S, L * 0.6)); gr.addColorStop(0.45, hsl(H - 8, S, L)); gr.addColorStop(0.7, hsl(H + 28, S * 1.05, Math.min(88, L * 1.4))); gr.addColorStop(1, hsl(H + 28, S, L)); }
    else { gr.addColorStop(0, hsl(H - 8, S, L * 0.8)); gr.addColorStop(0.5, hsl(H + 6, S, L * 1.18)); gr.addColorStop(1, hsl(H, S, L * 0.8)); }
    g.fillStyle = gr; g.fillRect(0, 0, w, h);
    const starH = p.base === 'space' ? h : h * 0.6;
    this.stars = [];
    for (let i = 0, n = Math.round(p.stars * (p.base === 'space' ? 7 : 3)); i < n; i++) {
      const x = r() * w, y = r() * starH, s = (0.35 + Math.pow(r(), 4) * 1.5) * h / 1080, a = 0.25 + r() * 0.7;
      if (i % 9 === 0) this.stars.push([x, y, s * 1.4, r() * 6.28, 0.6 + r() * 1.6]);
      else { g.fillStyle = `rgba(255,255,255,${a})`; g.beginPath(); g.arc(x, y, s, 0, 6.283); g.fill(); }
    }
    const disc = (x, y, R, core, glow) => { const G = g.createRadialGradient(x, y, R * 0.6, x, y, R * 5); G.addColorStop(0, glow); G.addColorStop(1, 'rgba(0,0,0,0)'); g.fillStyle = G; g.fillRect(0, 0, w, h); g.fillStyle = core; g.beginPath(); g.arc(x, y, R, 0, 6.283); g.fill(); };
    if (p.moon > 0) { const R = h * (0.03 + p.moon / 100 * 0.045), x = w * 0.74, y = h * 0.21; disc(x, y, R, hsl(H, 18, 90), hsl(H, 45, 78, 0.34)); g.save(); g.beginPath(); g.arc(x, y, R, 0, 6.283); g.clip(); for (let i = 0; i < 12; i++) { g.fillStyle = hsl(H, 14, 74, 0.3); g.beginPath(); g.arc(x + (r() - 0.5) * 1.7 * R, y + (r() - 0.5) * 1.7 * R, R * (0.06 + r() * 0.2), 0, 6.283); g.fill(); } g.restore(); }
    if (p.sun > 0) { const R = h * (0.05 + p.sun / 100 * 0.12); disc(w * 0.6, p.base === 'ocean' ? h * 0.43 : h * 0.4, R, hsl(H + 62, 92, 82), hsl(H + 34, 90, 68, 0.5)); }
    const layer = (depth, draw) => { const c = mkCanvas(w * 1.04, h), q = c.getContext('2d'); draw(q, c.width); this.layers.push({ c, depth }); };
    if (p.base === 'forest') {
      const rows = 8;
      for (let i = 0; i < rows; i++) {
        const t = i / (rows - 1);
        layer(t, (q, W) => {
          const baseY = h * (0.36 + t * 0.80), th = h * (0.17 + t * 0.40), slope = (r() - 0.5) * h * 0.10, l = L * (0.80 - t * 0.55), s = S * (1 - t * 0.35);
          const trees = []; const step = th * (0.21 + t * 0.05);
          for (let x = -th * 0.1; x < W + th * 0.1; x += step * (0.45 + r())) trees.push([x, baseY + slope * (x / W - 0.5) + Math.sin(x / W * 7 + i * 1.7) * h * 0.022 + r() * th * 0.12, th * (0.55 + Math.pow(r(), 1.4) * 0.65)]);
          trees.sort((a, b) => a[1] - b[1]);
          const G = q.createLinearGradient(0, baseY - th * 0.2, 0, baseY + th * 0.2); G.addColorStop(0, hsl(H, s, l * 0.6, 0)); G.addColorStop(1, hsl(H, s, l * 0.55)); q.fillStyle = G; q.fillRect(0, baseY - th * 0.2, W, h);
          for (const [x, y, hh] of trees) drawPine(q, r, x, y, hh, H - 14 * t, s, l);
          // дымка у подножия каждого ряда
          q.globalCompositeOperation = 'source-atop'; const F = q.createLinearGradient(0, baseY - th * 0.65, 0, baseY + th * 0.1); const fa = p.fog / 100 * (0.75 - t * 0.62); F.addColorStop(0, hsl(H + 6, S, L * 1.1, 0)); F.addColorStop(1, hsl(H + 6, S, L * 1.1, Math.max(0, fa))); q.fillStyle = F; q.fillRect(0, 0, W, h);
        });
      }
    } else if (p.base === 'mountains') {
      for (let i = 0; i < 5; i++) {
        const t = i / 4;
        layer(t, (q, W) => {
          const by = h * (0.50 + t * 0.30), pts = ridge(r, W, by, h * (0.42 - t * 0.24), 0.52), l = L * (0.92 - t * 0.74) + (1 - t) * 6;
          const G = q.createLinearGradient(0, by - h * 0.25, 0, by + h * 0.25); G.addColorStop(0, hsl(H - 12 * t, S * 0.8, l)); G.addColorStop(1, hsl(H + 14, S, l + (1 - t) * p.fog * 0.22)); q.fillStyle = G;
          q.beginPath(); q.moveTo(0, h); pts.forEach(a => q.lineTo(a[0], a[1])); q.lineTo(W, h); q.fill();
          q.save(); q.clip();
          if (i < 3) for (let j = 1; j < pts.length - 1; j++) { const [x, y] = pts[j]; if (y < by - h * 0.02 && r() > 0.3) { q.fillStyle = hsl(H + 20, S * 0.6, Math.min(92, l + 26), 0.20); q.beginPath(); q.moveTo(x, y); q.lineTo(x - h * 0.012 - r() * h * 0.02, y + h * (0.03 + r() * 0.07)); q.lineTo(x + h * 0.008, y + h * 0.03); q.fill(); } }
          q.restore();
          if (i === 4) for (let x = 0; x < W; x += h * 0.016 * (0.5 + r())) { const k = pts[clamp(Math.round(x / W * (pts.length - 1)), 0, pts.length - 1)][1]; drawPine(q, r, x, k + h * 0.035, h * (0.05 + r() * 0.06), H - 10, S * 0.6, L * 0.2 + 2); }
        });
      }
    } else if (p.base === 'city') {
      for (let i = 0; i < 4; i++) {
        const t = i / 3;
        layer(t, (q, W) => {
          let x = -20; const l = L * (0.95 - t * 0.78);
          while (x < W) {
            const bw = h * (0.05 + r() * 0.06) * (0.7 + t * 0.7), bh = h * (0.22 + Math.pow(r(), 1.7) * 0.42) * (1.12 - t * 0.38), y = h - bh;
            const G = q.createLinearGradient(0, y, 0, h); G.addColorStop(0, hsl(H, S, l)); G.addColorStop(1, hsl(H + 26, S, l + (1 - t) * p.fog * 0.16)); q.fillStyle = G; q.fillRect(x, y, bw, bh);
            if (r() > 0.6) q.fillRect(x + bw * 0.25, y - bh * 0.06, bw * 0.4, bh * 0.07);
            if (r() > 0.72) { q.fillRect(x + bw / 2, y - bh * 0.18, Math.max(1, h * 0.0015), bh * 0.18); q.fillStyle = 'rgba(255,80,90,.9)'; q.beginPath(); q.arc(x + bw / 2, y - bh * 0.18, h * 0.0022, 0, 7); q.fill(); }
            const cw = h * (0.005 + t * 0.0035), chh = cw * 1.35, gp = cw * 0.95, lit = 0.10 + r() * 0.34, wh = r() > 0.25 ? 42 : H + 50;
            for (let yy = y + gp * 2; yy < h - gp; yy += chh + gp) for (let xx = x + gp; xx < x + bw - cw - gp * 0.5; xx += cw + gp) if (r() < lit) { q.fillStyle = hsl(wh, 82, 70, 0.25 + r() * 0.65 * (0.5 + t * 0.5)); q.fillRect(xx, yy, cw, chh); }
            x += bw + (r() > 0.7 ? h * 0.012 : 1);
          }
        });
      }
    } else if (p.base === 'space') {
      const N = tintSprite(puffSprite(), hsl(H, S + 20, 58)), N2 = tintSprite(puffSprite(), hsl(H + 60, S + 20, 60)), N3 = tintSprite(puffSprite(), hsl(H - 50, S + 20, 55));
      g.globalCompositeOperation = 'lighter';
      for (let i = 0; i < 120; i++) { const t = r(), x = t * w * 1.2 - w * 0.1, y = h * (0.78 - t * 0.56) + (r() + r() - 1) * h * 0.34, s = h * (0.2 + r() * 0.6); g.globalAlpha = 0.05 + r() * 0.13; g.save(); g.translate(x, y); g.rotate(r() * 6.28); g.drawImage([N, N, N2, N3][i % 4], -s / 2, -s / 2, s, s); g.restore(); }
      g.globalAlpha = 1; for (let i = 0; i < 900; i++) { const t = r(), x = t * w, y = h * (0.74 - t * 0.48) + (r() + r() + r() - 1.5) * h * 0.2; g.fillStyle = `rgba(255,255,255,${r() * 0.5})`; g.fillRect(x, y, h / 1080, h / 1080); }
      g.globalCompositeOperation = 'source-over';
      const R = h * 0.17, x = w * 0.79, y = h * 0.70, G = g.createRadialGradient(x - R * 0.5, y - R * 0.6, R * 0.1, x, y, R); G.addColorStop(0, hsl(H + 40, S, 72)); G.addColorStop(0.5, hsl(H + 10, S, 36)); G.addColorStop(1, hsl(H, S, 6)); g.fillStyle = G; g.beginPath(); g.arc(x, y, R, 0, 6.283); g.fill();
      g.strokeStyle = hsl(H + 40, S, 78, 0.45); g.save(); g.translate(x, y); g.rotate(-0.35); for (let i = 0; i < 5; i++) { g.lineWidth = h * (0.0012 + (i % 2) * 0.0035); g.beginPath(); g.ellipse(0, 0, R * (1.5 + i * 0.12), R * (0.34 + i * 0.03), 0, -0.25, 3.4); g.stroke(); } g.restore();
    }
    this.fogA = tintSprite(puffSprite(), hsl(H + 8, S * 0.9, Math.min(90, L * 1.35 + 18)));
    this.fog = []; for (let i = 0; i < Math.round(p.fog * 0.2); i++) this.fog.push({ x: r(), y: 0.25 + r() * 0.65, s: 0.5 + r() * 0.8, v: 0.002 + r() * 0.006, a: 0.18 + r() * 0.4, k: Math.floor(r() * Math.max(1, this.layers.length)), ph: r() * 6 });
    this.waves = []; if (p.base === 'ocean') for (let i = 0; i < 420; i++) { const z = Math.pow(r(), 1.7); this.waves.push([r(), z, r() * 6.28, 0.4 + r()]); }
    this.drops = []; for (let i = 0; i < p.rain * 3; i++) this.drops.push([r(), r(), 0.6 + r() * 0.8]);
    if (p.aurora > 0) { this.aur = [0, 1, 2].map(i => ({ h: [H - 60, H - 30, H + 70][i], o: r() * 10, y: 0.22 + i * 0.05, v: 0.05 + r() * 0.06 })); this.auC = mkCanvas(w / 6, h / 6); }
  }
  draw(g, t, mx = 0, my = 0) {
    const { w, h, p } = this;
    g.globalAlpha = 1; g.globalCompositeOperation = 'source-over'; g.drawImage(this.sky, 0, 0);
    for (const s of this.stars) { g.fillStyle = `rgba(255,255,255,${0.35 + 0.6 * Math.abs(Math.sin(t * s[4] * 0.5 + s[3]))})`; g.beginPath(); g.arc(s[0], s[1], s[2], 0, 6.283); g.fill(); }
    if (this.aur && p.aurora) {
      const q = this.auC.getContext('2d'), W = this.auC.width, HH = this.auC.height; q.clearRect(0, 0, W, HH); q.globalCompositeOperation = 'lighter';
      for (const a of this.aur) for (let x = 0; x < W; x += 2) {
        const u = x / W, y = HH * (a.y + 0.11 * Math.sin(u * 5 + t * a.v * 2 + a.o) + 0.05 * Math.sin(u * 13 - t * a.v * 3 + a.o)), l = HH * (0.20 + 0.10 * Math.sin(u * 21 + t * 0.35 + a.o)), al = p.aurora / 100 * (0.32 + 0.24 * Math.sin(u * 9 + t * 0.25 + a.o * 2));
        const G = q.createLinearGradient(0, y - l, 0, y + l * 0.3); G.addColorStop(0, hsl(a.h + 60, 80, 55, 0)); G.addColorStop(0.75, hsl(a.h, 85, 58, Math.max(0, al))); G.addColorStop(1, hsl(a.h, 85, 60, 0)); q.fillStyle = G; q.fillRect(x, y - l, 2, l * 1.3);
      }
      g.globalCompositeOperation = 'lighter'; g.imageSmoothingEnabled = true; g.drawImage(this.auC, 0, 0, w, h); g.globalCompositeOperation = 'source-over';
    }
    if (p.meteors > 0) {
      if (!this.meteor && Math.random() < p.meteors / 100 * 0.012) this.meteor = { x: Math.random() * w, y: Math.random() * h * 0.35, t0: t, a: 0.5 + Math.random() * 0.5 };
      const m = this.meteor; if (m) { const k = (t - m.t0) / 0.9; if (k > 1 || k < 0) this.meteor = null; else { const L = h * 0.2, x = m.x - k * h * 0.6, y = m.y + k * h * 0.34, G = g.createLinearGradient(x, y, x + L, y - L * 0.57); G.addColorStop(0, `rgba(255,255,255,${Math.sin(k * 3.14) * m.a})`); G.addColorStop(1, 'rgba(255,255,255,0)'); g.strokeStyle = G; g.lineWidth = h / 540; g.beginPath(); g.moveTo(x, y); g.lineTo(x + L, y - L * 0.57); g.stroke(); } }
    }
    const fog = k => { for (const f of this.fog) if (f.k === k) { const s = h * f.s, x = ((f.x + t * f.v) % 1.3 - 0.15) * (w + s) - s / 2; g.globalAlpha = f.a * (0.7 + 0.3 * Math.sin(t * 0.13 + f.ph)); g.drawImage(this.fogA, x, h * f.y - s * 0.35, s * 1.7, s * 0.75); } g.globalAlpha = 1; };
    this.layers.forEach((l, i) => { g.drawImage(l.c, -w * 0.02 + mx * w * 0.016 * l.depth, my * h * 0.006 * l.depth); fog(i); });
    if (p.base === 'ocean') {
      const hy = h * 0.55, G = g.createLinearGradient(0, hy, 0, h); G.addColorStop(0, hsl(p.hue + 8, p.sat, p.light * 0.62)); G.addColorStop(0.25, hsl(p.hue - 12, p.sat * 0.8, p.light * 0.34)); G.addColorStop(1, hsl(p.hue - 30, p.sat * 0.7, p.light * 0.12)); g.fillStyle = G; g.fillRect(0, hy, w, h - hy);
      const cx = p.moon > 0 && !p.sun ? 0.74 : 0.6, gh = p.sun ? p.hue + 40 : p.hue;
      for (const [x, z, ph, v] of this.waves) { const y = hy + (h - hy) * z, sp = 0.05 + z * 0.30, xx = cx + (x - 0.5) * 2 * sp + Math.sin(t * 0.5 * v + ph) * 0.012, a = (0.5 + 0.5 * Math.sin(t * v * 1.5 + ph)) * (1 - Math.abs(x - 0.5) * 1.7); if (a <= 0) continue; g.fillStyle = hsl(gh, p.sun ? 92 : 30, 76, a * 0.75); g.beginPath(); g.ellipse(xx * w, y + Math.sin(t * v + ph) * h * 0.004, h * (0.006 + z * 0.04), h * (0.0009 + z * 0.0055), 0, 0, 6.283); g.fill(); }
      g.strokeStyle = hsl(p.hue, p.sat, p.light * 0.9, 0.16); for (let i = 0; i < 26; i++) { const z = Math.pow((i + (t * 0.06) % 1) / 26, 1.9), y = hy + (h - hy) * z; g.lineWidth = 0.5 + z * h * 0.004; g.beginPath(); for (let x = 0; x <= w; x += w / 40) g.lineTo(x, y + Math.sin(x / w * (30 - z * 20) + t * 0.7 + i * 2) * h * 0.007 * (z + 0.1)); g.stroke(); }
      fog(0);
    }
    if (p.rain > 0) { g.strokeStyle = 'rgba(210,222,255,.26)'; g.lineWidth = h / 1080; g.beginPath(); for (const d of this.drops) { const y = ((d[1] + t * d[2] * 1.2) % 1.1) * h, x = ((d[0] - t * 0.05 * d[2]) % 1 + 1) % 1 * w, l = h * 0.035 * d[2]; g.moveTo(x, y); g.lineTo(x - l * 0.08, y + l); } g.stroke(); }
    if (p.lightning > 0) { if (Math.random() < p.lightning / 100 * 0.01) this.flash = 1; if (this.flash > 0.02) { g.fillStyle = `rgba(225,228,255,${this.flash * 0.34})`; g.fillRect(0, 0, w, h); this.flash *= 0.84; } }
    const V = this.vig || (this.vig = (() => { const c = mkCanvas(64, 36), q = c.getContext('2d'), G = q.createRadialGradient(32, 16, 12, 32, 18, 40); G.addColorStop(0, 'rgba(0,0,0,0)'); G.addColorStop(1, 'rgba(0,0,0,.38)'); q.fillStyle = G; q.fillRect(0, 0, 64, 36); return c; })()); g.drawImage(V, 0, 0, w, h);
  }
}
const _thumbs = {};
function sceneThumb(params, w = 384, h = 216) { const k = JSON.stringify(params) + w; if (_thumbs[k]) return _thumbs[k]; const s = new Scene(params); s.resize(w, h); const c = mkCanvas(w, h); s.draw(c.getContext('2d'), 12); return _thumbs[k] = c.toDataURL('image/jpeg', 0.85); }

/* ---------- Сезонные частицы ---------- */
const FX_NAMES = { snow: 'Снег', rain: 'Дождь', sakura: 'Сакура', leaves: 'Листья', fireflies: 'Светлячки' };
function seasonKind() { const m = new Date().getMonth(); return m === 11 || m < 2 ? 'snow' : m < 5 ? 'sakura' : m < 8 ? 'fireflies' : 'leaves'; }
class Particles {
  constructor() { this.a = []; this.key = ''; }
  draw(g, w, h, t, dt, fx) {
    const kind = fx.kind === 'season' ? seasonKind() : fx.kind, S = h / 1080, key = kind + fx.amount + w, sz = (fx.size ?? 50) / 50, wind = (fx.wind ?? 30) / 100;
    if (key !== this.key) { this.key = key; const n = Math.round(fx.amount * { snow: 3, rain: 4.5, sakura: 0.7, leaves: 0.55, fireflies: 0.7 }[kind]); this.a = Array.from({ length: n }, () => ({ x: Math.random(), y: Math.random(), z: 0.3 + Math.random() * 0.7, p: Math.random() * 6.28, r: Math.random() })); }
    g.clearRect(0, 0, w, h);
    for (const o of this.a) {
      if (kind === 'fireflies') { o.x += Math.sin(t * 0.4 + o.p) * dt * 0.012; o.y += Math.cos(t * 0.33 + o.p * 2) * dt * 0.012; const a = Math.max(0, Math.sin(t * (0.6 + o.r) + o.p)), R = 9 * S * sz * o.z, x = o.x * w, y = (0.35 + ((o.y % 1 + 1) % 1) * 0.62) * h, G = g.createRadialGradient(x, y, 0, x, y, R); G.addColorStop(0, `rgba(255,240,150,${a})`); G.addColorStop(0.25, `rgba(255,220,90,${a * 0.5})`); G.addColorStop(1, 'rgba(255,210,70,0)'); g.fillStyle = G; g.fillRect(x - R, y - R, R * 2, R * 2); continue; }
      const vy = { snow: 0.055, rain: 1.35, sakura: 0.06, leaves: 0.075 }[kind];
      o.y += vy * o.z * dt; o.x += (wind * 0.09 * o.z * (kind === 'rain' ? 2 : 1) + (kind === 'rain' ? 0 : Math.sin(t * 0.7 + o.p) * 0.012)) * dt;
      if (o.y > 1.04) { o.y = -0.04; o.x = Math.random(); } if (o.x > 1.03) o.x = -0.03;
      const x = o.x * w, y = o.y * h;
      if (kind === 'snow') { g.fillStyle = `rgba(255,255,255,${0.3 + o.z * 0.6})`; g.beginPath(); g.arc(x, y, (0.7 + o.z * o.r * 3) * S * sz, 0, 6.283); g.fill(); }
      else if (kind === 'rain') { g.strokeStyle = `rgba(200,215,255,${0.12 + o.z * 0.25})`; g.lineWidth = S * sz * o.z * 1.4; g.beginPath(); g.moveTo(x, y); g.lineTo(x + wind * 7 * S, y + 34 * S * o.z); g.stroke(); }
      else { const R = (kind === 'sakura' ? 8 : 12) * S * sz * o.z; g.save(); g.translate(x, y); g.rotate(t * (0.4 + o.r) + o.p); g.scale(1, 0.35 + 0.65 * Math.abs(Math.sin(t * (0.7 + o.r) + o.p))); g.fillStyle = kind === 'sakura' ? hsl(340 + o.r * 14, 82, 84, 0.88) : hsl(12 + o.r * 34, 78, 44 + o.r * 12, 0.92); g.beginPath(); g.moveTo(-R, 0); g.quadraticCurveTo(0, -R * 0.95, R, 0); g.quadraticCurveTo(0, R * 0.95, -R, 0); g.fill(); g.restore(); }
    }
  }
}

/* ---------- Иконки (свои, линейные) ---------- */
const IC = (() => { const s = d => `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">${d}</svg>`; return {
  home: s('<path d="M4 11l8-7 8 7v9h-5v-6H9v6H4z"/>'), wall: s('<rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M3 16l5-5 4 4 3-3 6 5"/><circle cx="15.5" cy="8.5" r="1.3"/>'),
  widgets: s('<rect x="4" y="4" width="7" height="7" rx="1.8"/><rect x="13" y="4" width="7" height="7" rx="1.8"/><rect x="4" y="13" width="7" height="7" rx="1.8"/><rect x="13" y="13" width="7" height="7" rx="3.5"/>'),
  look: s('<rect x="3" y="4" width="18" height="13" rx="2"/><path d="M8 21h8M3 13h18"/>'), fx: s('<path d="M12 3l1.8 5.2L19 10l-5.2 1.8L12 17l-1.8-5.2L5 10l5.2-1.8zM19 16v4M17 18h4"/>'),
  presets: s('<path d="M12 3l9 5-9 5-9-5zM3 12.5l9 5 9-5M3 17l9 5 9-5"/>'), play: s('<path d="M4 20l1-4L16 5l3 3L8 19zM14 7l3 3"/>'), gear: s('<circle cx="12" cy="12" r="3"/><path d="M12 3v3M12 18v3M3 12h3M18 12h3M5.6 5.6l2.1 2.1M16.3 16.3l2.1 2.1M18.4 5.6l-2.1 2.1M7.7 16.3l-2.1 2.1"/>'),
  prev: s('<path d="M18 6v12l-9-6zM6 6v12"/>'), next: s('<path d="M6 6v12l9-6zM18 6v12"/>'), pp: s('<path d="M5 6v12l8-6zM16 6v12M20 6v12"/>'), vol: s('<path d="M4 9.5v5h3.5L12 18V6L7.500 9.5zM15.500 9a4 4 0 010 6M18 6.500a8 8 0 010 11"/>'), mute: s('<path d="M4 9.5v5h3.5L12 18V6L7.500 9.5zM16 9.500l5 5M21 9.500l-5 5"/>'),
  plus: s('<path d="M12 5v14M5 12h14"/>'), clock: s('<circle cx="12" cy="12" r="8.500"/><path d="M12 7v5l3.500 2"/>'), music: s('<path d="M9 18V6l10-2v12"/><circle cx="6.500" cy="18" r="2.500"/><circle cx="16.500" cy="16" r="2.500"/>'), todo: s('<path d="M4 6.500l1.500 1.500L8 5M4 13l1.500 1.500L8 11.500M12 7h8M12 13h8M12 19h8M4 19h3"/>'),
  cal: s('<rect x="4" y="5" width="16" height="15" rx="2.500"/><path d="M4 10h16M8.500 3v4M15.500 3v4"/>'), focus: s('<circle cx="12" cy="13" r="7.500"/><path d="M12 9v4M9.500 2.500h5"/>'), note: s('<path d="M5 4h14v11l-5 5H5zM19 15h-5v5M8.500 9h7M8.500 13h4"/>'), dock: s('<rect x="3" y="8" width="18" height="8" rx="3"/><path d="M8 12h.01M12 12h.01M16 12h.01"/>'),
  bars: s('<path d="M4 14v3M8 9v8M12 5v12M16 10v7M20 13v4M3 21h18"/>'), count: s('<path d="M7 3h10M7 21h10M8 3c0 5 8 5 8 9s-8 4-8 9M16 3c0 5-8 5-8 9s8 4 8 9"/>'), stats: s('<path d="M4 15a8 8 0 1116 0M12 15l4-5"/>'), photo: s('<rect x="4" y="4" width="16" height="16" rx="2"/><path d="M4 17h16"/><circle cx="12" cy="10.500" r="3"/>'),
  trash: s('<path d="M5 7h14M9.500 7V4.500h5V7M7 7l1 13h8l1-13"/>'), search: s('<circle cx="11" cy="11" r="6.500"/><path d="M16 16l4.500 4.500"/>'), snow: s('<path d="M12 3v18M4.200 7.500l15.600 9M19.800 7.500l-15.600 9"/>'), rain: s('<path d="M8 4L5.500 11M14 4l-2.500 7M20 4l-2.500 7M7 14l-2 6M13 14l-2 6M19 14l-2 6"/>'), sakura: s('<circle cx="12" cy="12" r="1.500"/><path d="M12 10.500c-3-3-2-6 0-7 2 1 3 4 0 7zM13.500 11.500c1-4 4-4.500 6-3 0 2-2 4.500-6 3zM13 13.500c4 0 5 3 4 5-2 0-4.500-1.500-4-5zM11 13.500c.5 3.500-2 5-4 5-1-2 0-5 4-5zM10.500 11.500c-4 1.500-6-1-6-3 2-1.500 5-1 6 3z"/>'), leaves: s('<path d="M5 19C4 10 10 4 20 4c0 10-6 16-15 15zM5 19l8-8"/>'), fireflies: s('<circle cx="7" cy="8" r="1.500"/><circle cx="16" cy="6" r="1"/><circle cx="13" cy="14" r="2"/><circle cx="6" cy="17" r="1"/><circle cx="19" cy="17" r="1.500"/>'), season: s('<circle cx="12" cy="12" r="8.500"/><path d="M12 3.500v17M12 12h8.500"/>'),
  game: s('<path d="M7 8h10a5 5 0 014 8c-1.500 2-3 .5-4.500-1.500h-9C6 16.500 4.500 18 3 16a5 5 0 014-8zM8 10.500v3M6.500 12h3M16 11.500h.01"/>'), eye: s('<path d="M3 12s3.500-6 9-6 9 6 9 6-3.500 6-9 6-9-6-9-6zM4 4l16 16"/>'), copy: s('<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V4H4v12h4"/>') }; })();

/* ---------- Виджеты ---------- */
const WTYPES = {
  clock:  { name: 'Часы и дата', desc: 'Крупные, цифровые или стрелочные', ic: 'clock', opt: { style: 'big', lang: 'en', h12: false, sec: false } },
  music:  { name: 'Плеер', desc: 'Что играет и кнопки управления', ic: 'music', opt: { style: 'card' } },
  bars:   { name: 'Эквалайзер', desc: 'Двигается под звук компьютера', ic: 'bars', opt: { style: 'bars', n: 48 } },
  todo:   { name: 'Список дел', desc: 'Отмечай прямо на столе', ic: 'todo', opt: { title: 'Дела', items: [] }, priv: 1 },
  cal:    { name: 'Календарь', desc: 'Месяц и твои события', ic: 'cal', opt: { events: {} }, priv: 1 },
  focus:  { name: 'Фокус-таймер', desc: '25 минут работы, потом перерыв', ic: 'focus', opt: { work: 25, rest: 5 } },
  count:  { name: 'Обратный отсчёт', desc: 'Дни до нужной даты', ic: 'count', opt: { title: 'До Нового года', date: '' } },
  note:   { name: 'Заметка', desc: 'Короткий текст на столе', ic: 'note', opt: { text: 'Текст заметки' }, priv: 1 },
  dock:   { name: 'Док приложений', desc: 'Запуск программ в один клик', ic: 'dock', opt: { apps: [] } },
  volume: { name: 'Громкость', desc: 'Ползунок общей громкости', ic: 'vol', opt: {} },
  stats:  { name: 'Нагрузка ПК', desc: 'Процессор и память', ic: 'stats', opt: {} },
  photo:  { name: 'Фоторамка', desc: 'Картинка из библиотеки обоев', ic: 'photo', opt: { wall: 'dawn' }, priv: 1 },
};
const pad = n => String(n).padStart(2, '0');
const LOC = { en: 'en-GB', ru: 'ru-RU', uk: 'uk-UA' };
const mmss = ms => { const s = Math.max(0, Math.ceil(ms / 1000)); return pad(Math.floor(s / 60)) + ':' + pad(s % 60); };
const dayKey = d => d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate());
function focusLeft(o) { const f = o.run ? o.end - Date.now() : (o.left ?? (o.work || 25) * 60000); return f; }

const WR = {
  clock(w) {
    const o = w.opt, d = new Date(), L = LOC[o.lang] || LOC.en, day = d.toLocaleDateString(L, { weekday: 'long' }), h = d.getHours();
    let tm = o.h12 ? ((h % 12) || 12) + ':' + pad(d.getMinutes()) : pad(h) + ':' + pad(d.getMinutes()); if (o.sec) tm += ':' + pad(d.getSeconds()); if (o.h12) tm += h < 12 ? ' AM' : ' PM';
    const date = pad(d.getDate()) + ' ' + d.toLocaleDateString(L, { month: 'long', day: 'numeric' }).replace(/[\d\s.]+/g, '') + ', ' + d.getFullYear();
    if (o.style === 'digital') return `<div class="ck-d"><b>${tm}</b><span>${$esc(day)}, ${$esc(date)}</span></div>`;
    if (o.style === 'analog') { const m = d.getMinutes(), s = d.getSeconds(); let k = ''; for (let i = 0; i < 60; i++) k += `<line x1="100" y1="${i % 5 ? 7 : 5}" x2="100" y2="${i % 5 ? 10 : 15}" transform="rotate(${i * 6} 100 100)" opacity="${i % 5 ? 0.45 : 1}"/>`; return `<div class="ck-a"><svg viewBox="0 0 200 200" width="230" height="230" stroke="#fff" stroke-linecap="round" fill="none"><g stroke-width="1.8">${k}</g><line x1="100" y1="108" x2="100" y2="54" stroke-width="5" transform="rotate(${(h % 12) * 30 + m / 2} 100 100)"/><line x1="100" y1="110" x2="100" y2="30" stroke-width="3" transform="rotate(${m * 6 + s / 10} 100 100)"/>${o.sec ? `<line x1="100" y1="116" x2="100" y2="24" stroke="var(--ac)" stroke-width="1.5" transform="rotate(${s * 6} 100 100)"/>` : ''}<circle cx="100" cy="100" r="3.500" fill="#fff" stroke="none"/></svg><span>${$esc(day)}</span></div>`; }
    return `<div class="ck-b"><b>${$esc(day)}</b><span>${$esc(date)}</span><i>- ${tm} -</i></div>`;
  },
  music(w, st, lv) {
    const t = lv.title || 'Ничего не играет', a = lv.artist || (lv.title ? '' : 'Включи музыку'), b = `<div class="mbtn"><button data-act="prev">${IC.prev}</button><button data-act="pp">${IC.pp}</button><button data-act="next">${IC.next}</button></div>`;
    const vinyl = s => `<div class="vinyl ${lv.playing ? 'spin' : ''}" style="width:${s}px;height:${s}px"><u></u></div>`;
    if (w.opt.style === 'vinyl') return `<div class="mv">${vinyl(230)}<b>${$esc(t)}</b><span>${$esc(a)}</span>${b}</div>`;
    if (w.opt.style === 'mini') return `<div class="card mm">${vinyl(44)}<div><b>${$esc(t)}</b><span>${$esc(a)}</span></div>${b}</div>`;
    return `<div class="card mc">${vinyl(104)}<div><b>${$esc(t)}</b><span>${$esc(a)}</span>${b}</div></div>`;
  },
  bars(w) { return `<canvas class="viz" width="${w.opt.style === 'ring' ? 360 : 640}" height="${w.opt.style === 'ring' ? 360 : 130}"></canvas>`; },
  todo(w) {
    const it = w.opt.items || [], left = it.filter(i => !i.done).length;
    return `<div class="card td"><h4>${$esc(w.opt.title)} <em>${left ? 'осталось ' + left : 'всё готово'}</em><button data-act="edit" title="Добавить">${IC.plus}</button></h4>${it.slice(0, 9).map((i, n) => `<div class="ti ${i.done ? 'dn' : ''}" data-act="tick" data-i="${n}"><u></u><span>${$esc(i.t)}</span></div>`).join('') || '<p class="mut">Нажми плюс, чтобы добавить дело</p>'}</div>`;
  },
  cal(w, st, lv, v) {
    const now = new Date(), off = v.calOff[w.id] || 0, d = new Date(now.getFullYear(), now.getMonth() + off, 1), y = d.getFullYear(), m = d.getMonth(), first = (d.getDay() + 6) % 7, n = new Date(y, m + 1, 0).getDate(), ev = w.opt.events || {};
    let c = ''; for (let i = 0; i < first; i++) c += '<i></i>'; for (let i = 1; i <= n; i++) { const k = y + '-' + pad(m + 1) + '-' + pad(i); c += `<i class="${k === dayKey(now) ? 'on' : ''} ${ev[k] ? 'ev' : ''}">${i}</i>`; }
    const nx = Object.keys(ev).filter(k => k >= dayKey(now)).sort()[0];
    return `<div class="card cl"><h4><span>${d.toLocaleDateString('ru-RU', { month: 'long' })} <em>${y}</em></span><button data-act="calp">‹</button><button data-act="caln">›</button></h4><div class="cg">${'ПВСЧПСВ'.split('').map(x => `<s>${x}</s>`).join('')}${c}</div><p>${nx ? $esc(nx.slice(8) + '.' + nx.slice(5, 7) + '  ' + ev[nx]) : '<span class="mut">Событий нет</span>'}</p></div>`;
  },
  focus(w) {
    const o = w.opt, rest = o.phase === 'rest', tot = (rest ? o.rest : o.work) * 60000, l = focusLeft(o), C = 2 * Math.PI * 62;
    return `<div class="card fc"><span>${rest ? 'Перерыв' : 'Работа'}</span><div class="fr"><svg viewBox="0 0 140 140" width="150" height="150" fill="none"><circle cx="70" cy="70" r="62" stroke="rgba(255,255,255,.14)" stroke-width="4"/><circle cx="70" cy="70" r="62" stroke="var(--ac)" stroke-width="4" stroke-linecap="round" stroke-dasharray="${C}" stroke-dashoffset="${C * (1 - clamp(l / tot, 0, 1))}" transform="rotate(-90 70 70)"/></svg><b>${mmss(l)}</b></div><div class="row"><button data-act="fgo">${o.run ? 'Пауза' : 'Старт'}</button><button data-act="frst">Сброс</button></div></div>`;
  },
  count(w) {
    const n = new Date(); let d = w.opt.date ? new Date(w.opt.date + 'T00:00') : new Date(n.getFullYear() + 1, 0, 1); const s = Math.max(0, Math.floor((d - n) / 1000));
    return `<div class="ct"><span>${$esc(w.opt.title)}</span><div>${[[Math.floor(s / 86400), 'дней'], [Math.floor(s / 3600) % 24, 'часов'], [Math.floor(s / 60) % 60, 'минут'], [s % 60, 'секунд']].map(a => `<div class="card"><b>${pad(a[0])}</b><i>${a[1]}</i></div>`).join('')}</div></div>`;
  },
  note(w) { return `<div class="card nt" data-act="edit">${$esc(w.opt.text).replace(/\n/g, '<br>')}</div>`; },
  dock(w, st, lv, v) { const a = w.opt.apps || []; return `<div class="card dk">${a.map(x => `<button data-act="app" data-app="${$esc(x.id)}" title="${$esc(x.name)}"><img src="${v.o.url('/api/icon?id=' + encodeURIComponent(x.id))}" alt="" onerror="this.replaceWith(Object.assign(document.createElement('b'),{textContent:this.parentNode.title[0]||'?'}))"></button>`).join('') || `<button data-act="edit" class="wide">${IC.plus}<span>Добавить приложения</span></button>`}</div>`; },
  volume(w, st, lv) { const v = Math.round((lv.vol ?? 0.5) * 100); return `<div class="card vl"><button data-act="mute">${lv.muted ? IC.mute : IC.vol}</button><div class="sl" data-act="vol"><u style="width:${v}%"></u></div><b>${v}</b></div>`; },
  stats(w, st, lv) { const r = (n, v) => `<div><span>${n}</span><div class="sl"><u style="width:${v}%"></u></div><b>${v}%</b></div>`; return `<div class="card sx">${r('Процессор', Math.round(lv.cpu || 0))}${r('Память', Math.round(lv.ram || 0))}</div>`; },
  photo(w, st, lv, v) { const x = wallById(st, w.opt.wall); return `<div class="ph">${x.type === 'video' ? `<video src="${v.o.url('/media/' + encodeURIComponent(x.file))}" autoplay loop muted></video>` : `<img alt="" src="${x.p ? sceneThumb(x.p, 640, 400) : v.o.url('/media/' + encodeURIComponent(x.file))}">`}</div>`; },
};
const LIVE_W = { music: 1, volume: 1, stats: 1 }, TICK_W = { clock: 1, focus: 1, count: 1, cal: 1 };

/* ---------- Один монитор ---------- */
class MonView {
  /* o: {mon, url(path), preview, maxRes, act(name,widget,el,ev)} */
  constructor(el, o) {
    this.el = el; this.o = o; this.calOff = {}; this.live = { spec: [] }; this.sm = []; this.mx = this.my = this.tx = this.ty = 0; this.fx = new Particles(); this.last = 0; this.wkey = '';
    el.classList.add('mon'); el.innerHTML = '<div class="wall"></div><div class="tone"></div><canvas class="fx"></canvas><div class="glow"></div><div class="mode"></div><div class="wg"></div>';
    [this.wall, this.tone, this.fxc, this.glow, this.mode, this.wg] = el.children;
  }
  size() { const r = [this.el.clientWidth, this.el.clientHeight]; if (r[0] === this.W && r[1] === this.H) return; [this.W, this.H] = r; const k = this.H / 1080 || 1; this.k = k; this.wg.style.cssText = `width:${this.W / k}px;height:1080px;transform:scale(${k})`; this.fitted = 0; }
  setState(st) {
    this.st = st; const wd = st.wall, id = wd.same ? wd.byMon['0'] : (wd.byMon[this.o.mon] || wd.byMon['0']), w = wallById(st, id), key = JSON.stringify([w, wd.fit, wd.zoom, wd.mute]);
    this.hue = wallHue(w); const ac = st.effects.accentFromWall === false ? st.effects.accent || '#a99bff' : hsl(this.hue, 85, 80); this.el.style.setProperty('--ac', ac);
    if (key !== this.wkey) {
      this.wkey = key; const old = [...this.wall.children]; let n;
      if (w.p) { this.scene = new Scene(w.p); n = document.createElement('canvas'); this.scv = n; }
      else { this.scene = null; const u = this.o.url('/media/' + encodeURIComponent(w.file)); if (w.type === 'video') { n = document.createElement('video'); n.loop = n.autoplay = true; n.muted = wd.mute !== false || !!this.o.preview; n.src = u; n.play && n.play().catch(() => {}); } else { n = new Image(); n.src = u; } }
      n.className = 'wl'; n.style.objectFit = wd.fit || 'cover'; n.style.setProperty('--z', wd.zoom || 1); this.wall.append(n); this.wn = n; this.fitted = 0;
      if (old.length) { n.animate && n.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 700 }); setTimeout(() => old.forEach(e => { if (e.pause) { e.pause(); e.removeAttribute('src'); } e.remove(); }), 720); }
    }
    this.wall.style.filter = [wd.blur ? `blur(${wd.blur * (this.k || 1)}px)` : '', wd.sat !== 1 ? `saturate(${wd.sat})` : '', wd.bright !== 1 ? `brightness(${wd.bright})` : ''].join(' ').trim() || 'none';
    this.fxc.style.display = st.effects.on && !st.modes.game ? '' : 'none';
    this.renderWidgets(); this.renderMode();
  }
  visible(w) { const m = this.st.modes; if (String(w.mon) !== String(this.o.mon)) return false; if (this.o.showAll) return true; if (m.game && this.st.settings.gameHide !== false) return false; if (m.streamer && (this.st.streamerHide || []).includes(w.type)) return false; if (m.music && (['music', 'bars'].includes(w.type) || (w.x > 30 && w.x < 70))) return false; return !w.off; }
  renderWidgets() {
    const keep = new Set();
    for (const w of this.st.widgets) {
      if (!this.visible(w) || !WR[w.type]) continue; keep.add(w.id);
      let e = this.wg.querySelector(`[data-w="${w.id}"]`); if (!e) { e = document.createElement('div'); e.className = 'w'; e.dataset.w = w.id; this.wg.append(e); }
      e.style.left = w.x + '%'; e.style.top = w.y + '%'; e.style.setProperty('--s', w.scale || 1); e.style.opacity = w.alpha ?? 1; e.classList.toggle('flat', !!w.flat); e.classList.toggle('sel', this.o.sel === w.id);
      this.paint(w, e);
    }
    [...this.wg.children].forEach(e => { if (!keep.has(e.dataset.w)) e.remove(); });
  }
  paint(w, e) { e = e || this.wg.querySelector(`[data-w="${w.id}"]`); if (!e) return; const h = WR[w.type](w, this.st, this.live, this); if (e._h !== h) { e._h = h; e.innerHTML = h; } }
  renderMode() {
    if (!this.st.modes.music) { this.mode.innerHTML = ''; this.mode._h = ''; return; }
    const h = `<div class="mbg"></div>` + WR.music({ opt: { style: 'vinyl' } }, this.st, this.live); if (this.mode._h !== h) { this.mode._h = h; this.mode.innerHTML = h; }
  }
  setLive(l) { Object.assign(this.live, l); if (!this.st) return; for (const w of this.st.widgets) if (LIVE_W[w.type] && this.visible(w)) this.paint(w); if (this.st.modes.music) this.renderMode(); }
  tick() { if (this.st) for (const w of this.st.widgets) if (TICK_W[w.type] && this.visible(w)) this.paint(w); }
  mouse(nx, ny) { this.tx = nx - 0.5; this.ty = ny - 0.5; }
  frame(t, dt) {
    if (!this.st) return; this.size(); if (!this.W || !this.H) return;
    const s = this.st, q = this.o.maxRes || { low: 720, mid: 1080, high: 1440 }[s.settings.quality] || 1080, k = Math.min(1, q / this.H), w = Math.round(this.W * k), h = Math.round(this.H * k);
    const par = s.wall.parallax !== false; this.mx += ((par ? this.tx : 0) - this.mx) * Math.min(1, dt * 3); this.my += ((par ? this.ty : 0) - this.my) * Math.min(1, dt * 3);
    if (this.scene) { if (!this.fitted || this.scv.width !== w || this.scv.height !== h) { this.scv.width = w; this.scv.height = h; this.scene.resize(w, h); this.fitted = 1; } this.scene.draw(this.scv.getContext('2d'), t * (s.wall.speed ?? 1) + 20, -this.mx * 2, -this.my * 2); }
    else if (this.wn) { this.wn.style.translate = `${-this.mx * 1.2}% ${-this.my}%`; if (this.wn.playbackRate && this.wn.playbackRate !== s.wall.speed) this.wn.playbackRate = clamp(s.wall.speed ?? 1, 0.25, 2); }
    if (s.effects.on && !s.modes.game) { if (this.fxc.width !== w || this.fxc.height !== h) { this.fxc.width = w; this.fxc.height = h; } this.fx.draw(this.fxc.getContext('2d'), w, h, t, dt, s.effects); }
    const sp = this.live.spec || []; for (let i = 0; i < 48; i++) { const v = sp[i] || 0; this.sm[i] = Math.max(v, (this.sm[i] || 0) - dt * 1.7); }
    const bass = (this.sm[1] + this.sm[2] + this.sm[3] + this.sm[4]) / 4 || 0, gl = s.effects.edge ? 0.35 + (s.effects.edgeMusic ? bass * 0.65 : 0.15 * Math.sin(t)) : 0; this.glow.style.opacity = gl.toFixed(2);
    this.wg.querySelectorAll('canvas.viz').forEach(c => this.viz(c));
  }
  viz(c) {
    const g = c.getContext('2d'), W = c.width, H = c.height, id = c.closest('.w').dataset.w, w = this.st.widgets.find(x => x.id === id); if (!w) return; g.clearRect(0, 0, W, H);
    const n = 48, col = w.opt.color === 'accent' ? getComputedStyle(this.el).getPropertyValue('--ac') : '#fff'; g.fillStyle = g.strokeStyle = col; g.lineCap = 'round';
    if (w.opt.style === 'ring') { g.lineWidth = 6; for (let i = 0; i < 96; i++) { const v = this.sm[i < 48 ? i : 95 - i] || 0, a = i / 96 * 6.283 - 1.57, r = 105, l = 3 + v * 62; g.beginPath(); g.moveTo(W / 2 + Math.cos(a) * r, H / 2 + Math.sin(a) * r); g.lineTo(W / 2 + Math.cos(a) * (r + l), H / 2 + Math.sin(a) * (r + l)); g.stroke(); } }
    else if (w.opt.style === 'wave') { g.lineWidth = 4; g.lineJoin = 'round'; g.beginPath(); for (let i = 0; i < n; i++) { const x = i / (n - 1) * (W - 8) + 4, y = H / 2 - (this.sm[i] || 0) * H * 0.46 * (i % 2 ? 1 : -1); i ? g.lineTo(x, y) : g.moveTo(x, y); } g.stroke(); }
    else { const s = W / n; for (let i = 0; i < n; i++) { const l = 4 + (this.sm[i] || 0) * (H - 6); g.beginPath(); g.roundRect(i * s + s * 0.22, H - l, s * 0.5, l, 3); g.fill(); } }
  }
}
