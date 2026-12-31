/* Apace · 本地二维码（byte 模式 · 纠错 M · 版本 1–40）
   不联网、不依赖第三方：GF(256) + Reed–Solomon + 8 种掩模评分都在本文件内。
   用法：window.QR.draw(canvas, text)；颜色只从 CSS 变量读（--qr-fg / --qr-bg）。     */
(function (root) {
  'use strict';

  /* 版本 1–40（M 级）：总码字 / 纠错块数 / 纠错码字总数 */
  var TOTAL = [0, 26, 44, 70, 100, 134, 172, 196, 242, 292, 346, 404, 466, 532, 581, 655, 733, 815, 901, 991,
    1085, 1156, 1258, 1364, 1474, 1588, 1706, 1828, 1921, 2051, 2185, 2323, 2465, 2611, 2761, 2876, 3034, 3196, 3362, 3532, 3706];
  var BLOCKS = [1, 1, 1, 2, 2, 4, 4, 4, 5, 5, 5, 8, 9, 9, 10, 10, 11, 13, 14, 16,
    17, 17, 18, 20, 21, 23, 25, 26, 28, 29, 31, 33, 35, 37, 38, 40, 43, 45, 47, 49];
  var ECC = [10, 16, 26, 36, 48, 64, 72, 88, 110, 130, 150, 176, 198, 216, 240, 280, 308, 338, 364, 416,
    442, 476, 504, 560, 588, 644, 700, 728, 784, 812, 868, 924, 980, 1036, 1064, 1120, 1204, 1260, 1316, 1372];

  /* ------------------------------------------------------------ GF(256) */
  var EXP = new Uint8Array(512), LOG = new Uint8Array(256);
  (function () {
    var x = 1, i;
    for (i = 0; i < 255; i++) { EXP[i] = x; LOG[x] = i; x <<= 1; if (x & 0x100) x ^= 0x11d; }
    for (i = 255; i < 512; i++) EXP[i] = EXP[i - 255];
  })();
  function gmul(a, b) { return (a === 0 || b === 0) ? 0 : EXP[LOG[a] + LOG[b]]; }

  function genPoly(deg) {
    var p = [1], i, j;
    for (i = 0; i < deg; i++) {
      var q = new Array(p.length + 1), a = EXP[i];
      for (j = 0; j < q.length; j++) q[j] = 0;
      for (j = 0; j < p.length; j++) { q[j] ^= p[j]; q[j + 1] ^= gmul(p[j], a); }
      p = q;
    }
    return p;
  }

  /* 余数就是纠错码字（生成多项式首项为 1，可直接做多项式长除法） */
  function rsEncode(block, ecLen) {
    var gen = genPoly(ecLen), res = new Uint8Array(block.length + ecLen), i, j;
    res.set(block);
    for (i = 0; i < block.length; i++) {
      var f = res[i];
      if (!f) continue;
      for (j = 0; j < gen.length; j++) res[i + j] ^= gmul(gen[j], f);
    }
    return res.subarray(block.length);
  }

  /* ------------------------------------------------------- 数据码字 */
  function charBits(v) { return v < 10 ? 8 : 16; }
  function dataCap(v) { return TOTAL[v] - ECC[v - 1]; }

  function codewords(bytes) {
    var n = bytes.length, v = 1;
    while (v <= 40 && 4 + charBits(v) + 8 * n > dataCap(v) * 8) v++;
    if (v > 40) throw new Error('qr: 内容过长');

    var cap = dataCap(v), capBits = cap * 8, buf = [], bitLen = 0;
    function putBit(b) {
      var i = Math.floor(bitLen / 8);
      if (buf.length <= i) buf.push(0);
      if (b) buf[i] |= 0x80 >>> (bitLen % 8);
      bitLen++;
    }
    function put(num, len) { for (var i = len - 1; i >= 0; i--) putBit((num >>> i) & 1); }

    put(4, 4);                                   // 模式指示：byte
    put(n, charBits(v));                         // 字符计数
    for (var i = 0; i < n; i++) put(bytes[i], 8);
    for (var t = 0; t < 4 && bitLen < capBits; t++) putBit(0);   // 终止符
    while (bitLen % 8) putBit(0);
    var pi = 0;
    while (buf.length < cap) { buf.push(pi % 2 ? 0x11 : 0xEC); pi++; }

    var totalCw = TOTAL[v], ecTotal = ECC[v - 1], blocks = BLOCKS[v - 1];
    var dataTotal = totalCw - ecTotal;
    var g2 = totalCw % blocks, g1 = blocks - g2;
    var d1 = Math.floor(dataTotal / blocks), d2 = d1 + 1;
    var ecCount = Math.floor(totalCw / blocks) - d1;
    var dc = [], ec = [], off = 0, maxD = 0, b, j;
    for (b = 0; b < blocks; b++) {
      var sz = b < g1 ? d1 : d2;
      var blk = new Uint8Array(buf.slice(off, off + sz));
      dc.push(blk); ec.push(rsEncode(blk, ecCount));
      off += sz; if (sz > maxD) maxD = sz;
    }
    var out = new Uint8Array(totalCw), k = 0;
    for (i = 0; i < maxD; i++) for (j = 0; j < blocks; j++) if (i < dc[j].length) out[k++] = dc[j][i];
    for (i = 0; i < ecCount; i++) for (j = 0; j < blocks; j++) out[k++] = ec[j][i];
    return { version: v, codewords: out };
  }

  /* ------------------------------------------------------ 矩阵（位图） */
  function Matrix(size) { this.size = size; this.d = new Uint8Array(size * size); this.r = new Uint8Array(size * size); }
  Matrix.prototype.set = function (row, col, v, res) {
    var i = row * this.size + col; this.d[i] = v ? 1 : 0; if (res) this.r[i] = 1;
  };
  Matrix.prototype.xor = function (row, col, v) { if (v) this.d[row * this.size + col] ^= 1; };

  function bchDigit(d) { var n = 0; while (d) { n++; d >>>= 1; } return n; }
  var G15 = 0x537, G15_MASK = 0x5412, G18 = 0x1f25;

  function formatBits(mask) {                    // 纠错 M 的 2bit 指示 = 0
    var data = mask, d = data << 10, g = bchDigit(G15);
    while (bchDigit(d) - g >= 0) d ^= G15 << (bchDigit(d) - g);
    return ((data << 10) | d) ^ G15_MASK;
  }
  function versionBits(v) {
    var d = v << 12, g = bchDigit(G18);
    while (bchDigit(d) - g >= 0) d ^= G18 << (bchDigit(d) - g);
    return (v << 12) | d;
  }

  function alignPos(v) {
    if (v === 1) return [];
    var cnt = Math.floor(v / 7) + 2, size = v * 4 + 17;
    var step = size === 145 ? 26 : Math.ceil((size - 13) / (2 * cnt - 2)) * 2;
    var pos = [size - 7], i;
    for (i = 1; i < cnt - 1; i++) pos[i] = pos[i - 1] - step;
    pos.push(6);
    return pos.reverse();
  }

  function setupFinder(m, size) {
    var pos = [[0, 0], [size - 7, 0], [0, size - 7]], i, r, c;
    for (i = 0; i < 3; i++) {
      var row = pos[i][0], col = pos[i][1];
      for (r = -1; r <= 7; r++) {
        if (row + r < 0 || row + r >= size) continue;
        for (c = -1; c <= 7; c++) {
          if (col + c < 0 || col + c >= size) continue;
          var dark = (r >= 0 && r <= 6 && (c === 0 || c === 6)) ||
            (c >= 0 && c <= 6 && (r === 0 || r === 6)) ||
            (r >= 2 && r <= 4 && c >= 2 && c <= 4);
          m.set(row + r, col + c, dark, true);
        }
      }
    }
  }
  function setupTiming(m, size) {
    for (var r = 8; r < size - 8; r++) { var v = r % 2 === 0; m.set(r, 6, v, true); m.set(6, r, v, true); }
  }
  function setupAlign(m, v) {
    var p = alignPos(v), i, j, r, c;
    for (i = 0; i < p.length; i++) {
      for (j = 0; j < p.length; j++) {
        if ((i === 0 && j === 0) || (i === 0 && j === p.length - 1) || (i === p.length - 1 && j === 0)) continue;
        for (r = -2; r <= 2; r++) for (c = -2; c <= 2; c++) {
          m.set(p[i] + r, p[j] + c, r === -2 || r === 2 || c === -2 || c === 2 || (r === 0 && c === 0), true);
        }
      }
    }
  }
  function setupFormat(m, size, mask) {
    var bits = formatBits(mask), i, mod;
    for (i = 0; i < 15; i++) {
      mod = ((bits >> i) & 1) === 1;
      if (i < 6) m.set(i, 8, mod, true);
      else if (i < 8) m.set(i + 1, 8, mod, true);
      else m.set(size - 15 + i, 8, mod, true);
      if (i < 8) m.set(8, size - i - 1, mod, true);
      else if (i < 9) m.set(8, 15 - i, mod, true);
      else m.set(8, 15 - i - 1, mod, true);
    }
    m.set(size - 8, 8, 1, true);
  }
  function setupVersion(m, size, v) {
    var bits = versionBits(v), i, row, col, mod;
    for (i = 0; i < 18; i++) {
      row = Math.floor(i / 3); col = i % 3 + size - 11;
      mod = ((bits >> i) & 1) === 1;
      m.set(row, col, mod, true); m.set(col, row, mod, true);
    }
  }
  function setupData(m, size, data) {
    var inc = -1, row = size - 1, bit = 7, byte = 0, col, c;
    for (col = size - 1; col > 0; col -= 2) {
      if (col === 6) col--;
      for (;;) {
        for (c = 0; c < 2; c++) {
          if (!m.r[row * size + col - c]) {
            var dark = 0;
            if (byte < data.length) dark = (data[byte] >>> bit) & 1;
            m.set(row, col - c, dark);
            if (--bit === -1) { byte++; bit = 7; }
          }
        }
        row += inc;
        if (row < 0 || row >= size) { row -= inc; inc = -inc; break; }
      }
    }
  }

  function maskAt(p, i, j) {
    switch (p) {
      case 0: return (i + j) % 2 === 0;
      case 1: return i % 2 === 0;
      case 2: return j % 3 === 0;
      case 3: return (i + j) % 3 === 0;
      case 4: return (Math.floor(i / 2) + Math.floor(j / 3)) % 2 === 0;
      case 5: return (i * j) % 2 + (i * j) % 3 === 0;
      case 6: return ((i * j) % 2 + (i * j) % 3) % 2 === 0;
      default: return ((i * j) % 3 + (i + j) % 2) % 2 === 0;
    }
  }
  function applyMask(p, m) {
    var size = m.size, row, col;
    for (col = 0; col < size; col++) for (row = 0; row < size; row++) {
      if (m.r[row * size + col]) continue;
      m.xor(row, col, maskAt(p, row, col));
    }
  }
  function penalty(m) {
    var size = m.size, d = m.d, pts = 0, row, col, i, j, k;
    /* N1 同色连续 */
    for (row = 0; row < size; row++) {
      var runC = 0, runR = 0, lastC = -1, lastR = -1;
      for (col = 0; col < size; col++) {
        var a = d[row * size + col];
        if (a === lastC) runC++; else { if (runC >= 5) pts += 3 + (runC - 5); lastC = a; runC = 1; }
        var b = d[col * size + row];
        if (b === lastR) runR++; else { if (runR >= 5) pts += 3 + (runR - 5); lastR = b; runR = 1; }
      }
      if (runC >= 5) pts += 3 + (runC - 5);
      if (runR >= 5) pts += 3 + (runR - 5);
    }
    /* N2 2×2 同色 */
    for (row = 0; row < size - 1; row++) for (col = 0; col < size - 1; col++) {
      i = row * size + col;
      k = d[i] + d[i + 1] + d[i + size] + d[i + size + 1];
      if (k === 4 || k === 0) pts += 3;
    }
    /* N3 1:1:3:1:1 且一侧留白 4 格 */
    for (row = 0; row < size; row++) {
      var bc = 0, br = 0;
      for (col = 0; col < size; col++) {
        bc = ((bc << 1) & 0x7ff) | d[row * size + col];
        if (col >= 10 && (bc === 0x5d0 || bc === 0x05d)) pts += 40;
        br = ((br << 1) & 0x7ff) | d[col * size + row];
        if (col >= 10 && (br === 0x5d0 || br === 0x05d)) pts += 40;
      }
    }
    /* N4 黑白比例偏离 */
    var dark = 0;
    for (i = 0; i < d.length; i++) dark += d[i];
    pts += Math.abs(Math.ceil((dark * 100 / d.length) / 5) - 10) * 10;
    return pts;
  }

  function utf8(s) {
    if (typeof TextEncoder !== 'undefined') return new TextEncoder().encode(s);
    var out = [], i, c;
    for (i = 0; i < s.length; i++) {
      c = s.charCodeAt(i);
      if (c < 0x80) out.push(c);
      else if (c < 0x800) out.push(0xc0 | (c >> 6), 0x80 | (c & 63));
      else out.push(0xe0 | (c >> 12), 0x80 | ((c >> 6) & 63), 0x80 | (c & 63));
    }
    return new Uint8Array(out);
  }

  /* 返回 { size, bits }：bits 行优先，1 = 深色模块 */
  function matrix(text) {
    var cw = codewords(utf8(String(text)));
    var v = cw.version, size = v * 4 + 17, m = new Matrix(size);
    setupFinder(m, size);
    setupTiming(m, size);
    setupAlign(m, v);
    setupFormat(m, size, 0);                 // 先占位（保留区），掩模后才写真正的格式信息
    if (v >= 7) setupVersion(m, size, v);
    setupData(m, size, cw.codewords);

    var best = 0, low = Infinity, p;
    for (p = 0; p < 8; p++) {
      setupFormat(m, size, p);
      applyMask(p, m);
      var pen = penalty(m);
      applyMask(p, m);
      if (pen < low) { low = pen; best = p; }
    }
    applyMask(best, m);
    setupFormat(m, size, best);
    return { size: size, bits: m.d, version: v, mask: best };
  }

  function cssColor(cs, names, fallback) {
    for (var i = 0; i < names.length; i++) {
      var v = (cs.getPropertyValue(names[i]) || '').trim();
      if (v) return v;
    }
    return fallback || '';
  }

  /* 画到 canvas：整数缩放 + 4 模块静区，颜色取自 CSS 变量（深色主题下仍是可扫的深码浅底） */
  function draw(canvas, text) {
    if (!canvas || !canvas.getContext) return;
    var m;
    try { m = matrix(text == null ? '' : text); } catch (e) { return; }
    var cs = root.getComputedStyle(canvas);
    var fg = cssColor(cs, ['--qr-fg', '--ink']);
    var bg = cssColor(cs, ['--qr-bg', '--sf']);
    if (!fg || !bg) return;

    var quiet = 4, total = m.size + quiet * 2;
    var W = canvas.width, H = canvas.height;
    var s = Math.max(1, Math.floor(Math.min(W, H) / total));
    var ox = Math.floor((W - s * total) / 2), oy = Math.floor((H - s * total) / 2);
    var c = canvas.getContext('2d');
    if (!c) return;
    c.clearRect(0, 0, W, H);
    c.fillStyle = bg;
    if (typeof c.roundRect === 'function') { c.beginPath(); c.roundRect(0, 0, W, H, W * .06); c.fill(); }
    else c.fillRect(0, 0, W, H);
    c.fillStyle = fg;
    for (var r = 0; r < m.size; r++) {
      for (var q = 0; q < m.size; q++) {
        if (m.bits[r * m.size + q]) c.fillRect(ox + (q + quiet) * s, oy + (r + quiet) * s, s, s);
      }
    }
  }

  root.QR = { draw: draw, matrix: matrix };
})(typeof window !== 'undefined' ? window : this);
