/* frontend-kit · L2 主题（三选一 light/auto/dark + 首帧防闪配合 + 圆形揭示）
   <head> 里必须有一段同步内联脚本先写 html.hd（见 assets/app/index.html）；
   这里负责运行期切换：KIT.theme.set(i, event, true)。            */
(function () {
  'use strict';
  const KIT = window.KIT, app = KIT.app, kv = KIT.kv;
  const TM = ['light', 'auto', 'dark'];
  const sys = matchMedia('(prefers-color-scheme: dark)');
  let cur = 0;
  try { cur = +kv.get('theme', 0) || 0; } catch (e) { }

  function isDark(i) { return i === 2 || (i === 1 && sys.matches); }

  function paint(i) {
    const dark = isDark(i);
    app.classList.toggle('dark', dark);
    document.documentElement.classList.toggle('hd', dark);   // 首帧脚本读的是同一个类
    try { kv.set('dark', [dark, dark]); } catch (e) { }
    cur = i;
    KIT.onTheme.forEach(f => { try { f(i, dark); } catch (e) { } });
  }

  /* flip=true 且支持 View Transition、非 reduce、QL<=1 时：从点击点圆形揭示 520ms */
  function set(i, e, flip) {
    i = Math.max(0, Math.min(2, i));
    kv.set('theme', i);
    if (!flip || !document.startViewTransition || KIT.calm || KIT.QL > 1 || !e || !e.clientX) { paint(i); return; }
    const x = e.clientX, y = e.clientY;
    const r = Math.hypot(Math.max(x, innerWidth - x), Math.max(y, innerHeight - y));
    document.startViewTransition(() => paint(i)).ready.then(() =>
      document.documentElement.animate(
        { clipPath: ['circle(0 at ' + x + 'px ' + y + 'px)', 'circle(' + r + 'px at ' + x + 'px ' + y + 'px)'] },
        { duration: 520, easing: 'cubic-bezier(.4,0,.2,1)', pseudoElement: '::view-transition-new(root)' }
      )).catch(() => { });
  }

  KIT.theme = { TM, set, apply: () => paint(cur), get i() { return cur; } };
  sys.addEventListener('change', () => { if (cur === 1) paint(1); });
  paint(cur);                               // 起手先落一次（首帧脚本已写 html.hd，这里补上 .app.dark）

  KIT.onTheme.push(() => { });   // 你的画布颜色回调注册在这里（重读计算值，不要缓存）
})();
