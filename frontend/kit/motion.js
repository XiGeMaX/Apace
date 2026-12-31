/* frontend-kit · L5 动效引擎 + L4 通用工具（无依赖、无框架、全局只有一个 rAF）
   用法：<script src="kit/motion.js"></script>  →  window.KIT
   约束：全应用只允许这一个 rAF 循环；动画要么进 KIT.loops（每帧）、要么进 KIT.scene()（可节流）、要么纯 CSS。 */
(function () {
  'use strict';

  /* ------------------------------------------------------------------ 状态 */
  const KIT = window.KIT = {};
  const app = KIT.app = document.getElementById('app');
  const mq = matchMedia('(prefers-reduced-motion: reduce)');

  let calm = KIT.calm = mq.matches;      // 减少动态效果 → 弹簧瞬移 + QL3
  let QL = KIT.QL = 0;                   // 0..3 质量档
  let clk = 0;                           // 场景时钟（QL3 冻结）
  let lt = performance.now(), pokeT = 0, lastPt = 0, vis = true;
  const loops = KIT.loops = [];          // 每帧都跑（QL3 也跑）
  const scenes = KIT.scenes = [];        // 画布场景（节流）
  const onQ = KIT.onQ = [];              // 档位变化后的重算回调
  const onTheme = KIT.onTheme = [];      // 主题变化后的回调
  const mem = KIT.mem = { base: 16.7, last: 0, bad: 0, ok: 0, up: 0, floor: 0 };

  /* ------------------------------------------------------------- 常量函数 */
  KIT.dpr    = () => Math.min([2, 1.5, 1, 1][QL], devicePixelRatio);
  KIT.coarse = () => [1, 1.15, 1.4, 1.4][QL];
  KIT.narrow = () => app.clientWidth <= 640;     // 必须和 CSS 的 @container (max-width:640px) 一致

  /* ------------------------------------------------------------------ 弹簧 */
  class Sp {
    constructor(x, k = 320, c = 26) { this.x = this.t = x; this.v = 0; this.k = k; this.c = c; }
    step(d) {
      if (calm) { this.x = this.t; this.v = 0; return; }
      for (let n = 2; n--;) { this.v += ((this.t - this.x) * this.k - this.v * this.c) * d / 2; this.x += this.v * d / 2; }
      if (this.still) { this.x = this.t; this.v = 0; }
    }
    set(x) { this.x = this.t = x; this.v = 0; }
    get still() { return Math.abs(this.v) < .001 && Math.abs(this.t - this.x) < .001; }
  }
  KIT.Sp = Sp;

  /* ---------------------------------------------------------- 质量档 QL 0–3 */
  function setQ(q, save = 1) {
    q = calm ? 3 : Math.max(0, Math.min(3, q));
    QL = KIT.QL = q;
    ['lite', 'q2', 'q3'].forEach((c, i) => app.classList.toggle(c, q > i));
    mem.bad = mem.ok = 0;
    onQ.forEach(f => f());
    poke(2000);
    if (save && !calm) kv.set('motion', { q, at: Date.now() });
  }
  KIT.setQ = setQ;

  function gpuKind() {                      // 'soft' = 软件渲染（SwiftShader…），不许升级
    try {
      const c = document.createElement('canvas');
      const gl = c.getContext('webgl');
      if (!gl) return 'soft';
      const ext = gl.getExtension('WEBGL_debug_renderer_info');
      const r = ext ? gl.getParameter(ext.UNMASKED_RENDERER_WEBGL) : gl.getParameter(gl.RENDERER);
      return /swiftshader|llvmpipe|software|basic render/i.test(String(r)) ? 'soft' : 'hw';
    } catch (e) { return 'hw'; }
  }

  function startQ() {
    const p = new URLSearchParams(location.search).get('motion');
    if (p !== null && p !== '') { window.LOCKQ = 1; setQ(+p, 0); return; }   // ?motion=N 永不自适应
    let q = 0;
    if ((navigator.hardwareConcurrency || 8) <= 2 || (navigator.deviceMemory || 8) <= 2) q = 1;
    if (gpuKind() === 'soft') { q = 2; mem.floor = 2; }
    const h = kv.get('motion');
    if (h && h.q != null && Date.now() - (h.at || 0) < 6048e5) q = Math.max(q, Math.min(h.q, 2));
    setQ(q, 0);
  }
  KIT.startQ = startQ;

  let win = { n: 0, sum: 0, late: 0, t: 0 };
  function watch(raw, now) {
    if (calm || window.LOCKQ || raw > 260) return;          // 切后台回来的长帧不算
    win.n++; win.sum += raw; if (raw > mem.base * 1.8) win.late++;
    if (now - win.t < 1400) return;
    const avg = win.sum / win.n, late = win.late / win.n, wk = mem.last;
    win = { n: 0, sum: 0, late: 0, t: now };
    const heavy = avg > mem.base * 1.4 || late > .28 || wk > mem.base * .6;
    if (heavy) {
      mem.ok = 0;
      if (++mem.bad >= 2) { mem.bad = 0; if (QL < 3) setQ(QL + 1); }        // 连续 2 个窗口重 → 降级
    } else {
      mem.bad = 0;
      if (++mem.ok >= 18 && QL > mem.floor) {                               // 连续 18 个窗口轻 → 试探升级
        mem.ok = 0;
        if (now - mem.up < 15000) mem.floor = QL + 1;                       // 刚升过又降 → 不许再升
        else { mem.up = now; setQ(QL - 1); }
      }
    }
    if (QL === 3 && wk < 3 && avg < 60 && mem.base < 20) { mem.base = avg; mem.floor = 1; setQ(1); }
  }

  function poke(ms = 1200) { pokeT = performance.now() + ms; lastPt = pokeT; }
  KIT.poke = poke;

  /* ------------------------------------------------------------- 唯一帧循环 */
  function frame(now) {
    const raw = now - lt, d = Math.min(.032, raw / 1000 || .016); lt = now;
    if (vis) {
      const w0 = performance.now();
      if (QL < 3) clk += Math.min(raw, 100) / 1000;
      for (const f of loops) f(d, clk);
      const rest = QL > 2 && now > pokeT,
            gap  = QL > 1 || (now - lastPt > 5000 && !document.hasFocus()) ? 30 : 0;
      for (const s of scenes) {
        s.acc += raw;
        if (rest || s.acc < gap) continue;
        const q = Math.min(.05, s.acc / 1000); s.acc = 0; s.f(q, clk);
      }
      mem.last = performance.now() - w0;
    }
    watch(raw, now);
    requestAnimationFrame(frame);
  }

  KIT.scene = fn => { const s = { f: fn, acc: 0 }; scenes.push(s); return s; };
  KIT.onQ.push(() => { /* 档位变了：画布要 place() 重算，见 dots.js / 你的场景 */ });

  /* ------------------------------------------------------------ 事件：唤醒 */
  app.addEventListener('pointermove', () => poke(), { passive: true });
  app.addEventListener('pointerdown', () => poke(2000), { passive: true });

  /* -------------------------------------------------------- 小工具（DOM 层） */
  const put1 = KIT.put1 = (el, k, v) => {
    const c = el._c || (el._c = {});
    if (c[k] === v) return; c[k] = v;
    if (k === 'text') el.textContent = v;
    else if (k === 'html') el.innerHTML = v;
    else if (k === 'class') el.className = v;
    else if (k === 'cssText') el.style.cssText = v;
    else if (k[0] === '-') el.style.setProperty(k, v);
    else el[k] = v;
  };

  const keyed = KIT.keyed = (box, items, key, make, fill) => {
    const seen = new Map(); for (const el of box.children) seen.set(el._k, el);
    let prev = null;
    for (const it of items) {
      const k = key(it); let el = seen.get(k);
      if (el) seen.delete(k); else { el = make(it); el._k = k; }
      fill(el, it);
      const want = prev ? prev.nextSibling : box.firstChild;
      if (el !== want) box.insertBefore(el, want);
      prev = el;
    }
    for (const el of seen.values()) el.remove();
  };

  const replay = KIT.replay = s => { s.classList.remove('go'); void s.getBoundingClientRect(); s.classList.add('go'); };

  /* ------------------------------------------------------------- 持久化 kv */
  const kv = KIT.kv = (p => ({
    get(k, d = null) { try { const v = localStorage.getItem(p + k); return v == null ? d : JSON.parse(v); } catch (e) { return d; } },
    set(k, v) { try { localStorage.setItem(p + k, JSON.stringify(v)); } catch (e) { } },
    del(k) { try { localStorage.removeItem(p + k); } catch (e) { } },
  }))(((window.APP && window.APP.id) || 'app') + '.');

  /* ------------------------------------------------------------- 轮询 every */
  KIT.every = (ms, fn) => {
    fn();
    setInterval(() => { if (!document.hidden) fn(); }, ms);
    document.addEventListener('visibilitychange', () => { if (!document.hidden) fn(); });
  };

  /* ------------------------------------------------------- api：唯一数据出入口
     换后端只改这一个函数。返回形状永远是 { ok, error, line, data }，不抛异常。 */
  KIT.api = async function api(url, method = 'GET', body) {
    if (window.MOCK) { try { return { ok: true, error: '', line: '', data: window.MOCK(url, method, body) }; }
                      catch (e) { return { ok: false, error: String(e.message || e), line: '', data: null }; } }
    const ctl = new AbortController();
    const timer = setTimeout(() => ctl.abort(), method === 'GET' ? 20000 : 70000);
    try {
      const res = await fetch(url, {
        method,
        headers: Object.assign({ 'X-Lang': (window.APP && window.APP.lang) || 'zh-CN', 'X-Kit-UI': '1' },
                               body ? { 'Content-Type': 'application/json' } : null),
        body: body ? JSON.stringify(body) : undefined,
        cache: 'no-store',
        signal: ctl.signal,
      });
      if (/text\/html/i.test(res.headers.get('content-type') || '')) throw new Error('登录已过期');
      const j = await res.json();
      return j && typeof j === 'object' && 'success' in j
        ? { ok: !!j.success, error: j.error || '', line: j.line || '', data: j }
        : { ok: res.ok, error: res.ok ? '' : ('HTTP ' + res.status), line: '', data: j };
    } catch (e) {
      return { ok: false, error: e.name === 'AbortError' ? '请求超时' : String(e.message || e), line: '', data: null };
    } finally { clearTimeout(timer); }
  };

  /* ------------------------------------------------------------------ 启动 */
  mq.addEventListener('change', () => { calm = KIT.calm = mq.matches; calm ? setQ(3) : startQ(); });

  new IntersectionObserver(([e]) => { vis = e.isIntersecting; }).observe(app);

  KIT.boot = function boot() { startQ(); const A = window.APP; if (A && A.start) A.start(); requestAnimationFrame(frame); };
})();
