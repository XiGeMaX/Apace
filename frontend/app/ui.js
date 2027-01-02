/* frontend-kit · L3 外壳 + L4 控件的无框架实现（kit/motion.js 之后加载，所以能直接用 KIT）
   内容：rail + 液态 blob · 主题三切 · pop · toast · tip · sheet（弹簧抽屉）· confirm · Seg · Switch */
(function () {
  'use strict';
  var KIT = window.KIT, app = KIT.app;
  var mqReduce = window.matchMedia('(prefers-reduced-motion: reduce)');

  var $ = window.$ = function (s, r) { return (r || document).querySelector(s); };
  var $$ = window.$$ = function (s, r) { return Array.prototype.slice.call((r || document).querySelectorAll(s)); };
  var esc = window.esc = function (s) {
    return String(s == null ? '' : s).replace(/[&<>"']/g, function (c) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c];
    });
  };
  var T = window.T = function (s, o) { return window.I18N.t(s, o); };

  /* ------------------------------------------------------------------ toast */
  var tsEl = $('#ts'), tsT = 0;
  function toast(msg, tone, ms) {
    tsEl.textContent = msg;
    tsEl.className = 'toast glass' + (tone ? ' ' + tone : '');
    void tsEl.offsetWidth;
    tsEl.classList.add('on');
    clearTimeout(tsT);
    tsT = setTimeout(function () { tsEl.classList.remove('on'); },
      ms != null ? ms : (tone === 'err' ? 5000 : 2400));
  }

  /* -------------------------------------------------------------------- tip */
  var tipEl = $('#tip'), tipT = 0;
  app.addEventListener('pointerover', function (e) {
    var t = e.target.closest ? e.target.closest('[data-tip]') : null;
    if (!t) return;
    clearTimeout(tipT);
    tipEl.textContent = t.getAttribute('data-tip');
    tipEl.classList.add('on');
    var r = t.getBoundingClientRect(), ar = app.getBoundingClientRect();
    var w = tipEl.offsetWidth, h = tipEl.offsetHeight;
    var x = r.left - ar.left + r.width / 2 - w / 2;
    x = Math.max(6, Math.min(ar.width - w - 6, x));
    var y = r.top - ar.top - h - 8;
    if (y < 4) y = r.bottom - ar.top + 8;
    tipEl.style.left = x + 'px'; tipEl.style.top = y + 'px';
  });
  app.addEventListener('pointerout', function (e) {
    if (!e.target.closest) return;
    if (e.target.closest('[data-tip]')) { clearTimeout(tipT); tipT = setTimeout(function () { tipEl.classList.remove('on'); }, 60); }
  });
  app.addEventListener('pointerdown', function () { tipEl.classList.remove('on'); }, { passive: true });

  /* ------------------------------------------------------------- pop 弹层 */
  function closePop() {
    $$('.pop.on', app).forEach(function (p) { p.classList.remove('on'); });
    $$('[data-pop][aria-expanded="true"]', app).forEach(function (b) { b.setAttribute('aria-expanded', 'false'); });
  }
  function openPop(id, btn) {
    var pop = document.getElementById(id); if (!pop) return;
    var was = pop.classList.contains('on');
    closePop();
    if (was) return;
    var br = btn.getBoundingClientRect(), ar = app.getBoundingClientRect();
    pop.classList.add('on');
    pop.style.visibility = 'hidden';
    var pw = pop.offsetWidth, ph = pop.offsetHeight;
    var x = br.right - ar.left - pw;
    x = Math.max(10, Math.min(ar.width - pw - 10, x));
    var y = br.bottom - ar.top + 8, oy = '0%';
    if (y + ph > ar.height - 10 && br.top - ar.top - ph - 8 > 10) { y = br.top - ar.top - ph - 8; oy = '100%'; }
    pop.style.left = x + 'px'; pop.style.top = y + 'px';
    pop.style.setProperty('--oy', oy);
    pop.style.visibility = '';
    pop.classList.remove('on'); void pop.offsetWidth; pop.classList.add('on');
    btn.setAttribute('aria-expanded', 'true');
  }

  /* ----------------------------------------------------------------- 导航 */
  var rail = $('#rail'), blob = $('#rail .blob');
  var e1 = new KIT.Sp(6, 520, 34), e2 = new KIT.Sp(52, 240, 24);
  var page = 0, blobReady = 0;

  function railButtons() { return $$('.rb', rail); }

  function buildRail() {
    railButtons().forEach(function (b) { b.remove(); });
    window.APP.pages.forEach(function (p, i) {
      var b = document.createElement('button');
      b.type = 'button'; b.className = 'rb h'; b.dataset.go = String(i);
      b.setAttribute('aria-label', T(p[0]));
      b.innerHTML = window.IC.svg(p[1]) + '<span>' + esc(T(p[0])) + '</span>';
      rail.appendChild(b);
    });
    rail.setAttribute('aria-label', T('主导航'));
  }

  function aim() {
    var b = railButtons()[page]; if (!b) return;
    if (!b.offsetWidth) return;
    e1.t = KIT.narrow() ? b.offsetLeft : b.offsetTop;
    e2.t = e1.t + (KIT.narrow() ? b.offsetWidth : b.offsetHeight);
    blobReady = 1;
  }

  function go(i, dir) {
    i = Math.max(0, Math.min(window.APP.pages.length - 1, i | 0));
    page = i;
    KIT.kv.set('cur', i);
    $$('section.page', app).forEach(function (s) {
      s.classList.toggle('on', +s.dataset.p === i);
      s.style.setProperty('--dir', dir === undefined ? 1 : dir);
    });
    railButtons().forEach(function (b, k) { b.setAttribute('aria-current', k === i ? 'page' : 'false'); });
    aim();
    KIT.poke(2000);
    if (window.APP.onPage) window.APP.onPage(i);
  }

  KIT.loops.push(function (d) {
    var f = e1.t > e1.x;
    e1.k = f ? 240 : 520; e1.c = f ? 24 : 34;
    e2.k = f ? 520 : 240; e2.c = f ? 34 : 24;
    e1.step(d); e2.step(d);
    if (!blobReady) return;
    var m = KIT.narrow();
    var a = e1.x.toFixed(1), s = Math.max(20, e2.x - e1.x).toFixed(1);
    KIT.put1(blob, 'cssText', m
      ? 'left:6px;right:auto;top:6px;height:auto;width:' + s + 'px;transform:translateX(' + a + 'px)'
      : 'left:6px;right:6px;top:0;height:' + s + 'px;transform:translateY(' + a + 'px)');
  });

  /* ------------------------------------------------------- 主题三切 #th */
  var th = $('#th'), thBar = $('#th .th');
  var tx = new KIT.Sp(0, 460, 30), thDrag = null;

  var thInit = 0;
  function thPaint(target) {
    var i = target === undefined ? KIT.theme.i : target;
    tx.t = i * 34;
    if (!thInit) { thInit = 1; tx.set(i * 34); }     // 首帧直接落位，不做入场滑动
    $$('button', th).forEach(function (b, k) { b.setAttribute('aria-checked', k === i ? 'true' : 'false'); });
  }
  KIT.loops.push(function (d) {
    tx.step(d);
    var s = 1 + Math.min(.25, Math.abs(tx.v) / 1800);
    KIT.put1(thBar, '--transform', 'translateX(' + tx.x.toFixed(2) + 'px) scale(' + s.toFixed(3) + ',' + (1 / s).toFixed(3) + ')');
  });
  th.addEventListener('pointerdown', function (e) {
    var b = e.target.closest('button'); if (!b) return;
    // 指针捕获后 pointerup 的 target 是 #th 自己，所以按下时先把要提交的序号记下来
    thDrag = { x0: e.clientX, left: th.getBoundingClientRect().left, k: +b.dataset.k, moved: 0 };
    th.setPointerCapture(e.pointerId);
  });
  th.addEventListener('pointermove', function (e) {
    if (!thDrag) return;
    var dx = e.clientX - thDrag.x0;
    if (Math.abs(dx) > 3) thDrag.moved = 1;
    if (thDrag.moved) tx.t = Math.max(0, Math.min(68, e.clientX - thDrag.left - 3 - 17));
  });
  function thEnd(e) {
    if (!thDrag) return;
    var d = thDrag; thDrag = null;
    var next = d.moved ? Math.round(tx.t / 34) : d.k;
    KIT.theme.set(next, e, true);
    thPaint(next);
  }
  th.addEventListener('pointerup', thEnd);
  th.addEventListener('pointercancel', function () { thDrag = null; thPaint(); });
  th.addEventListener('click', function (e) {           // 键盘 Space/Enter（detail === 0）
    if (e.detail) return;
    var b = e.target.closest('button'); if (!b) return;
    var next = +b.dataset.k;
    KIT.theme.set(next, e, true); thPaint(next);
  });
  th.addEventListener('keydown', function (e) {
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
    e.preventDefault();
    var i = KIT.theme.i + (e.key === 'ArrowRight' ? 1 : -1);
    i = (i + 3) % 3; KIT.theme.set(i, null, true); thPaint(i);
    var b = $$('button', th)[i]; if (b) b.focus();
  });

  /* -------------------------------------------------- Seg（.sg 分段控件） */
  function Seg(el, onChange) {
    var bar = el.querySelector('.th'), btns = $$('button', el);
    var x = new KIT.Sp(3, 430, 30), w = new KIT.Sp(40, 430, 30);
    var active = 0, shown = 0;                        // shown：已量到过尺寸（不在隐藏页里）

    function up(silent) {
      var b = btns[active]; if (!b) return;
      if (b.offsetWidth < 1) { shown = 0; return; }   // 隐藏页里量不到，等 up()/live() 再量
      shown = 1;
      x.t = b.offsetLeft; w.t = b.offsetWidth;
      if (silent) { x.set(b.offsetLeft); w.set(b.offsetWidth); }
    }
    function set(i, silent) {
      active = i;
      btns.forEach(function (b, k) { b.setAttribute('aria-checked', k === i ? 'true' : 'false'); });
      up(silent);
      if (!silent && onChange) onChange(btns[i].dataset.key !== undefined ? btns[i].dataset.key : i);
    }
    btns.forEach(function (b, k) {
      b.addEventListener('click', function () { set(k); });
    });
    el.addEventListener('keydown', function (e) {
      if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
      e.preventDefault();
      var i = (active + (e.key === 'ArrowRight' ? 1 : -1) + btns.length) % btns.length;
      set(i); btns[i].focus();
    });
    KIT.loops.push(function (d) {
      if (!shown) return;                            // 每帧不读布局：可见性只在事件里量
      x.step(d); w.step(d);
      if (w.x < 1) return;
      var s = 1 + Math.min(.12, Math.abs(x.v) / 6000);
      KIT.put1(bar, '--transform', 'translateX(' + x.x.toFixed(2) + 'px) scale(' + s.toFixed(3) + ',1)');
      KIT.put1(bar, '--width', w.x.toFixed(1) + 'px');
    });
    function remeasure() { up(true); }
    window.addEventListener('resize', remeasure);
    KIT.onQ.push(remeasure);
    return { set: set, up: up, get i() { return active; }, live: function () { up(true); } };
  }

  /* --------------------------------------------------------- .sw 弹簧开关 */
  var swList = [];
  function bindSwitch(el, on, cb) {
    var s = {
      el: el, x: new KIT.Sp(on ? 22 : 0, 480, 30), w: new KIT.Sp(24, 500, 30), on: !!on, cb: cb
    };
    el.setAttribute('role', 'switch');
    el.setAttribute('aria-checked', on ? 'true' : 'false');
    el.classList.toggle('on', !!on);
    function set(v, fire) { s.on = v; el.setAttribute('aria-checked', v ? 'true' : 'false'); el.classList.toggle('on', v); s.x.t = v ? 22 : 0; if (fire && cb) cb(v); }
    function setIf(v) { s.on = !!v; el.setAttribute('aria-checked', v ? 'true' : 'false'); el.classList.toggle('on', !!v); s.x.t = v ? 22 : 0; }
    el.addEventListener('click', function () { set(!s.on, true); });
    el.addEventListener('pointerdown', function () { s.w.t = 30; });
    el.addEventListener('pointerup', function () { s.w.t = 24; });
    el.addEventListener('pointercancel', function () { s.w.t = 24; });
    el.addEventListener('keydown', function (e) {
      if (e.key !== ' ' && e.key !== 'Enter') return;
      e.preventDefault(); set(!s.on, true);
    });
    s.set = set;
    s.setIf = setIf;
    swList.push(s);
    return s;
  }
  KIT.loops.push(function (d) {
    for (var i = swList.length - 1; i >= 0; i--) {
      var s = swList[i];
      if (!s.el.isConnected) { swList.splice(i, 1); continue; }
      s.x.step(d); s.w.step(d);
      var knob = s.el.firstElementChild; if (!knob) continue;
      KIT.put1(knob, '--transform', 'translateX(' + (s.x.x - (s.x.x > 11 ? s.w.x - 24 : 0)).toFixed(2) + 'px)');
      KIT.put1(knob, '--width', s.w.x.toFixed(1) + 'px');
    }
  });

  /* ----------------------------------------------------- sheet（弹簧抽屉） */
  var sheetEl = $('#sheet'), veil = $('#sheetVeil');
  var sp = new KIT.Sp(1, 230, 26);
  var sheetOpen = 0, sheetCenter = 0, sheetH = 0, sheetReturn = null, sdrag = null;

  /* 弹层打开时把其余可交互区域标 inert → Tab 只在弹层里循环（不用手写 Tab 陷阱） */
  var trapped = null;
  function trapOn() {
    if (trapped) return;
    trapped = [];
    var kids = app.children;
    for (var i = 0; i < kids.length; i++) {
      var k = kids[i];
      if (k === sheetEl || k === cfEl || k.id === 'ts' || k.id === 'tip' ||
        k.id === 'defs' || k.id === 'park' || k.id === 'sheetVeil') continue;
      if (k.hasAttribute('inert')) continue;      // #save / #isl 自己管 inert，别抢
      k.setAttribute('inert', '');
      trapped.push(k);
    }
  }
  function trapOff() {
    if (!trapped) return;
    for (var i = 0; i < trapped.length; i++) trapped[i].removeAttribute('inert');
    trapped = null;
  }

  function sheetReplay() {
    sheetEl.classList.remove('sh-anim'); void sheetEl.offsetWidth; sheetEl.classList.add('sh-anim');
  }
  function focusFirst() {
    // 先试表单字段，再退回按钮（新建/编辑表单里别把焦点落在右上角的关闭按钮上）
    var f = sheetEl.querySelector('.sh-body input:not([type=hidden]),.sh-body select,.sh-body textarea') ||
      sheetEl.querySelector('input:not([type=hidden]),select,textarea,button,[href]');
    if (f) f.focus({ preventScroll: true });
  }
  function openSheet(html, opts) {
    opts = opts || {};
    if (!sheetOpen) sheetReturn = document.activeElement;
    sheetCenter = opts.center ? 1 : 0;
    sheetEl.className = 'sheet glass' + (sheetCenter ? ' center' : '') + ' on';
    sheetEl.innerHTML = html;
    sheetEl.removeAttribute('inert');
    trapOn();
    veil.hidden = false;
    sheetOpen = 1;
    sheetH = sheetEl.offsetHeight;
    sp.set(1); sp.t = 0;
    sheetReplay();
    if (opts.focus !== false) focusFirst();
    KIT.poke(2000);
  }
  function closeSheet() {
    if (!sheetOpen || sp.t === 1) return;
    sp.t = 1;
    sheetEl.setAttribute('inert', '');
    veil.hidden = true;
  }
  KIT.loops.push(function (d) {
    sp.step(d);
    if (!sheetOpen) return;
    if (sp.t === 1 && sp.x > .985) {
      sheetOpen = 0;
      trapOff();
      sheetEl.classList.remove('on');
      sheetEl.innerHTML = '';
      if (sheetReturn && sheetReturn.focus) try { sheetReturn.focus({ preventScroll: true }); } catch (e) { }
      return;
    }
    var x = sp.x;
    if (sheetCenter) {
      sheetEl.style.transform = 'translate(-50%,calc(-50% + ' + (x * 20).toFixed(1) + 'px)) scale(' + (1 - x * .04).toFixed(4) + ')';
      sheetEl.style.opacity = String(Math.max(0, 1 - x));
    } else if (KIT.narrow()) {
      sheetEl.style.transform = 'translateY(' + (x * (sheetH + 20)).toFixed(1) + 'px)';
      sheetEl.style.opacity = '';
    } else {
      sheetEl.style.transform = 'translateX(' + (x * 340).toFixed(1) + 'px)';
      sheetEl.style.opacity = '';
    }
  });

  sheetEl.addEventListener('pointerdown', function (e) {
    if (!sheetOpen) return;
    if (e.target.closest('input,textarea,select,button,a,.sg,.sw,.sw2')) return;
    sdrag = { x0: e.clientX, y0: e.clientY, t0: performance.now(), on: 0, v: 0, last: 0 };
    sheetEl.setPointerCapture(e.pointerId);
  });
  sheetEl.addEventListener('pointermove', function (e) {
    if (!sdrag) return;
    var dx = e.clientX - sdrag.x0, dy = e.clientY - sdrag.y0;
    var m = KIT.narrow();
    var q = m ? dy : dx;
    if (!sdrag.on && Math.abs(q) > 8) sdrag.on = 1;
    if (!sdrag.on) return;
    var L = m ? sheetH + 20 : 340;
    var f = q < 0 ? q * .2 : q;
    sp.x = sp.t = Math.max(0, Math.min(1, f / L));
    var now = performance.now(), dt = Math.max(1, now - sdrag.t0);
    sdrag.v = Math.abs(f / L) / (dt / 1000); sdrag.t0 = now;
  });
  function sdragEnd() {
    if (!sdrag) return;
    var d = sdrag; sdrag = null;
    if (!d.on) return;
    if (sp.x > .35 || d.v > 1.2) closeSheet(); else sp.t = 0;
  }
  sheetEl.addEventListener('pointerup', sdragEnd);
  sheetEl.addEventListener('pointercancel', sdragEnd);

  /* ------------------------------------------------------------- confirm */
  var cfEl = $('#confirm'), cfRes = null;
  function confirmBox(o) {
    $('#confirmTitle').textContent = o.title || T('确认');
    $('#confirmBody').textContent = o.body || '';
    var ok = $('#confirmOk');
    ok.textContent = o.ok || T('确认');
    ok.className = 'btn ' + (o.danger === false ? 'pri' : 'red');
    cfEl.hidden = false;
    void cfEl.offsetWidth;
    cfEl.classList.add('on');
    trapOn();
    var prev = document.activeElement;
    $('[data-cf="no"]', cfEl).focus();
    return new Promise(function (res) {
      cfRes = function (v) {
        cfEl.classList.remove('on'); cfEl.hidden = true; cfRes = null;
        if (!sheetOpen) trapOff();          // 弹层还开着就别解（那是它锁的）
        if (prev && prev.focus) try { prev.focus({ preventScroll: true }); } catch (e) { }
        res(v);
      };
    });
  }
  cfEl.addEventListener('click', function (e) {
    var b = e.target.closest('[data-cf]');
    if (b) { if (cfRes) cfRes(b.dataset.cf === 'yes'); return; }
    if (e.target === cfEl && cfRes) cfRes(false);
  });

  /* ---------------------------------------------------------------- copy */
  function copy(text) {
    if (window.APP && window.APP.copyText) return window.APP.copyText(text);
    if (navigator.clipboard && navigator.clipboard.writeText) {
      return navigator.clipboard.writeText(text).then(function () { return true; }, function () { return false; });
    }
    return Promise.resolve(false);
  }

  /* -------------------------------------------------------- 全局事件委托 */
  app.addEventListener('click', function (e) {
    var t = e.target.closest ? e.target.closest('[data-act],[data-go],[data-cp],[data-pop],[data-clear],[data-close]') : null;
    if (!t) { if (!e.target.closest || !e.target.closest('.pop')) closePop(); return; }

    if (t.hasAttribute('data-clear')) {
      var inp = t.parentNode.querySelector('input,textarea');
      if (inp) { inp.value = ''; inp.dispatchEvent(new Event('input', { bubbles: true })); inp.focus(); }
      return;
    }
    if (t.hasAttribute('data-close')) { closeSheet(); return; }
    if (t.dataset.pop) { openPop(t.dataset.pop, t); return; }
    if (t.dataset.cp !== undefined) {
      copy(t.dataset.cp).then(function (ok) { toast(ok ? T('已复制') : T('剪贴板不可用'), ok ? 'ok' : 'err'); });
      return;
    }
    if (t.dataset.go !== undefined) {
      var i = +t.dataset.go;
      go(i, i > page ? 1 : -1);
      return;
    }
    if (t.dataset.act) {
      var f = window.ACT && window.ACT[t.dataset.act];
      if (f) f(t, e);
    }
  });

  app.addEventListener('keydown', function (e) {
    if (e.key === 'Escape') {
      if (cfRes) { cfRes(false); return; }
      if ($('.pop.on', app)) { closePop(); return; }
      if (sheetOpen) { closeSheet(); return; }
      closeTip();
    }
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
      var f = window.ACT && window.ACT.saveForm;
      if (f && sheetOpen) { e.preventDefault(); f(); }
    }
  });
  function closeTip() { tipEl.classList.remove('on'); }

  /* ---------------------------------------------------- .ctl 滚动收起 + 尺寸 */
  var ctl = $('.ctl'), lastY = 0;
  app.addEventListener('scroll', function (e) {
    var p = e.target;
    if (!p.classList || !p.classList.contains('page')) return;
    var y = p.scrollTop, d = y - lastY;
    if (Math.abs(d) < 6) return;
    lastY = y;
    if (ctl) ctl.classList.toggle('up', d > 0 && y > 24);
    if (d > 0) closePop();
  }, true);

  function relayout() {
    aim();
    if (sheetOpen) sheetH = sheetEl.offsetHeight;
    window.dispatchEvent(new Event('apace:layout'));
  }
  window.addEventListener('resize', relayout);

  /* ---------------------------------------------------------- 折叠动画 */
  var foldAnims = new Map();

  function foldMotionOff() {
    return mqReduce.matches || KIT.calm || KIT.QL > 2;
  }

  function finishFold(d, state) {
    if (foldAnims.get(d) !== state) return;
    foldAnims.delete(d);
    d.open = state.opening;
    d.classList.remove('folding', 'closing');
    delete d.dataset.foldState;
    state.reveal.style.height = '';
    state.reveal.style.opacity = '';
    state.reveal.style.transform = '';
  }

  KIT.loops.push(function () {
    if (!foldAnims.size) return;
    var now = performance.now();
    foldAnims.forEach(function (s, d) {
      var p = Math.min(1, (now - s.start) / s.dur);
      var e = s.opening ? 1 - Math.pow(1 - p, 4) :
        (p < .5 ? 4 * p * p * p : 1 - Math.pow(-2 * p + 2, 3) / 2);
      s.h = s.fromH + (s.toH - s.fromH) * e;
      s.o = s.fromO + (s.toO - s.fromO) * e;
      s.y = s.fromY + (s.toY - s.fromY) * e;
      s.reveal.style.height = s.h.toFixed(2) + 'px';
      s.reveal.style.opacity = s.o.toFixed(3);
      s.reveal.style.transform = 'translateY(' + s.y.toFixed(2) + 'px)';
      if (p >= 1) finishFold(d, s);
    });
  });

  function bindFold(d) {
    var summary = d.querySelector(':scope > summary');
    var reveal = d.querySelector(':scope > .fold-reveal');
    var body = reveal && reveal.querySelector(':scope > .fold-body');
    if (!summary || !reveal || !body) return;
    summary.addEventListener('click', function (e) {
      if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || foldMotionOff()) return;
      e.preventDefault();
      var active = foldAnims.get(d);
      var opening = active ? !active.opening : !d.open;
      var cs = getComputedStyle(reveal);
      var fromH = active ? active.h : (d.open ? reveal.getBoundingClientRect().height : 0);
      var fromO = active ? active.o : (d.open ? +cs.opacity : 0);
      var fromY = active ? active.y : (d.open ? 0 : -4);
      if (active) foldAnims.delete(d);
      d.open = true;
      var fullH = body.getBoundingClientRect().height;
      reveal.style.height = fromH + 'px';
      reveal.style.opacity = String(fromO);
      reveal.style.transform = 'translateY(' + fromY + 'px)';
      d.classList.toggle('closing', !opening);
      d.classList.add('folding');
      d.dataset.foldState = opening ? 'opening' : 'closing';
      foldAnims.set(d, {
        reveal: reveal, opening: opening, start: performance.now(), dur: opening ? 320 : 240,
        fromH: fromH, fromO: fromO, fromY: fromY,
        toH: opening ? fullH : 0, toO: opening ? 1 : 0, toY: opening ? 0 : -4,
        h: fromH, o: fromO, y: fromY
      });
    });
  }

  /* ---------------------------------------------------------------- export */
  window.UI = {
    go: go, buildRail: buildRail, aim: aim, toast: toast, copy: copy,
    openSheet: openSheet, closeSheet: closeSheet, confirm: confirmBox,
    openPop: openPop, closePop: closePop, Seg: Seg, bindSwitch: bindSwitch,
    bindFold: bindFold,
    thPaint: thPaint, relayout: relayout, get page() { return page; },
    get sheetOpen() { return sheetOpen; }
  };
})();
