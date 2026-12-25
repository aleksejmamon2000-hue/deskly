'use strict';
/* Связь страницы с Deskly.exe. Всё локально, на 127.0.0.1. */
const KEY = new URLSearchParams(location.search).get('k') || '', ME = Math.random().toString(36).slice(2);
const U = p => p + (p.includes('?') ? '&' : '?') + 'k=' + KEY;
const post = (p, b) => fetch(U(p), { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(b ?? {}) });
const getJ = p => fetch(U(p)).then(r => r.json());
function patch(o) { Object.assign(S, o); return post('/api/patch?from=' + ME, o); }
let S = null;
function listen(h) { const e = new EventSource(U('/api/events')); for (const n of Object.keys(h)) e.addEventListener(n, m => { const d = JSON.parse(m.data); if (n === 'state') { if (d.from === ME) return; S = d.state; h.state(d.state); } else h[n](d); }); return e; }

/* Действия виджетов: общие для рабочего стола и превью */
function widgetAct(act, w, el, view, ev) {
  const save = () => patch({ widgets: S.widgets });
  switch (act) {
    case 'prev': case 'next': case 'pp': post('/api/media', { cmd: act }); break;
    case 'mute': post('/api/media', { cmd: 'mute' }); break;
    case 'vol': { const r = el.getBoundingClientRect(), v = clamp((ev.x - r.left) / r.width, 0, 1); view.setLive({ vol: v }); post('/api/volume', { v }); break; }
    case 'tick': { const i = w.opt.items[+el.dataset.i]; if (i) { i.done = !i.done; save(); view.paint(w); } break; }
    case 'calp': view.calOff[w.id] = (view.calOff[w.id] || 0) - 1; view.paint(w); break;
    case 'caln': view.calOff[w.id] = (view.calOff[w.id] || 0) + 1; view.paint(w); break;
    case 'fgo': { const o = w.opt; if (o.run) { o.left = Math.max(0, o.end - Date.now()); o.run = false; } else { o.end = Date.now() + focusLeft(o); o.run = true; } save(); view.paint(w); break; }
    case 'frst': { const o = w.opt; o.run = false; o.phase = 'work'; o.left = o.work * 60000; save(); view.paint(w); break; }
    case 'app': post('/api/launch', { id: el.dataset.app }); break;
    case 'edit': post('/api/open', { page: 'widgets', edit: w && w.id }); break;
  }
}
