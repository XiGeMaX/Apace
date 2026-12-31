/* frontend-kit · 首帧防闪（同步、在 <head> 里）
   服务器 CSP 是 script-src 'self'，不允许内联脚本，所以这段从 index.html 的内联版搬到了
   独立的同步文件：一样在执行到 <body> 之前就把 html.hd 写对，深色不会闪白。
   id 必须等于 window.APP.id（app.js）。                                      */
(function () {
  'use strict';
  var ID = 'apace';
  try {
    var th = JSON.parse(localStorage.getItem(ID + '.theme') || '0');   // 0 浅 / 1 自动 / 2 深（与 kit/theme.js 的默认值一致）
    var sys = window.matchMedia('(prefers-color-scheme:dark)').matches;
    var dark = th === 2 || (th === 1 && sys);
    document.documentElement.classList.toggle('hd', dark);
  } catch (e) { /* 隐私模式：静默 */ }
  try {
    var lang = JSON.parse(localStorage.getItem(ID + '.lang') || 'null');
    if (lang === 'en-US' || lang === 'zh-CN') document.documentElement.lang = lang;
  } catch (e) { }
})();
