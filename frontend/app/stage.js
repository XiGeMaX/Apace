/* L6 · 隧道舞台（画布场景）——「10101010101」二进制点阵 + 数据流隧道
   背景：3×5 点阵字模拼出的 1/0 字段（每行读出来就是 10101010101…）。动的东西：
         径向波 · 斜向扫描带 · 「位雨」整列落下 · 指针透镜（字模被推开、0 翻成 1、整片轻微视差）
         · 点击涟漪 · 偶发 bit 抖动 · 亮字外面一圈柔光。
   中景：本机 → 公网 的隧道 = 一条数据管道：双轨点线 + 管内成列的 1/0 + 光脉冲；
         路由在线时从本机往公网射「光包」（头亮尾淡），节点外面有一圈转动的点刻度。
   分工：place() 量尺寸、把格子预计算进 TypedArray → sync() 接状态 → scene() 每帧只画。
   约束：每帧不读布局、不建临时对象（温度图 cHeat 复用）；点数由 KIT.Dots(34000) 截断。
         QL 分级：0–1 全量（含扫描带 / 刻度 / 光包）· 2 去掉这三样仍保留波与位雨 · 3 时钟冻结 = 静帧。 */
(function () {
  'use strict';
  var KIT = window.KIT, app = KIT.app;
  var stage = document.getElementById('stage'), cv = document.getElementById('dots');
  if (!stage || !cv) return;

  var D = KIT.Dots(cv, 34000);
  var tnL = document.getElementById('tnL'), tnR = document.getElementById('tnR');
  var numEl = document.getElementById('stNum'), altEl = document.getElementById('stAlt'), orb = document.getElementById('stOrb');

  /* 3×5 点阵字模（坐标单位 = 字模点距 p）：「1」8 点 ·「0」12 点 */
  var GL1 = [1, 0, 0, 1, 1, 1, 1, 2, 1, 3, 0, 4, 1, 4, 2, 4];
  var GL0 = [0, 0, 1, 0, 2, 0, 0, 1, 2, 1, 0, 2, 2, 2, 0, 3, 2, 3, 0, 4, 1, 4, 2, 4];

  var W = 0, H = 0, cy = 0, lx = 0, rx = 0, x0 = 0, x1 = 0, tunH = 16, bow = 10, P = 5;
  var active = true, ph = 0, nC = 0;
  var fx, fy, fd, fbit, fseed, fskip, fedge;     // 格子在 place() 里预计算
  var GC = 0, GR = 0, cHeat = null;              // 列数 / 行数 / 这一帧的「位雨」加温图

  var S = { live: new KIT.Sp(0, 60, 14), err: new KIT.Sp(0, 60, 14), load: new KIT.Sp(0, 60, 14) };
  var pt = new KIT.Sp(0, 420, 34), py = new KIT.Sp(0, 420, 34), pa = new KIT.Sp(0, 200, 24);
  var bob = new KIT.Sp(0, 260, 10);
  var rip = [], pk = [], pkT = 0, wasLive = 0;
  var drp = [], drpT = .4;                       // 「位雨」：随机列上落下的亮点
  var col = { idle: [20, 22, 26], blue: [22, 104, 245], cy: [37, 180, 255], red: [216, 55, 43], am: [168, 100, 0] };
  var state = { online: 0, err: 0, starting: 0, total: 0 };

  function hex(s) {
    s = String(s || '').replace('#', '');
    if (s.length < 6) return [20, 22, 26];
    return [parseInt(s.slice(0, 2), 16), parseInt(s.slice(2, 4), 16), parseInt(s.slice(4, 6), 16)];
  }
  function rgb3(s) {
    var p = String(s || '').split(',').map(function (v) { return +v.trim(); });
    return (p.length === 3 && p.every(isFinite)) ? p : [20, 22, 26];
  }
  function readColors() {
    var cs = getComputedStyle(app);
    var v = function (n) { return cs.getPropertyValue(n).trim(); };
    col.idle = rgb3(v('--idle'));
    col.blue = hex(v('--blue'));
    col.cy = hex(v('--cy'));
    col.red = hex(v('--red'));
    col.am = hex(v('--am'));
  }

  /* 一枚字模：把 3×5 的点按 p 铺在 (gx, gy) 周围 */
  function drawGlyph(bit, gx, gy, p, R, G, B, a, rad) {
    var arr = bit ? GL0 : GL1;
    for (var i = 0; i < arr.length; i += 2) {
      D.put(gx + (arr[i] - 1) * p, gy + (arr[i + 1] - 2) * p, rad, R, G, B, a);
    }
  }

  /* 节点外那圈转动的点刻度 */
  function dial(ox, oy, T, busy, hr, hg, hb, ir, ig, ib) {
    var n = 20, r0 = 29 + 1.6 * Math.sin(T * 1.5), m = .25 + .75 * busy, i, an, b;
    for (i = 0; i < n; i++) {
      an = i / n * 6.2832;
      b = .5 + .5 * Math.sin(an * 2 - T * 2.4); b *= b;
      D.put(ox + Math.cos(an) * r0, oy + Math.sin(an) * r0, .7 + b * .9,
        ir + (hr - ir) * m, ig + (hg - ig) * m, ib + (hb - ib) * m,
        (.07 + b * .46) * (.4 + .6 * busy));
    }
  }

  function place() {
    W = stage.clientWidth; H = stage.clientHeight;
    if (!W || !H) return;
    D.size(W, H, KIT.dpr());
    cy = H / 2;
    lx = Math.max(84, Math.min(200, W * 0.19));
    rx = W - lx;
    x0 = lx + 52; x1 = rx - 52;
    tunH = Math.max(13, Math.min(22, H * 0.062));
    bow = Math.min(14, H * 0.045);
    if (tnL) tnL.style.transform = 'translate3d(' + lx + 'px,' + cy + 'px,0)';
    if (tnR) tnR.style.transform = 'translate3d(' + rx + 'px,' + cy + 'px,0)';
    field();
  }

  /* 预计算整片点阵格子：位置 / 径向相位 / 基准 bit / 抖动种子 / 是否让位给管道 / 边缘衰减 */
  function field() {
    P = Math.max(4.2, Math.min(6, W / 190));          // 字模点距：窄屏也别小于 4.2，否则 1/0 糊在一起
    var cw = P * 3.5, ch = P * 5.9;
    var cols = Math.max(1, Math.round(W / cw)), rows = Math.max(1, Math.round(H / ch));
    var ox = (W - cols * cw) / 2 + cw / 2, oy = (H - rows * ch) / 2 + ch / 2;
    nC = cols * rows; GC = cols; GR = rows;
    cHeat = new Float32Array(nC);
    fx = new Float32Array(nC); fy = new Float32Array(nC); fd = new Float32Array(nC);
    fbit = new Uint8Array(nC); fseed = new Float32Array(nC);
    fskip = new Uint8Array(nC); fedge = new Float32Array(nC);
    var mx = W / 2, my = H / 2, md = Math.sqrt(mx * mx + my * my) || 1;
    var band = tunH + bow + P * 2.2;
    var i = 0, r, c, x, y, ex, ey, h;
    for (r = 0; r < rows; r++) {
      for (c = 0; c < cols; c++) {
        x = ox + c * cw; y = oy + r * ch;
        fx[i] = x; fy[i] = y;
        fd[i] = Math.sqrt((x - mx) * (x - mx) + (y - my) * (y - my)) / md * 6.4;
        fbit[i] = c & 1;                                  // 每一行都读作 1 0 1 0 1 0 1 0 1 0 1 …
        h = Math.sin(c * 12.9898 + r * 78.233) * 43758.5453;
        fseed[i] = h - Math.floor(h);
        if (x > x0 - P * 2 && x < x1 + P * 2 && Math.abs(y - cy) < band) fskip[i] = 1;
        ex = Math.min(x, W - x) / (W * .16); ey = Math.min(y, H - y) / (H * .2);
        fedge[i] = .22 + .78 * Math.min(1, Math.min(ex, ey));
        i++;
      }
    }
  }

  function sync(s) {
    state = s || state;
    var live = state.online > 0 ? 1 : 0;
    S.live.t = live;
    S.err.t = state.online === 0 && state.err > 0 ? 1 : 0;
    S.load.t = state.online === 0 && state.err === 0 && state.starting > 0 ? 1 : 0;
    bob.v += 4;
    if (live && !wasLive && x1 > x0) { pk.push({ x: -20, v: (x1 - x0) * 1.5 }); pkT = .35; }
    wasLive = live;
    if (numEl) numEl.textContent = state.online + ' / ' + state.total;
    if (orb) orb.classList.toggle('q', live === 0);
    if (altEl) {
      altEl.textContent = live
        ? T('本地 → 公网：{online} 条路由在线，共 {total} 条。', { online: state.online, total: state.total })
        : (state.total ? T('本地 → 公网：{total} 条路由待启动。', { total: state.total }) : T('本地 → 公网：尚未配置路由。'));
    }
    KIT.poke(2000);
  }

  /* 每帧：点阵 → 管道 → 光包 → 刻度 → 涟漪 → flush（顺序与规范一致，只画不发请求） */
  KIT.scene(function (q, T) {
    if (!active || !W || !nC) return;
    var QL = KIT.QL;
    var sLive = S.live.x, sErr = S.err.x, sLoad = S.load.x;
    var busy = Math.max(sLive, sLoad);

    ph += q * (16 + sLive * 300 + sLoad * 90);        // 流速 px/s：空闲慢吞吞，在线飞起来
    S.live.step(q); S.err.step(q); S.load.step(q);
    pt.step(q); py.step(q); pa.step(q);
    var px = pt.x, pyv = py.x, a1 = pa.x;   // Sp 的值存在 .x（旧代码写 py.y，一直是 undefined）
    var shx = (px - W * .5) * .014 * a1, shy = (pyv - H * .5) * .010 * a1;   // 视差（指针不在舞台上 = 0）
    var T1 = T * 1.05;
    var fw = T * (2.0 + sLive * 8.5);                 // 管道里光脉冲的相位

    /* 热点色：蓝 → 在线转青 → 错误转红 → 启动中转琥珀 */
    var hr = col.blue[0], hg = col.blue[1], hb = col.blue[2];
    hr += (col.cy[0] - hr) * sLive; hg += (col.cy[1] - hg) * sLive; hb += (col.cy[2] - hb) * sLive;
    hr += (col.red[0] - hr) * sErr; hg += (col.red[1] - hg) * sErr; hb += (col.red[2] - hb) * sErr;
    hr += (col.am[0] - hr) * sLoad; hg += (col.am[1] - hg) * sLoad; hb += (col.am[2] - hb) * sLoad;
    var ir = col.idle[0], ig = col.idle[1], ib = col.idle[2];
    var amb = 1;                                      // 波一直算（QL3 时时钟冻结 = 一张静帧）
    var rich = QL < 2 ? 1 : 0;                        // 扫描带 / 刻度 / 光包只在 QL0–1
    var bm = .07 + .20 * busy;                        // 底色也吃一点状态色（在线时整片偏蓝）
    var icr = ir + (hr - ir) * bm, icg = ig + (hg - ig) * bm, icb = ib + (hb - ib) * bm;

    /* 1.5 · 位雨：随机列上落下的亮点（只加温，不改字） */
    var i0, rr, ci, dyy, hh, D0;
    if (QL < 3) {
      drpT -= q;
      if (drpT <= 0) { drpT = .55 + Math.random() * 1.1; drp.push({ c: (Math.random() * GC) | 0, y: -10, v: 110 + Math.random() * 190 }); }
      if (drp.length) {
        cHeat.fill(0);
        for (i0 = drp.length - 1; i0 >= 0; i0--) {
          D0 = drp[i0];
          D0.y += q * D0.v;
          if (D0.y > H + 150) { drp.splice(i0, 1); continue; }
          for (rr = 0; rr < GR; rr++) {
            ci = rr * GC + D0.c; dyy = fy[ci] - D0.y;
            if (dyy <= 0 && dyy > -150) { hh = 1 + dyy / 150; cHeat[ci] = hh * hh * .85; }
          }
        }
      }
    } else if (drp.length) { drp.length = 0; }

    /* 1 · 二进制点阵 10101010101…：透镜 / 波 / 扫描 / 涟漪 / 位雨 */
    var RR = Math.min(170, W * .16);
    var i, k, x, y, dx, dy, d2, dd, hot, wv, sw, rp, dr, q1, heat, bit, a, rad, z, s1, s2, c2r, c2g, c2b;
    for (i = 0; i < nC; i++) {
      if (fskip[i]) continue;
      x = fx[i]; y = fy[i];
      dx = x - px; dy = y - pyv; d2 = dx * dx + dy * dy;
      dd = Math.sqrt(d2);
      hot = 0;
      if (a1 > .01 && dd < RR) { z = 1 - dd / RR; hot = z * z * (3 - 2 * z) * a1; }
      wv = 0; sw = 0;
      if (amb) {
        s1 = Math.sin(T1 - fd[i]); wv = s1 > 0 ? s1 * s1 : 0;
        s2 = Math.sin((x + y * .57) * .012 - T * 1.25);
        sw = s2 > .8 ? (s2 - .8) * 5 : 0;
      }
      rp = 0;
      for (k = 0; k < rip.length; k++) {
        dr = dd - rip[k].r;
        if (dr > -26 && dr < 26) { q1 = 1 - Math.abs(dr) / 26; rp += q1 * q1 * rip[k].a; }
      }
      heat = wv * .36 * amb + sw * .24 * rich + hot * .70 + rp + cHeat[i];
      if (heat > 1) heat = 1;
      bit = fbit[i];
      if (hot > .5 || rp > .6) bit ^= 1;                       // 被指针 / 涟漪扫到：0 翻成 1
      if (amb && Math.sin(fseed[i] * 43.7 + T * 1.7) > .9982) {  // 偶发 bit 抖动
        bit ^= 1; if (heat < .55) heat = .55;
      }
      a = (.105 + heat * .68) * fedge[i];
      rad = .80 + heat * 1.25;
      if (hot > .01) { x += dx * hot * .42; y += dy * hot * .42; }
      x += shx; y += shy;                                                           // 整片跟着指针轻轻视差
      c2r = icr + (hr - icr) * heat; c2g = icg + (hg - icg) * heat; c2b = icb + (hb - icb) * heat;
      drawGlyph(bit, x, y, P, c2r, c2g, c2b, a, rad);
      if (heat > .32) drawGlyph(bit, x, y, P, c2r, c2g, c2b, a * .30, rad * 2.5);   // 亮字外面垫一圈柔光
    }

    /* 2 · 隧道：双轨点线 + 管内成列的 1/0 + 光脉冲 */
    var len = x1 - x0;
    if (len > 24) {
      var pS = Math.max(2.2, tunH * .86 / 4);            // 管内字模的点距
      var sd = pS * 3.5;
      var cnt = Math.max(3, Math.round(len / sd));
      var tm = .22 + .78 * busy;
      var j, u, xx, yc, pl, b2, a2, rad2, mm, c2r, c2g, c2b, half, ra, rr2, rm, rn;
      for (j = 0; j <= cnt; j++) {
        u = (j + .5) / (cnt + 1);
        xx = x0 + u * len;
        if (sErr > .05 && sErr * Math.exp(-Math.pow((u - .5) / .13, 2)) > .55) continue;
        yc = cy + Math.sin(u * 6.2832 - T * 1.05) * bow * Math.sin(u * 3.1416);
        pl = .5 + .5 * Math.sin((xx - x0) * .05 - fw); pl = pl * pl * pl;
        b2 = (1 - (j & 1)) | (pl > .5 ? 1 : 0);          // 1 0 1 0 1 …；脉冲扫过时 0 变 1
        mm = tm * .55 + pl * .75; if (mm > 1) mm = 1;
        c2r = ir + (hr - ir) * mm; c2g = ig + (hg - ig) * mm; c2b = ib + (hb - ib) * mm;
        a2 = (.14 + pl * (.8 * busy + .14)) * (b2 ? 1.12 : 1); if (a2 > 1) a2 = 1;
        rad2 = pS * .30 + pl * pS * .18;
        drawGlyph(b2, xx, yc, pS, c2r, c2g, c2b, a2, rad2);
      }
      rn = Math.max(8, Math.round(len / (P * 1.15)));
      for (j = 0; j <= rn; j++) {
        u = j / rn;
        xx = x0 + u * len;
        if (sErr > .05 && sErr * Math.exp(-Math.pow((u - .5) / .13, 2)) > .55) continue;
        yc = cy + Math.sin(u * 6.2832 - T * 1.05) * bow * Math.sin(u * 3.1416);
        half = tunH * (.86 + .14 * Math.sin(u * len * .03 - T * 1.8));
        pl = .5 + .5 * Math.sin((xx - x0) * .05 - fw); pl = pl * pl * pl;
        ra = (.10 + pl * .48) * (.5 + .5 * busy);
        rr2 = .8 + pl * .8;
        rm = .2 + pl * .8;
        c2r = ir + (hr - ir) * rm; c2g = ig + (hg - ig) * rm; c2b = ib + (hb - ib) * rm;
        D.put(xx, yc - half, rr2, c2r, c2g, c2b, ra);
        D.put(xx, yc + half, rr2, c2r, c2g, c2b, ra);
      }

      /* 3 · 光包：在线时从本机射向公网（头亮、尾淡） */
      if (rich) {
        pkT -= q;
        if (pkT <= 0 && sLive > .35) { pkT = .5 + Math.random() * .55; pk.push({ x: -20, v: len * (1.0 + Math.random() * .55) }); }
        for (i = pk.length - 1; i >= 0; i--) {
          var K0 = pk[i];
          K0.x += q * K0.v;
          if (K0.x - 90 > len) { pk.splice(i, 1); continue; }
          u = K0.x / len; if (u < 0) u = 0; else if (u > 1) u = 1;
          yc = cy + Math.sin(u * 6.2832 - T * 1.05) * bow * Math.sin(u * 3.1416);
          for (var ti = 0; ti < 14; ti++) {
            var tx = K0.x - ti * 5.5;
            if (tx < 0 || tx > len) continue;
            var tf = 1 - ti / 14;
            D.put(x0 + tx, yc, 1.2 + tf * 2.2, Math.min(255, hr + 70), Math.min(255, hg + 70), Math.min(255, hb + 70), tf * tf * .7);
          }
        }
      }
    }

    /* 4 · 节点刻度 + 涟漪 */
    if (rich) { dial(lx, cy, T, busy, hr, hg, hb, ir, ig, ib); dial(rx, cy, T, busy, hr, hg, hb, ir, ig, ib); }
    for (i = rip.length - 1; i >= 0; i--) {
      var R1 = rip[i];
      R1.r += q * 470; R1.a = 1 - R1.r / 430;
      if (R1.a <= 0) { rip.splice(i, 1); continue; }
      for (k = 0; k < 30; k++) {
        var an2 = k / 30 * 6.2832;
        D.put(R1.x + Math.cos(an2) * R1.r, R1.y + Math.sin(an2) * R1.r, 1.15, hr, hg, hb, R1.a * .5);
      }
    }

    D.flush();

    /* 5 · 节点漂浮（DOM，只写 transform） */
    var fl = Math.sin(T * .8) * 2.2, fr = Math.cos(T * .7) * 2.2;
    var sc = 1 + Math.min(.08, Math.abs(bob.x) * .04);
    if (tnL) tnL.style.transform = 'translate3d(' + (lx + fl).toFixed(1) + 'px,' + cy.toFixed(1) + 'px,0) scale(' + sc.toFixed(3) + ')';
    if (tnR) tnR.style.transform = 'translate3d(' + (rx + fr).toFixed(1) + 'px,' + cy.toFixed(1) + 'px,0) scale(' + sc.toFixed(3) + ')';
    bob.step(q);
  });

  /* 事件：指针透镜 + 点空白涟漪 */
  stage.addEventListener('pointermove', function (e) {
    var r = stage.getBoundingClientRect();
    pt.t = e.clientX - r.left; py.t = e.clientY - r.top;
    pa.t = e.pointerType === 'touch' ? 0 : 1;
  });
  stage.addEventListener('pointerleave', function () { pa.t = 0; });
  stage.addEventListener('click', function (e) {
    if (KIT.QL >= 3) return;
    var r = stage.getBoundingClientRect();
    var y = e.clientY - r.top;
    if (y > 46) rip.push({ x: e.clientX - r.left, y: y, r: 0, a: 1 });
  });

  var ro = new ResizeObserver(function () { place(); });
  ro.observe(stage);
  KIT.onQ.push(place);
  KIT.onTheme.push(readColors);
  window.addEventListener('apace:layout', place);

  readColors();
  place();

  window.STAGE = {
    sync: sync,
    setActive: function (v) {
      active = !!v;
      if (v) { rip.length = 0; pk.length = 0; pkT = 0; place(); KIT.poke(2000); }
    },
    relabel: function () { sync(state); }
  };
})();
