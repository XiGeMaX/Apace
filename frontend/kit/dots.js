/* frontend-kit · Dots —— WebGL 点阵渲染器（一次 drawArrays(POINTS) 上万点；无 WebGL 自动退回 2D）
   用法：const D = KIT.Dots(canvas, 34000);   D.size(w, h, KIT.dpr());   D.put(x,y,r,R,G,B,a);   D.flush();
   预算：主舞台 34000 · 小图 9000 · 可选实时图 14000 —— put 到上限截断，绝不扩容。
   上层不许碰 GL：只 put / flush。                                                        */
(function () {
  'use strict';
  const KIT = window.KIT;

  const VS = 'attribute vec3 p; attribute vec4 c; uniform vec2 r; uniform float q; varying vec4 v; varying float s;' +
    'void main(){ gl_Position=vec4(p.x/r.x*2.-1., 1.-p.y/r.y*2., 0., 1.); s=p.z*2.*q+2.; gl_PointSize=s; v=c; }';
  const FS = 'precision mediump float; varying vec4 v; varying float s;' +
    'void main(){ float a=clamp(s*.5-.5-length(gl_PointCoord-.5)*s, 0., 1.)*v.a; gl_FragColor=vec4(v.rgb*a, a); }';

  function Dots(cv, max) {
    const D = new Float32Array(max * 7);          // x, y, r, cr, cg, cb, a  → 28 字节/点
    let n = 0, W = 1, H = 1, d = 1;
    let gl = null, two = null, prog = null, buf = null, aP = 0, aC = 0, uR = null, uQ = null, lost = false;

    function sh(t, s) { const o = gl.createShader(t); gl.shaderSource(o, s); gl.compileShader(o); return o; }

    function init() {                              // 建 ctx / program / buffer（contextrestored 时也走这里）
      gl = cv.getContext('webgl', { alpha: true, premultipliedAlpha: true, antialias: false });
      if (!gl) { two = cv.getContext('2d'); return; }
      prog = gl.createProgram();
      gl.attachShader(prog, sh(gl.VERTEX_SHADER, VS));
      gl.attachShader(prog, sh(gl.FRAGMENT_SHADER, FS));
      gl.linkProgram(prog); gl.useProgram(prog);
      buf = gl.createBuffer(); gl.bindBuffer(gl.ARRAY_BUFFER, buf);
      gl.bufferData(gl.ARRAY_BUFFER, D.byteLength, gl.DYNAMIC_DRAW);
      aP = gl.getAttribLocation(prog, 'p'); aC = gl.getAttribLocation(prog, 'c');
      gl.enableVertexAttribArray(aP); gl.vertexAttribPointer(aP, 3, gl.FLOAT, false, 28, 0);
      gl.enableVertexAttribArray(aC); gl.vertexAttribPointer(aC, 4, gl.FLOAT, false, 28, 12);
      uR = gl.getUniformLocation(prog, 'r'); uQ = gl.getUniformLocation(prog, 'q');
      gl.enable(gl.BLEND); gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);  // 预乘 alpha
      gl.clearColor(0, 0, 0, 0);
      apply();                                     // 恢复 viewport / uniform
    }
    function apply() { if (gl && !lost) { gl.viewport(0, 0, cv.width, cv.height); gl.uniform2f(uR, W, H); gl.uniform1f(uQ, d); } }

    init();
    cv.addEventListener('webglcontextlost', e => { e.preventDefault(); lost = true; });
    cv.addEventListener('webglcontextrestored', () => { lost = false; init(); KIT.poke(); });

    function size(w, h, dpr) {
      W = w; H = h; d = dpr;
      cv.width = Math.round(w * d); cv.height = Math.round(h * d);
      apply();
    }
    function put(x, y, r, R, G, B, a) {
      if (n >= max) return;
      const i = n++ * 7;
      D[i] = x; D[i + 1] = y; D[i + 2] = r;
      D[i + 3] = R / 255; D[i + 4] = G / 255; D[i + 5] = B / 255; D[i + 6] = a;
    }
    function flush() {
      if (!n) { return; }
      const k = n; n = 0;
      if (gl) {
        if (lost) return;
        gl.clear(gl.COLOR_BUFFER_BIT);
        gl.bufferSubData(gl.ARRAY_BUFFER, 0, D.subarray(0, k * 7));
        gl.drawArrays(gl.POINTS, 0, k);
      } else if (two) {
        two.clearRect(0, 0, cv.width, cv.height);
        for (let i = 0; i < k; i++) {
          const o = i * 7, r = D[o + 2] * d;
          two.fillStyle = 'rgba(' + (D[o + 3] * 255 | 0) + ',' + (D[o + 4] * 255 | 0) + ',' + (D[o + 5] * 255 | 0) + ',' + D[o + 6] + ')';
          if (r < 1.7) two.fillRect(D[o] * d - r, D[o + 1] * d - r, r * 2, r * 2);
          else { two.beginPath(); two.arc(D[o] * d, D[o + 1] * d, r, 0, 6.2832); two.fill(); }
        }
      }
    }
    return { size, put, flush, D, max, get count() { return n; } };
  }

  KIT.Dots = Dots;
})();
