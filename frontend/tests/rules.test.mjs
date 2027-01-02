/* Apace 前端 · 静态检查（不依赖任何 npm 包，node --test 直接跑）
   守的是 frontend-kit 的「硬规则」与几个容易回归的契约。                                    */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const root = resolve(here, '..');
const read = (p) => readFile(join(root, p), 'utf8');

const css = async () => (await read('app/app.css'));
const js = async () => (await read('app/app.js'));

/* ───────────────────────────────────────────── 套件层（kit/）零改动 */
test('kit/ 是 frontend-kit v2.0.0 的原样拷贝', async () => {
  const want = {
    'kit/dots.js': '05db8af81ffe63bdad6f4dc858e556376ac12367',
    'kit/motion.css': '617be2d5c315ec713815603eaa878c2449ba27ff',
    'kit/motion.js': '83d4f55429512e8a6519fc2e74b70f04b61c7f15',
    'kit/theme.js': '3ab3a0a8500c7615787344b800d77e99f55db71c',
    'kit/tokens.css': '87209024b8477405a8a4e9549908c5c60fefc886',
  };
  for (const [p, sha] of Object.entries(want)) {
    const got = createHash('sha1').update(await readFile(join(root, p))).digest('hex');
    assert.equal(got, sha, p + ' 被改过了（套件层不许动，改 app/ 的覆盖层）');
  }
});

/* ───────────────────────────────────────────── 颜色字面量 / z-index 阶梯 */
test('app.css 里没有颜色字面量（调色板只在 app/tokens-apace.css）', async () => {
  const hits = (await css()).split('\n').filter((l) => /#[0-9a-fA-F]{3,6}\b|rgba?\(/.test(l));
  assert.deepEqual(hits, []);
});

test('z-index 只用阶梯里的数字', async () => {
  const ok = new Set(['1', '2', '3', '5', '6', '7', '8', '9', '10', '11', '12', '19', '20', '70']);
  for (const f of ['app/app.css']) {
    for (const m of (await read(f)).matchAll(/z-index:\s*(-?\d+)/g)) {
      assert.ok(ok.has(m[1]), f + ' 用了阶梯外的 z-index: ' + m[1]);
    }
  }
});

test('不用 @media (prefers-reduced-motion) 做 CSS 降级（统一走 JS 的 calm）', async () => {
  assert.equal(/@media[^{]*prefers-reduced-motion/.test(await css()), false);
});

test('弹簧元素没有 CSS transition：.blob / .th / .sw i / .tn / #sheet', async () => {
  const text = await css();
  assert.equal(/\.blob[^{]*\{[^}]*transition/.test(text), false, '.blob 不许写 transition');
  for (const sel of ['.sg > .th', '.sw i', '.tn {', '.sheet {']) {
    const i = text.indexOf(sel);
    assert.ok(i >= 0, '找不到选择器 ' + sel);
    const block = text.slice(i, text.indexOf('}', i));
    assert.equal(/transition/.test(block), false, sel + ' 是弹簧元素，不许写 transition');
  }
});

test('断点常量一致：CSS 的 @container max-width 与 motion.js 的 narrow() 都是 640', async () => {
  const c = await css();
  for (const m of c.matchAll(/@container\s*\(max-width:\s*(\d+)px\)/g)) assert.equal(m[1], '640');
  assert.match(await read('kit/motion.js'), /narrow = \(\) => app\.clientWidth <= 640/);
});

test('不用 scrollIntoView', async () => {
  for (const f of ['app/app.js', 'app/ui.js']) {
    assert.equal(/scrollIntoView/.test(await read(f)), false, f);
  }
});

/* ───────────────────────────────────────────── 每帧循环里不读布局 */
function loopBodies(src) {
  const out = [];
  const re = /KIT\.loops\.push\(function \(d\) \{/g;
  let m;
  while ((m = re.exec(src))) {
    let i = m.index + m[0].length, depth = 1;
    while (i < src.length && depth > 0) {
      const ch = src[i];
      if (ch === '{') depth++;
      else if (ch === '}') depth--;
      i++;
    }
    out.push(src.slice(m.index, i));
  }
  return out;
}

test('ui.js 的每个 KIT.loops 循环里不读布局、不改 className', async () => {
  const bodies = loopBodies(await read('app/ui.js'));
  assert.ok(bodies.length >= 4, '期望至少 4 个每帧循环（blob / Seg / 开关）');
  for (const b of bodies) {
    assert.equal(/getBoundingClientRect|offsetWidth|offsetHeight/.test(b), false, b.slice(0, 80));
  }
});

test('app.js 里没有布局读取（只允许在事件/尺寸回调里的 ui.js 出现）', async () => {
  assert.equal(/getBoundingClientRect|offsetWidth|offsetHeight/.test(await js()), false);
});

/* ───────────────────────────────────────────── 契约：id / 脚本顺序 / CSP */
test('APP.id 与首帧脚本里的 ID 一致，kv 前缀跟着 APP.id 走', async () => {
  const id = (await js()).match(/id:\s*'([a-z0-9-]+)'/)[1];
  assert.equal(id, 'apace');
  assert.match(await read('app/boot.js'), /var ID = 'apace'/);
  assert.match(await read('app/i18n.js'), /'apace\.lang'/);
});

test('index.html：无内联脚本 / 无内联事件（CSP script-src self），脚本顺序符合套件约定', async () => {
  const html = await read('index.html');
  assert.equal(/<script(?![^>]*\bsrc=)[^>]*>/.test(html), false, '出现内联 <script>');
  assert.equal(/\son[a-z]+\s*=\s*["']/.test(html), false, '出现内联事件处理器');
  const srcs = [...html.matchAll(/<script src="([^"]+)"/g)].map((m) => m[1]);
  assert.deepEqual(srcs, [
    'app/boot.js', 'app/icons.js', 'app/i18n.js', 'app/qr.js', 'app/ascii.js', 'app/app.js',
    'kit/motion.js', 'kit/dots.js', 'kit/theme.js',
    'app/ui.js', 'app/start.js',
  ]);
  assert.ok(srcs.indexOf('app/app.js') < srcs.indexOf('kit/motion.js'), 'app.js 必须在 motion.js 之前（kv 前缀）');
  const links = [...html.matchAll(/<link rel="stylesheet" href="([^"]+)"/g)].map((m) => m[1]);
  assert.deepEqual(links, ['kit/tokens.css', 'app/tokens-apace.css', 'kit/motion.css', 'app/app.css']);
  assert.ok(html.indexOf('app/boot.js') < html.indexOf('<body>'), '首帧防闪脚本要在 <body> 之前同步执行');
});

test('index.html 引用的本地文件都存在', async () => {
  const html = await read('index.html');
  const refs = [...html.matchAll(/(?:href|src)="([^"]+)"/g)].map((m) => m[1]).filter((u) => !/^(https?:)?\/\//.test(u));
  for (const u of refs) {
    const clean = u.split('?')[0];
    const candidates = clean.startsWith('/') ? ['public/' + clean.slice(1)] : [clean, 'public/' + clean];
    let found = false;
    for (const rel of candidates) {
      const text = await readFile(join(root, rel), 'utf8').catch(() => null);
      if (text !== null) { found = true; break; }
    }
    assert.ok(found, '找不到 ' + u);
  }
});

test('页面资源与 Web API 使用相对路径，可挂载在网关前缀下', async () => {
  const html = await read('index.html');
  assert.equal(/(?:href|src)="\/(?!\/)/.test(html), false, 'index.html 不能写根绝对路径');
  const src = await js();
  assert.equal(/fetch\('\/ui-api|EventSource\('\/ui-api/.test(src), false, 'Web API 不能写根绝对路径');
});

test('index.html 的 class 都能在 CSS 里找到定义', async () => {
  const html = await read('index.html');
  const all = (await Promise.all(['app/app.css', 'app/tokens-apace.css', 'kit/motion.css', 'kit/tokens.css'].map(read))).join('\n');
  const tokens = new Set();
  for (const m of html.matchAll(/class="([^"]*)"/g)) m[1].split(/\s+/).filter(Boolean).forEach((t) => tokens.add(t));
  const miss = [...tokens].filter((t) => !new RegExp('\\.' + t.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '(?![\\w-])').test(all));
  assert.deepEqual(miss, []);
});

test('设置折叠与独立保存按钮保持可用性契约', async () => {
  const html = await read('index.html');
  const cards = html.match(/<details class="card in fold"/g) || [];
  assert.equal(cards.length, 5, '设置页所有卡片都应折叠');
  assert.equal((html.match(/class="fold-reveal"/g) || []).length, 5, '折叠内容应使用统一动画容器');
  for (const key of ['setIf', 'setWh', 'setData', 'setDisplay', 'setApp']) {
    assert.ok(html.includes(`id="${key}Body"`), key + ' 缺少折叠内容');
  }
  assert.equal(html.includes('toggleSettingsFold'), false, '折叠应由原生 details 完成');
  assert.ok(html.includes('data-act="saveListen"'), '本机接口应有独立保存按钮');
  const ifBody = html.slice(html.indexOf('id="setIfBody"'), html.indexOf('</details>', html.indexOf('id="setIfBody"')));
  assert.ok(ifBody.includes('data-act="saveListen"'), '保存按钮应位于监听地址模块内');
  assert.ok(ifBody.includes('data-act="resetListen"'), '重置按钮应位于监听地址模块内');
  assert.ok(ifBody.includes('data-act="restoreListen"'), '复原按钮应位于监听地址模块内');
  assert.ok(ifBody.indexOf('data-act="saveListen"') < ifBody.indexOf('ifgrid'), '保存按钮应紧邻监听地址输入而不是底部悬浮条');
  assert.equal(html.includes('class="save glass"'), false, '监听地址不应再使用底部悬浮保存条');
  assert.equal(html.includes('id="langBtn"'), false, '顶栏语言弹层应移除');
  assert.equal(html.includes('<div class="ctl">'), false, '全局主题控件应移到设置页');
  assert.equal(html.includes('id="stage"'), false, '首页隧道场景应删除');
  const displayBody = html.slice(html.indexOf('id="setDisplayBody"'), html.indexOf('</details>', html.indexOf('id="setDisplayBody"')));
  assert.ok(html.includes('id="set-display"') && html.includes('data-t="显示设置"'), '语言设置应升级为显示设置');
  assert.ok(displayBody.includes('id="th"'), '主题控件应放在显示设置折叠内容中');
  assert.ok(displayBody.includes('id="langSeg"'), '语言控件应放在显示设置折叠内容中');
  assert.ok(displayBody.includes('class="sg" id="th"'), '主题切换应与语言切换同为分段控件');
  assert.ok(displayBody.includes('class="sg" id="langSeg"'), '语言切换应保持分段控件');
  assert.ok(displayBody.includes('data-t="主题"'), '主题切换应有文字标签');
  assert.ok(displayBody.includes('data-t="浅色"') && displayBody.includes('data-t="深色"'), '主题选项应显示文字');
  assert.equal(displayBody.includes('class="seg '), false, '主题切换不应再使用独立图标三切样式');
  const whBody = html.slice(html.indexOf('id="setWhBody"'), html.indexOf('</details>', html.indexOf('id="setWhBody"')));
  assert.ok(whBody.includes('id="whSw"'), 'Webhook 开关应放在折叠内容中');
});

test('监听地址会规范化 IPv6 方括号，保存和回填不会重复包装', async () => {
  const src = await js();
  const start = src.indexOf('  function splitListen');
  const end = src.indexOf('  function baseUrl', start);
  assert.ok(start >= 0 && end > start, '找不到监听地址解析函数');
  const sandbox = { T: (value) => value };
  vm.createContext(sandbox);
  const result = vm.runInContext(
    src.slice(start, end) +
      '; ({ split: splitListen("[::1]:17890"), joined: joinListen("::1", "17890"), bracketed: joinListen("[::1]", "17890") })',
    sandbox
  );
  assert.deepEqual({ ...result.split }, { host: '::1', port: '17890' });
  assert.equal(result.joined.ok, true);
  assert.equal(result.joined.value, '[::1]:17890');
  assert.equal(result.bracketed.value, '[::1]:17890');
});

test('玻璃材质不响应鼠标位置生成光晕', async () => {
  const css = await read('app/app.css');
  const src = await read('app/ui.js');
  assert.equal(css.includes('radial-gradient(130px circle at var(--mx'), false);
  assert.equal(src.includes("style.setProperty('--mx'"), false);
});

test('前端构建按资源内容生成缓存版本', async () => {
  const src = await readFile(join(root, 'scripts', 'build.mjs'), 'utf8');
  assert.match(src, /createHash\('sha256'\)/);
  assert.match(src, /digest\('hex'\)/);
});

test('所有 data-act 都能在 window.ACT 里找到同名动作', async () => {
  const src = await js();
  const start = src.indexOf('var ACT = {');
  const act = src.slice(start, src.indexOf('\n  };\n  window.ACT = ACT;', start));
  const names = new Set([...act.matchAll(/^\s{4}([A-Za-z]+): function/gm)].map((m) => m[1]));
  const used = new Set();
  for (const m of src.matchAll(/data-act="([A-Za-z]+)"/g)) used.add(m[1]);
  for (const m of act.matchAll(/data-act="([A-Za-z]+)"/g)) used.add(m[1]);
  for (const m of (await read('index.html')).matchAll(/data-act="([A-Za-z]+)"/g)) used.add(m[1]);
  const miss = [...used].filter((u) => !names.has(u) && u !== 'saveTunnel' && u !== 'saveForm');
  assert.deepEqual(miss, []);
  for (const need of ['newTunnel', 'editTunnel', 'delTunnel', 'toggleTunnel', 'webhooks', 'applyListen', 'qrDownload']) {
    assert.ok(names.has(need), 'ACT 缺少 ' + need);
  }
});

test('app.js 调用的 RPC 方法都在 Go 侧白名单里（internal/webui/server.go）', async () => {
  const src = await js();
  const allowed = new Set([...(await readFile(join(root, '..', 'internal', 'webui', 'server.go'), 'utf8')).matchAll(/^\t"([A-Za-z]+)":\s+\{\},/gm)].map((m) => m[1]));
  assert.ok(allowed.size > 40, '没解析到 uiMethods 白名单');
  const used = new Set([...src.matchAll(/api\('([A-Za-z]+)'/g)].map((m) => m[1]));
  for (const m of used) assert.ok(allowed.has(m), 'server.go 的 uiMethods 里没有 ' + m);
});

/* ───────────────────────────────────────────── i18n 覆盖 */
test('界面里出现的中文文案都有英文翻译（key = 源语言文字）', async () => {
  const src = await read('app/i18n.js');
  const sandbox = { window: {}, localStorage: { getItem: () => null }, navigator: { language: 'zh-CN' }, Array };
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox);
  const EN = sandbox.window.I18N.EN;
  const keys = new Set();
  for (const f of ['app/app.js', 'app/ui.js']) {
    const s = await read(f);
    for (const m of s.matchAll(/\bT\(\s*'((?:[^'\\]|\\.)*)'/g)) keys.add(m[1].replace(/\\'/g, "'"));
    for (const m of s.matchAll(/\bT\(\s*"((?:[^"\\]|\\.)*)"/g)) keys.add(m[1]);
  }
  for (const m of (await read('index.html')).matchAll(/data-(?:t|ta|tp)="([^"]*)"/g)) keys.add(m[1]);
  const miss = [...keys].filter((k) => !(k in EN));
  assert.deepEqual(miss, [], '缺英文翻译：' + miss.join(' | '));
  assert.ok(Object.keys(EN).length > 200);
});

/* ───────────────────────────────────────────── 本地二维码 */
test('QR：byte 模式矩阵稳定（黄金摘要）且尺寸符合版本公式', async () => {
  const sandbox = { window: {}, TextEncoder };
  vm.createContext(sandbox);
  vm.runInContext(await read('app/qr.js'), sandbox);
  const QR = sandbox.window.QR;
  assert.equal(typeof QR.draw, 'function');
  const cases = [
    ['http://localhost:3000', 25, '00c125ecdcc4534fce173776a94bc45ee84e341b'],
    ['https://design-preview.loca.lt', 29, '0ab9f6ca1dccd18eebaa1c8c6ac6041d9ccd721c'],
    ['https://abcdefghijklmnopqrstuvwxyz0123456789.trycloudflare.com', 33, 'f45fd6b39b4839c389678c9cadf52c5c21808fc6'],
  ];
  for (const [text, size, sha] of cases) {
    const m = QR.matrix(text);
    assert.equal(m.size, size, text);
    assert.equal(m.size, m.version * 4 + 17);
    assert.equal(m.bits.length, size * size);
    assert.equal(createHash('sha1').update(Buffer.from(m.bits)).digest('hex'), sha, text);
  }
  /* 结构自检：三个定位角 + 时序线 + 格式信息非零 */
  const m = QR.matrix('http://localhost:3000'), n = m.size;
  const at = (r, c) => m.bits[r * n + c];
  assert.equal(at(0, 0), 1); assert.equal(at(0, 6), 1); assert.equal(at(3, 3), 1); assert.equal(at(1, 1), 0);
  assert.equal(at(0, n - 1), 1); assert.equal(at(n - 1, 0), 1); assert.equal(at(n - 8, 8), 1);
  for (let i = 8; i < n - 8; i += 2) assert.equal(at(6, i), 1, '时序线 ' + i);
});

test('QR：成品图带中心标志、横排字标、署名与全部服务商 logo', async () => {
  const src = await read('app/qr.js');
  const app = await js();
  const svgAssets = [
    'apace-logo.svg',
    'apace-lockup-horizontal.svg',
    'providers/cloudflare.svg',
    'providers/localtunnel.svg',
    'providers/serveo.svg',
    'providers/localhost-run.svg'
  ];
  for (const asset of svgAssets) {
    assert.match(await read('public/' + asset), /<svg\b/, asset + ' 不是有效 SVG');
  }
  assert.ok((await readFile(join(root, 'public', 'providers', 'srv-us.png'))).length > 0, '缺 srv.us logo');
  assert.match(src, /apace-lockup-horizontal\.svg/);
  assert.match(src, /XiGeMaX\/Apace/);
  for (const path of [
    'providers/cloudflare.svg',
    'providers/localtunnel.svg',
    'providers/serveo.svg',
    'providers/localhost-run.svg',
    'providers/srv-us.png'
  ]) {
    assert.ok(src.includes(path), '二维码服务商 logo 映射缺 ' + path);
  }
  assert.match(app, /btn\('qr'\)\.dataset\.pid = pid/);
  assert.match(app, /width="1080" height="1350"/);
  assert.match(app, /Promise\.resolve\(ready\)\.then\(function \(\) \{[\s\S]*toDataURL\('image\/png'\)/);
});

test('错误 toast 使用明确的高对比度前景色', async () => {
  const c = await css();
  const tokens = await read('app/tokens-apace.css');
  assert.match(c, /\.app \.toast\.err\s*\{[^}]*color:\s*var\(--redfg\)/);
  assert.match(c, /\.app \.toast\.err\.glass\s*\{[^}]*var\(--redbg\)/);
  assert.equal((tokens.match(/--redfg:/g) || []).length, 2, '浅色/深色都应定义错误 toast 前景色');
});

test('Cloudflare 卡片提供独立核心安装/更新按钮，下载源可手动选择并测速优选', async () => {
  const src = await js();
  assert.match(src, /p\.id === 'cloudflare'[\s\S]*?data-act="installCore"/);
  assert.match(src, /id="pCoreSource"/);
  assert.match(src, /data-act="optimizeCoreSource"/);
  assert.match(src, /input\.coreDownloadSource = el\('pCoreSource'\)\.value/);
});

test('路由故障文案只在 ERROR 状态显示，历史健康错误不误报', async () => {
  const src = await js();
  const start = src.indexOf('function fillRoute(');
  const end = src.indexOf('\n  function fillTunnel(', start);
  assert.ok(start >= 0 && end > start, '找不到 fillRoute');
  const body = src.slice(start, end);
  assert.equal(/else if \(run && run\.lastError\)/.test(body), false, '不能用 lastError 直接判定启动失败');
  const errIdx = body.indexOf("run.state === 'ERROR'");
  const faultIdx = body.indexOf('此路由无法启动或保持连接。');
  const stoppingIdx = body.indexOf("run.state === 'STOPPING'");
  assert.ok(errIdx >= 0 && errIdx < faultIdx && faultIdx < stoppingIdx, '故障文案必须只在 ERROR 分支');
  assert.match(body, /run\.state === 'STOPPED' \|\| run\.state === 'INTERRUPTED'/);
});

test('服务商路由使用全局同款弹簧开关，打开即选中', async () => {
  const src = await js();
  const start = src.indexOf('function renderTunnelSheet');
  const end = src.indexOf('\n  function uploadStaticFiles', start);
  const body = src.slice(start, end);
  assert.ok(start >= 0 && end > start);
  assert.match(body, /class="sw" role="switch"/);
  assert.match(body, /data-provider="' \+ esc\(p\.id\)/);
  assert.match(body, /aria-checked="'/);
  assert.equal(body.includes('type="checkbox"'), false, '服务商路由不应再使用复选框');
  assert.match(src, /#fProvs \[role="switch"\]/);
  assert.match(src, /window\.UI\.bindSwitch\(routeSwitch/);
});

test('公网蓝色链接由浏览器直接新标签打开，桌面版继续交给外部打开器', async () => {
  const src = await js();
  const start = src.indexOf('if (url) {\n      html = backend');
  const end = src.indexOf('    } else if (!pOn)', start);
  const body = src.slice(start, end);
  assert.ok(start >= 0 && end > start);
  assert.match(body, /<a class="lnk mono" href="' \+ esc\(url\)/);
  assert.match(body, /target="_blank" rel="noopener noreferrer"/);
  assert.match(body, /data-act="openUrl"/);
});

test('语言切换复用主题的圆形揭示动效，并保留键盘降级', async () => {
  const src = await js();
  assert.match(src, /function setLang\(lang, event\)/);
  assert.match(src, /document\.startViewTransition\(function \(\) \{ commitLang\(lang\); \}\)/);
  assert.match(src, /duration: 520/);
  assert.match(src, /setLang\(key, event\)/);
});

test('显示设置提供 OpenMailX 的全部八种动态 ASCII 背景与实时预览', async () => {
  const html = await read('index.html');
  const ascii = await read('app/ascii.js');
  const ids = ['rain', 'wave', 'orbit', 'terrain', 'aurora', 'vortex', 'pulse', 'starfield'];
  for (const id of ids) {
    assert.ok(html.includes(`data-act="pickAscii" data-key="${id}"`), '缺背景卡片 ' + id);
    assert.ok(html.includes(`<canvas data-preset="${id}"`), '缺实时预览 ' + id);
    assert.ok(ascii.includes(`{ id: '${id}' }`), '缺渲染预设 ' + id);
  }
  assert.equal((html.match(/class="ascii-card"/g) || []).length, 8);
  assert.ok(html.includes('https://github.com/XiGeMaX/OpenMailX'));
  assert.equal(ascii.includes('requestAnimationFrame'), false, '不应创建第二个动画帧循环');
  assert.match(ascii, /KIT\.scene/);
  assert.match(ascii, /prefers-reduced-motion|KIT\.calm/);
});

test('二维码弹窗中的成品图不参与纵向收缩，完整比例始终显示', async () => {
  const c = await css();
  const start = c.indexOf('.qr-box {');
  const end = c.indexOf('\n.qr-url', start);
  const body = c.slice(start, end);
  assert.ok(start >= 0 && end > start);
  assert.match(body, /flex:\s*none/);
  assert.match(body, /height:\s*auto/);
  assert.equal(/aspect-ratio/.test(body), false, '不能用强制比例裁剪二维码成品图');
});

/* ───────────────────────────────────────────── 按钮对齐基线（2026-12 审查的回归守卫） */
test('动作簇间距、开关中心线、忙碌/禁用态与窄屏换行的对齐基线', async () => {
  const c = await css();
  const block = (sel) => {
    const i = c.indexOf('\n' + sel + ' {');
    assert.ok(i >= 0, '找不到规则 ' + sel);
    return c.slice(i, c.indexOf('}', i));
  };
  /* 同组按钮 gap 一律 8px（.btn 内 gap 8 同源） */
  for (const sel of ['.tact', '.rt-act', '.wh-act', '.pact', '.bgroup', '.btns', '.sh-foot']) {
    assert.match(block(sel), /gap:\s*8px/, sel + ' 的组间距应为 8px');
  }
  /* 筛选栏开关对齐 38px 控件中心线，不按 label+控件 整行居中；窄屏不缩进 */
  assert.match(block('.lbar > .sw2'), /align-self:\s*flex-end/);
  assert.equal(/\.lbar > \.sw2\s*\{[^}]*align-self:\s*center/.test(c), false);
  assert.equal(/\.lbar > \.sw2\s*\{[^}]*margin:\s*2px 0 0 4px/.test(c), false);
  /* 忙碌态 / 禁用态必须有样式（app.js 已经在写 data-busy 与 disabled） */
  assert.match(c, /\.sq:disabled/);
  assert.match(c, /\[data-busy="1"\]/);
  assert.match(c, /\.btn \.lbl\s*\{[^}]*font-size:\s*inherit/);
  /* 窄屏：路由 URL 单行省略（三行布局）、日志时间列自适应、弹层底栏可换行、webhook 行可换行 */
  assert.match(c, /\.lnk \.u\s*\{[^}]*text-overflow:\s*ellipsis/);
  assert.match(block('.sh-foot'), /flex-wrap:\s*wrap/);
  assert.match(c, /grid-template-areas:\s*"ty id health" "url url url" "act act act"/);
  assert.equal(/\.lrow\s*\{[^}]*84px/.test(c), false, '窄屏日志时间列 84px 装不下 96.9px 的时间戳');
  assert.match(c, /\.wh-row\s*\{\s*flex-wrap:\s*wrap\s*\}/);
});
