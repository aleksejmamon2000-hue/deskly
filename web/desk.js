'use strict';
let views = [], mons = [], paused = {}, down = null;
function layout() {
  const d = devicePixelRatio || 1; views.forEach(v => v.el.remove());
  views = mons.map(m => { const e = document.createElement('div'); document.body.append(e); e.style.cssText = `left:${m.x / d}px;top:${m.y / d}px;width:${m.w / d}px;height:${m.h / d}px`; const v = new MonView(e, { mon: String(m.i), url: U }); v.m = m; if (S) v.setState(S); return v; });
}
const at = (x, y) => { const d = devicePixelRatio || 1; return { x: x / d, y: y / d }; };
function press(p) {
  const el = document.elementFromPoint(p.x, p.y), a = el && el.closest('[data-act]'); if (!a) return;
  const v = views.find(v => v.el.contains(a)), we = a.closest('.w'), w = we && S.widgets.find(x => x.id === we.dataset.w);
  if (a.dataset.act === 'vol') down = { a, v, w }; widgetAct(a.dataset.act, w, a, v, p);
}
function move(p) { for (const v of views) { const r = v.el.getBoundingClientRect(); if (p.x >= r.left && p.x < r.right && p.y >= r.top && p.y < r.bottom) v.mouse((p.x - r.left) / r.width, (p.y - r.top) / r.height); } if (down) { const a = down.v.wg.querySelector('[data-act=vol]'); if (a) widgetAct('vol', down.w, a, down.v, p); } }
/* На настоящем рабочем столе мышь присылает программа, в обычном окне — сам браузер */
addEventListener('pointerdown', e => press({ x: e.clientX, y: e.clientY })); addEventListener('pointermove', e => move({ x: e.clientX, y: e.clientY })); addEventListener('pointerup', () => down = null);

function beep() { try { const c = new AudioContext(); [0, 0.22, 0.44].forEach((d, i) => { const o = c.createOscillator(), g = c.createGain(); o.frequency.value = [660, 830, 990][i]; g.gain.setValueAtTime(0.12, c.currentTime + d); g.gain.exponentialRampToValueAtTime(0.001, c.currentTime + d + 0.5); o.connect(g).connect(c.destination); o.start(c.currentTime + d); o.stop(c.currentTime + d + 0.5); }); } catch { } }
function second() {
  if (!S) return; let ch = false;
  for (const w of S.widgets) if (w.type === 'focus' && w.opt.run && w.opt.end <= Date.now()) { const o = w.opt; o.phase = o.phase === 'rest' ? 'work' : 'rest'; o.left = (o.phase === 'rest' ? o.rest : o.work) * 60000; o.run = o.phase === 'rest'; o.end = Date.now() + o.left; ch = true; beep(); }
  if (ch) patch({ widgets: S.widgets });
  const p = S.playlist; if (p.on && p.ids.length > 1) { if (!p.next) { p.next = Date.now() + p.every * 60000; patch({ playlist: p }); } else if (Date.now() >= p.next) { p.next = Date.now() + p.every * 60000; const cur = S.wall.byMon['0'], pick = (i) => p.shuffle ? p.ids.filter(x => x !== i)[Math.floor(Math.random() * (p.ids.length - 1))] : p.ids[(p.ids.indexOf(i) + 1) % p.ids.length]; if (S.wall.same) S.wall.byMon['0'] = pick(cur); else mons.forEach(m => S.wall.byMon[m.i] = pick(S.wall.byMon[m.i])); patch({ wall: S.wall, playlist: p }); views.forEach(v => v.setState(S)); } }
  views.forEach(v => v.tick());
}
setInterval(second, 1000);
let last = 0, tm = 0;
function loop(now) {
  requestAnimationFrame(loop); if (!S) return; const fps = S.settings.fps || 30; if (now - last < 1000 / fps - 3) return; const dt = Math.min(0.1, (now - last) / 1000); last = now; tm += dt;
  for (const v of views) { const stop = paused[v.o.mon] || (S.modes.game && S.settings.gamePause !== false); if (v.wn && v.wn.pause && v._s !== stop) { v._s = stop; stop ? v.wn.pause() : v.wn.play().catch(() => { }); } if (!stop || !v._once) { v._once = 1; v.frame(tm, dt); } }
}
requestAnimationFrame(loop);
listen({
  state: s => { views.forEach(v => { v._once = 0; v.setState(s); }); }, mons: m => { mons = m; layout(); }, live: l => { if (l.paused) paused = l.paused; views.forEach(v => v.setLive(l)); },
  spec: a => views.forEach(v => v.live.spec = a.map(x => x / 100)), mouse: m => { const p = at(m.x, m.y); if (m.t === 'd') press(p); else if (m.t === 'u') down = null; move(p); },
});
/* брошенный на обои файл не должен открыться вместо них */
for (const n of ['dragover', 'drop']) addEventListener(n, e => { e.preventDefault(); if (e.dataTransfer) e.dataTransfer.dropEffect = 'none'; });
