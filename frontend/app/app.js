/* Apace 前端 · L6 业务层（无框架）
   这里只有：window.APP 契约、数据出入口 api()、状态、渲染、ACT 动作表。
   L1–L5（kit/）一行未改；外壳控件在 app/ui.js，画布场景在 app/stage.js。      */
(function () {
  'use strict';

  var KIT = null;                        // start() 里再取 window.KIT：本文件先于 kit/motion.js 加载（kv 前缀要读 APP.id）

  var APP = window.APP = {
    id: 'apace',                         // ★ 与 app/boot.js 里的 ID 必须一致
    kit: '2.0.0',
    pages: [                             // [文案(源语言), 图标名]；下标即 data-p
      ['隧道', 'tunnels'],
      ['服务商', 'providers'],
      ['运行日志', 'logs'],
      ['设置', 'settings']
    ],
    langs: [['zh-CN', '简体中文'], ['en-US', 'English']],
    start: start,
    onPage: onPage,
    copyText: copyText
  };

  /* ══════════════════════════════════════════════════════════════ 状态 */
  var version = '';
  var providers = [];
  var coreSources = [];
  var tunnels = [];
  var apiSet = null, mcpSet = null, whSet = null;
  var whEvents = [];
  var sites = [];
  var sitesLoaded = false;
  var lastLocal = '';
  var online = 1;
  var backend = 'web';                    // 'web' | 'desktop' | 'none'
  var busy = {};                          // 行内 busy 标记
  var openIds = {};                       // 展开的路由组
  var logs = {};                          // tunnelId → LogEntry[]
  var selTunnel = '';                     // 日志页选中的隧道
  var logLevel = 'all';
  var logFollow = true;
  var logQuery = '';
  var tokens = { api: '', mcp: '' };      // 仅内存；不落盘
  var page = 0;
  var F = null;                           // 当前 sheet 表单上下文
  var asciiPreset = '';
  var asciiBg = null;
  var asciiCards = [];

  var ORDER = ['cloudflare', 'localtunnel', 'serveo', 'localhost.run', 'srv.us'];
  var PNAME = { cloudflare: 'Cloudflare', localtunnel: 'localtunnel', serveo: 'Serveo', 'localhost.run': 'localhost.run', 'srv.us': 'srv.us' };
  var PMARK = { cloudflare: 'CF', localtunnel: 'LT', serveo: 'SV', 'localhost.run': 'LR', 'srv.us': 'SU' };

  /* ══════════════════════════════════════════════════ 传输：web RPC / 桌面桥 */
  var WAILS_SERVICE = 'github.com/xigemax/apace/internal/uiapi.Facade';
  var clientId = 'apace-' + Math.random().toString(36).slice(2, 10);

  function webCall(method, args) {
    return fetch('ui-api/rpc', {
      method: 'POST', cache: 'no-store',
      headers: { 'Content-Type': 'application/json', 'Accept': 'application/json', 'X-Apace-UI': '1' },
      body: JSON.stringify({ method: method, args: args })
    }).then(function (res) {
      return res.json().catch(function () { return null; }).then(function (payload) {
        if (!res.ok) {
          var err = new Error((payload && payload.error && payload.error.message) || ('HTTP ' + res.status));
          err.code = (payload && payload.error && payload.error.code) || 'HTTP_' + res.status;
          throw err;
        }
        return payload ? payload.result : undefined;
      });
    });
  }

  function wailsRuntime(object, method, args) {
    var body = { object: object, method: method };
    if (args !== undefined) body.args = args;
    return fetch(location.origin + '/wails/runtime', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'x-wails-client-id': clientId },
      body: JSON.stringify(body)
    }).then(function (res) {
      if (!res.ok) {
        return res.json().catch(function () { return null; }).then(function (j) {
          var e = new Error((j && j.message) || ('HTTP ' + res.status)); e.code = 'UI_METHOD_FAILED'; throw e;
        });
      }
      var ct = res.headers.get('content-type') || '';
      return ct.indexOf('application/json') >= 0 ? res.json() : res.text();
    });
  }

  function desktopCall(method, args) {
    return wailsRuntime(0, 0, {
      'call-id': clientId + '-' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6),
      methodName: WAILS_SERVICE + '.' + method,
      args: args
    });
  }

  /* 唯一数据出入口：永远返回 { ok, code, error, data }，不抛异常。 */
  function api(method) {
    var args = Array.prototype.slice.call(arguments, 1);
    if (backend === 'none') return Promise.resolve({ ok: false, code: 'NETWORK_ERROR', error: errText('NETWORK_ERROR'), data: null });
    var p = backend === 'desktop' ? desktopCall(method, args) : webCall(method, args);
    return p.then(function (result) {
      online = 1;
      return { ok: true, code: '', error: '', data: result };
    }, function (e) {
      var code = (e && e.code) || guessCode(e && e.message);
      if (code === 'NETWORK_ERROR' || /Failed to fetch|NetworkError|Load failed/i.test(String(e && e.message))) {
        code = 'NETWORK_ERROR'; online = 0;
      }
      return { ok: false, code: code, error: errText(code), data: null };
    });
  }

  var ERR_TEXT = {
    CONFLICT: '请求与当前状态冲突，请刷新后重试。',
    FORBIDDEN: '此请求不被允许。',
    HOST_KEY_MISMATCH: 'SSH 主机密钥已变化，请在服务商设置中确认新密钥。',
    INVALID_REQUEST: '部分输入无效，请检查表单后重试。',
    VALIDATION_ERROR: '部分输入无效，请检查表单后重试。',
    METHOD_NOT_FOUND: '此操作不可用。',
    NETWORK_ERROR: '无法连接后端。',
    NOT_FOUND: '请求的资源已不存在。',
    OPERATION_TIMEOUT: '操作超时，请重试。',
    PERMISSION_DENIED: '没有权限执行此操作。',
    VERSION_CONFLICT: '此项目已在其他地方被修改，请刷新后重试。',
    WEB_PORT_CONFLICT: '该端口正用于 Web 控制台，请换一个端口。'
  };
  function errText(code) { return T(ERR_TEXT[code] || '出现异常，请重试。'); }
  function guessCode(msg) {
    msg = String(msg || '');
    if (/version conflict/i.test(msg)) return 'VERSION_CONFLICT';
    if (/not found/i.test(msg)) return 'NOT_FOUND';
    if (/permission denied/i.test(msg)) return 'PERMISSION_DENIED';
    if (/host key changed/i.test(msg)) return 'HOST_KEY_MISMATCH';
    if (/invalid input|must |invalid |required/i.test(msg)) return 'VALIDATION_ERROR';
    if (/timed out|deadline exceeded/i.test(msg)) return 'OPERATION_TIMEOUT';
    if (/conflict/i.test(msg)) return 'CONFLICT';
    return 'UNKNOWN';
  }

  /* ══════════════════════════════════════════════════════ 数据形状小工具 */
  function pids(t) {
    var a = (t.providerIds && t.providerIds.length) ? t.providerIds : [t.providerId];
    var out = [];
    a.forEach(function (x) { if (out.indexOf(x) < 0) out.push(x); });
    return out.sort(function (x, y) { return ORDER.indexOf(x) - ORDER.indexOf(y); });
  }
  function latestRuns(t) {
    var m = {};
    (t.providerRuns || []).forEach(function (r) { m[r.providerId] = r; });
    if (t.currentRun && !m[t.currentRun.providerId]) m[t.currentRun.providerId] = t.currentRun;
    return m;
  }
  function isActive(run) { return !!run && ['STARTING', 'ONLINE', 'DEGRADED', 'STOPPING'].indexOf(run.state) >= 0; }

  function runLabel(state, enabled) {
    if (enabled === false) return T('已停用');
    switch (state) {
      case 'STARTING': return T('启动中');
      case 'ONLINE': return T('在线');
      case 'DEGRADED': return T('降级');
      case 'STOPPING': return T('停止中');
      case 'ERROR': return T('启动失败');
      case 'INTERRUPTED': return T('已中断');
      default: return T('已停止');
    }
  }
  function routeLabel(run, enabled) {
    if (enabled === false) return T('已停用');
    if (!run || run.state === 'STOPPED' || run.state === 'INTERRUPTED') return T('等待启动');
    return runLabel(run.state, enabled);
  }
  function runTone(state, enabled) {
    if (enabled === false) return 'off';
    if (state === 'ONLINE') return 'live';
    if (state === 'STARTING' || state === 'STOPPING' || state === 'DEGRADED') return 'am';
    if (state === 'ERROR') return 'err';
    return 'off';
  }
  function aggregate(t) {
    var runs = latestRuns(t), ids = pids(t), total = ids.length;
    var list = ids.map(function (id) { return runs[id]; }).filter(Boolean);
    var active = list.filter(isActive);
    var onlineN = active.filter(function (r) { return r.state === 'ONLINE'; }).length;
    var degN = active.filter(function (r) { return r.state === 'DEGRADED'; }).length;
    var startN = active.filter(function (r) { return r.state === 'STARTING'; }).length;
    var errN = list.filter(function (r) { return r.state === 'ERROR'; }).length;
    var label, tone = 'off';
    if (!t.isEnabled) { label = T('已停用'); tone = 'off'; }
    else if (!active.length) {
      label = errN ? (total > 1 ? T('{failed}/{total} 启动失败', { failed: errN, total: total }) : T('启动失败'))
                   : (total > 1 ? T('{count} 条路由等待启动', { count: total }) : T('等待启动'));
      tone = errN ? 'err' : 'off';
    } else if (onlineN + degN === total) {
      label = total === 1 ? (degN ? T('降级') : T('在线')) : T('{online}/{total} 在线', { online: onlineN, total: total });
      tone = degN ? 'am' : 'live';
    } else if (startN > 0) {
      label = onlineN + degN > 0 ? T('{online}/{total} 在线', { online: onlineN + degN, total: total })
                                 : T('{ready}/{total} 启动中', { ready: startN, total: total });
      tone = 'am';
    } else if (degN > 0) { label = T('{degraded}/{total} 已降级', { degraded: degN, total: total }); tone = 'am'; }
    else { label = T('{online}/{total} 在线', { online: active.length, total: total }); tone = 'am'; }
    return { label: label, tone: tone, active: active.length, online: onlineN, total: total, err: errN, starting: startN, degraded: degN };
  }

  function healthLabel(s) {
    switch (s) {
      case 'HEALTHY': return T('健康');
      case 'USABLE': return T('可用');
      case 'DEGRADED': return T('异常');
      case 'STOPPED': return T('已停止');
      default: return T('尚未检查');
    }
  }
  function relTime(iso) {
    if (!iso) return T('尚未检查');
    var ts = Date.parse(iso); if (!isFinite(ts)) return T('尚未检查');
    var d = Math.max(0, Date.now() - ts);
    if (d < 10000) return T('刚刚');
    try {
      var f = new Intl.RelativeTimeFormat(window.I18N.lang, { numeric: 'auto' });
      if (d < 60000) return f.format(-Math.floor(d / 1000), 'second');
      if (d < 3600000) return f.format(-Math.floor(d / 60000), 'minute');
      return f.format(-Math.floor(d / 3600000), 'hour');
    } catch (e) { return ''; }
  }
  function dispUrl(v, max) {
    v = v || ''; max = max || 46;
    if (v.length <= max) return v;
    return v.slice(0, Math.max(12, max - 9)) + '…' + v.slice(-8);
  }
  function pad2(n) { return (n < 10 ? '0' : '') + n; }
  function fmtTime(iso) {
    var d = new Date(iso); if (!isFinite(d.getTime())) return '';
    return pad2(d.getMonth() + 1) + '-' + pad2(d.getDate()) + ' ' + pad2(d.getHours()) + ':' + pad2(d.getMinutes()) + ':' + pad2(d.getSeconds());
  }
  function fileSize(n) {
    if (!isFinite(n) || n < 0) return T('未知');
    if (n < 1024) return n + ' B';
    if (n < 1048576) return (n / 1024).toFixed(1) + ' KB';
    return (n / 1048576).toFixed(1) + ' MB';
  }
  function isBusy(k) { return !!busy[k]; }
  function markBusy(k, v) { if (v) busy[k] = 1; else delete busy[k]; }

  function b64(buf) {
    var bytes = new Uint8Array(buf), s = '', CH = 0x8000;
    for (var i = 0; i < bytes.length; i += CH) s += String.fromCharCode.apply(null, bytes.subarray(i, i + CH));
    return btoa(s);
  }
  function fileToBase64(file) {
    return file.arrayBuffer().then(b64);
  }

  function copyText(text) {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      return navigator.clipboard.writeText(text).then(function () { return true; }, function () { return fallbackCopy(text); });
    }
    return Promise.resolve(fallbackCopy(text));
  }
  function fallbackCopy(text) {
    try {
      var ta = document.createElement('textarea');
      ta.value = text; ta.setAttribute('readonly', '');
      ta.style.position = 'fixed'; ta.style.inset = '0 auto auto -9999px';
      document.body.appendChild(ta); ta.select();
      var ok = document.execCommand('copy'); ta.remove();
      return ok;
    } catch (e) { return false; }
  }

  /* ══════════════════════════════════════════════════════════════ 渲染工具 */
  var put1 = function (el, k, v) { KIT.put1(el, k, v); };

  function el(id) { return document.getElementById(id); }

  /* ═══════════════════════════════════════════════════════ 页面 0 · 隧道 */
  function renderSub() {
    var sub = el('tunSub');
    var total = tunnels.length;
    var onlineN = 0, attn = 0;
    tunnels.forEach(function (t) {
      var a = aggregate(t);
      if (a.online > 0) onlineN++;
      if (a.err > 0 || a.degraded > 0) attn++;
    });
    var s;
    if (!online) s = T('无法连接后端，正在重试…');
    else if (!total) s = T('连接本地服务，获取可分享的临时链接。');
    else {
      s = T('{online} 个地址组在线', { online: onlineN });
      if (attn) s += ' · ' + T('{count} 个地址组需关注', { count: attn });
    }
    put1(sub, 'text', s);
  }

  function makeTunnel(t) {
    var card = document.createElement('article');
    card.className = 'tcard in';
    card.dataset.id = t.id;
    card.innerHTML =
      '<header class="tcard-h">' +
        '<span class="ty" aria-hidden="true">' + IC.svg('tunnels') + '</span>' +
        '<div class="tcopy">' +
          '<div class="tname"><b class="tnm"></b><span class="pst"></span></div>' +
          '<div class="tsub"><code class="turl mono"></code><span class="tdot">·</span><span class="tmeta"></span></div>' +
        '</div>' +
        '<div class="tact">' +
          '<button type="button" class="sq h sm ib" data-act="editTunnel" data-tip="编辑隧道">' + IC.svg('pencil') + '</button>' +
          '<button type="button" class="sq h sm ib" data-act="refreshTunnel" data-tip="刷新所有公网链接">' + IC.svg('refresh') + '</button>' +
          '<button type="button" class="sq h sm ib" data-act="webhooks" data-tip="Webhook">' + IC.svg('webhook') + '</button>' +
          '<button type="button" class="sq h sm ib" data-act="delTunnel" data-tip="删除隧道">' + IC.svg('trash') + '</button>' +
          '<button type="button" class="sw2" role="switch" data-act="toggleTunnel"></button>' +
          '<button type="button" class="sq h sm ib disc" data-act="expandTunnel" aria-expanded="false">' + IC.svg('chevron') + '</button>' +
        '</div>' +
      '</header>' +
      '<div class="troutes" hidden></div>';
    return card;
  }

  function routeRowHtml(pid) {
    return '<div class="rt" data-pid="' + pid + '">' +
      '<span class="ty sm" aria-hidden="true">' + PMARK[pid] + '</span>' +
      '<div class="rt-id"><b>' + esc(PNAME[pid]) + '</b><small class="rt-state"></small></div>' +
      '<div class="rt-url"></div>' +
      '<div class="rt-health"><b class="tnum rt-score"></b><small class="rt-hl"></small></div>' +
      '<div class="rt-act">' +
        '<button type="button" class="sq h sm ib" data-act="copyUrl" data-tip="复制此服务商链接">' + IC.svg('copy') + '</button>' +
        '<button type="button" class="sq h sm ib" data-act="qr">' + IC.svg('qr') + '</button>' +
        '<button type="button" class="sq h sm ib" data-act="checkRoute" data-tip="检查此服务商健康状态">' + IC.svg('activity') + '</button>' +
        '<button type="button" class="sq h sm ib" data-act="refreshRoute">' + IC.svg('refresh') + '</button>' +
        '<button type="button" class="sq h sm ib" data-act="removeRoute">' + IC.svg('trash') + '</button>' +
      '</div>' +
    '</div>';
  }

  function providerEnabled(pid) {
    for (var i = 0; i < providers.length; i++) if (providers[i].id === pid) return providers[i].isEnabled !== false;
    return true;
  }

  function fillRoute(row, t, pid, run) {
    var enabled = t.isEnabled;
    var pOn = providerEnabled(pid);
    var active = isActive(run);
    var tone = !pOn ? 'off' : (active ? runTone(run.state, enabled) : (run && run.state === 'ERROR' ? 'err' : 'off'));
    var state = !pOn ? T('服务商已停用') : routeLabel(run, enabled);

    put1(row, 'class', 'rt' + (tone === 'live' ? ' on' : tone === 'am' ? ' warn' : tone === 'err' ? ' err' : ''));
    put1(row.querySelector('.rt-state'), 'text', state);

    var url = (pOn && enabled && active && run && run.publicUrl) ? run.publicUrl : '';
    var lastError = run && run.lastError ? run.lastError : '';
    var html;
    if (url) {
      html = backend === 'web'
        ? '<a class="lnk mono" href="' + esc(url) + '" target="_blank" rel="noopener noreferrer" title="' + esc(url) + '">' +
          '<span class="u">' + esc(dispUrl(url, 46)) + '</span>' + IC.svg('ext') + '</a>'
        : '<button type="button" class="lnk mono" data-act="openUrl" data-key="' + esc(url) + '" title="' + esc(url) + '">' +
          '<span class="u">' + esc(dispUrl(url, 46)) + '</span>' + IC.svg('ext') + '</button>';
    } else if (!pOn) {
      html = '<span class="pending">' + T('服务商已停用') + '</span>';
    } else if (!enabled) {
      html = '<span class="pending">' + T('隧道已停用') + '</span>';
    } else if (run && run.state === 'STARTING') {
      html = '<span class="pending"><svg class="i spin1" viewBox="0 0 24 24" aria-hidden="true"><path pathLength="1" d="M12 3a9 9 0 1 0 9 9"/></svg>' + T('等待服务商链接') + '</span>';
    } else if (run && run.state === 'ERROR') {
      html = '<span class="fault"' + (lastError ? ' title="' + esc(lastError) + '"' : '') + '>' + T('此路由无法启动或保持连接。') + '</span>';
    } else if (run && run.state === 'STOPPING') {
      html = '<span class="pending">' + T('停止中') + '</span>';
    } else if (run && (run.state === 'STOPPED' || run.state === 'INTERRUPTED')) {
      html = '<span class="pending">' + T('等待启动') + '</span>';
    } else if (run && active) {
      html = '<span class="pending"' + (lastError ? ' title="' + esc(lastError) + '"' : '') + '>' + T('等待服务商链接') + '</span>';
    } else {
      html = '<span class="pending">' + T('尚未创建入口') + '</span>';
    }
    put1(row.querySelector('.rt-url'), 'html', html);

    put1(row.querySelector('.rt-score'), 'text', run && run.healthScore != null ? String(run.healthScore) : '—');
    put1(row.querySelector('.rt-hl'), 'text', pOn ? (healthLabel(run && run.healthState) + (run && run.lastHealthAt ? ' · ' + relTime(run.lastHealthAt) : '')) : '');
    put1(row.querySelector('.rt-hl'), 'title', pOn && lastError ? lastError : '');

    var btn = function (act) { return row.querySelector('[data-act="' + act + '"]'); };
    btn('copyUrl').setAttribute('data-tip', T('复制此服务商链接'));
    btn('qr').setAttribute('data-tip', T('二维码'));
    btn('checkRoute').setAttribute('data-tip', T('检查此服务商健康状态'));
    btn('copyUrl').hidden = !url; btn('copyUrl').dataset.key = url;
    btn('qr').hidden = !url; btn('qr').dataset.key = url;
    btn('qr').dataset.pid = pid;
    btn('qr').dataset.name = t.name + ' · ' + PNAME[pid];
    btn('checkRoute').hidden = !(pOn && url && active); btn('checkRoute').dataset.key = t.id; btn('checkRoute').dataset.pid = pid; btn('checkRoute').dataset.run = (run && run.id) || '';
    btn('refreshRoute').hidden = !(enabled && pOn && pids(t).length > 1); btn('refreshRoute').dataset.key = t.id; btn('refreshRoute').dataset.pid = pid;
    btn('refreshRoute').setAttribute('data-tip', T('仅刷新 {provider} 链接', { provider: PNAME[pid] }));
    btn('removeRoute').hidden = pids(t).length <= 1; btn('removeRoute').dataset.key = t.id; btn('removeRoute').dataset.pid = pid;
    btn('removeRoute').setAttribute('data-tip', T('移除 {provider} 路由', { provider: PNAME[pid] }));
    btn('checkRoute').dataset.busy = isBusy('health:' + t.id + ':' + pid) ? '1' : '';
    btn('refreshRoute').dataset.busy = isBusy('refresh:' + t.id + ':' + pid) ? '1' : '';
  }

  function fillTunnel(card, t) {
    var agg = aggregate(t);
    var exp = !!openIds[t.id];
    put1(card, 'class', 'tcard in' + (exp ? ' open' : '') + (agg.tone === 'live' ? ' live' : agg.tone === 'err' ? ' err' : ''));
    put1(card.querySelector('.tnm'), 'text', t.name);
    var pill = card.querySelector('.pst');
    put1(pill, 'text', agg.label);
    put1(pill, 'class', 'pst ' + agg.tone);
    put1(card.querySelector('.turl'), 'text',
      t.sourceType === 'STATIC' ? (t.staticSite ? t.staticSite.entryPath : T('静态站点')) : t.localUrl);
    put1(card.querySelector('.tmeta'), 'text', T('{count} 条路由', { count: agg.total }) + ' · ' + t.healthPath);

    var sw = card.querySelector('.sw2');
    sw.setAttribute('aria-checked', t.isEnabled ? 'true' : 'false');
    sw.setAttribute('aria-label', T(t.isEnabled ? '关闭隧道' : '打开隧道'));
    sw.dataset.key = t.id;

    var q = function (a) { return card.querySelector('[data-act="' + a + '"]'); };
    q('editTunnel').dataset.key = t.id; q('editTunnel').setAttribute('aria-label', T('编辑隧道'));
    q('refreshTunnel').dataset.key = t.id; q('refreshTunnel').setAttribute('aria-label', T('刷新所有公网链接'));
    q('webhooks').dataset.key = t.id; q('webhooks').setAttribute('aria-label', T('Webhook'));
    q('delTunnel').dataset.key = t.id; q('delTunnel').setAttribute('aria-label', T('删除隧道'));
    q('editTunnel').setAttribute('data-tip', T('编辑隧道'));
    q('refreshTunnel').setAttribute('data-tip', T('刷新所有公网链接'));
    q('webhooks').setAttribute('data-tip', T('Webhook'));
    q('delTunnel').setAttribute('data-tip', T('删除隧道'));
    q('expandTunnel').dataset.key = t.id;
    q('expandTunnel').setAttribute('aria-expanded', exp ? 'true' : 'false');
    q('expandTunnel').setAttribute('aria-label', T(exp ? '收起 {name}' : '展开 {name}', { name: t.name }));
    q('refreshTunnel').dataset.busy = isBusy('refresh:' + t.id) ? '1' : '';

    var box = card.querySelector('.troutes');
    box.hidden = !exp;
    var ids = pids(t), sig = ids.join(',');
    if (box._sig !== sig) { box._sig = sig; box.innerHTML = ids.map(routeRowHtml).join(''); }
    var runs = latestRuns(t);
    ids.forEach(function (pid) {
      var row = box.querySelector('.rt[data-pid="' + pid + '"]');
      if (row) fillRoute(row, t, pid, runs[pid]);
    });
  }

  var rebuildLists = false;
  function renderTunnels() {
    var box = el('tunnelList');
    el('tunnelEmpty').hidden = tunnels.length > 0;
    if (rebuildLists) { box.textContent = ''; }
    KIT.keyed(box, tunnels, function (t) { return t.id; }, makeTunnel, fillTunnel);
  }

  /* ═══════════════════════════════════════════════════════ 页面 1 · 服务商 */
  function providerTone(p) {
    if (p.status === 'HEALTHY') return 'live';
    if (p.status === 'DEGRADED') return 'err';
    if (p.status === 'USABLE') return 'am';
    return 'off';
  }
  var PDESC = {
    cloudflare: '使用托管 cloudflared 核心的官方临时隧道。',
    localtunnel: '内置 Go 客户端，通过 localtunnel 公共代理建立临时链接。',
    serveo: '内置 SSH 客户端，通过 serveo.net 建立临时链接。',
    'localhost.run': '内置 SSH 客户端，通过 localhost.run 建立临时链接。',
    'srv.us': '内置 SSH 客户端，通过 srv.us 建立临时链接。'
  };
  function coreModeLabel(m) {
    return m === 'BUILTIN' ? T('内置核心') : m === 'MANAGED' ? T('托管核心') : T('本地文件');
  }
  function coreSourceName(id) {
    if (!id || id === 'auto') return T('自动选择');
    for (var i = 0; i < coreSources.length; i++) if (coreSources[i].id === id) return coreSources[i].name;
    return id;
  }

  function makeProvider(p) {
    var card = document.createElement('article');
    card.className = 'pcard in';
    card.dataset.id = p.id;
    card.innerHTML =
      '<span class="ty big" aria-hidden="true"></span>' +
      '<div class="pcopy">' +
        '<div class="pname"><b class="pnm"></b><span class="pst"></span></div>' +
        '<p class="pdesc"></p>' +
        '<div class="pmeta"><span class="pcm"></span><span class="pver mono"></span><span class="pchk"></span></div>' +
      '</div>' +
      '<div class="pact">' +
        (p.id === 'cloudflare'
          ? '<button type="button" class="btn sm" data-act="installCore"><span class="lbl"></span></button>'
          : '') +
        '<button type="button" class="btn sm" data-act="checkProvider"><span class="lbl">' + esc(T('检查')) + '</span></button>' +
        '<button type="button" class="btn sm" data-act="configProvider"><span class="lbl">' + esc(T('配置')) + '</span></button>' +
        '<button type="button" class="sw2" role="switch" data-act="toggleProvider"></button>' +
      '</div>';
    return card;
  }

  function fillProvider(card, p) {
    put1(card, 'class', 'pcard in' + (p.isEnabled === false ? ' off' : '') + (providerTone(p) === 'live' ? ' live' : ''));
    var ty = card.querySelector('.ty');
    put1(ty, 'text', PMARK[p.id] || p.id.slice(0, 2).toUpperCase());
    put1(card.querySelector('.pnm'), 'text', p.name || PNAME[p.id]);
    var pill = card.querySelector('.pst');
    put1(pill, 'class', 'pst ' + providerTone(p));
    put1(pill, 'text', p.isEnabled === false ? T('已停用') : healthLabel(p.status));
    put1(card.querySelector('.pdesc'), 'text', T(PDESC[p.id] || p.description || ''));
    put1(card.querySelector('.pcm'), 'text', coreModeLabel(p.coreMode));
    put1(card.querySelector('.pver'), 'text', p.coreVersion || T('未安装'));
    put1(card.querySelector('.pchk'), 'text', (p.isEnabled === false ? '' : relTime(p.lastCheckedAt)));

    var btn = function (a) { return card.querySelector('[data-act="' + a + '"]'); };
    btn('checkProvider').dataset.key = p.id;
    btn('configProvider').dataset.key = p.id;
    var install = btn('installCore');
    if (install) {
      install.dataset.key = p.id;
      put1(install.querySelector('.lbl'), 'text', T(p.coreVersion ? '更新核心' : '安装核心'));
      install.dataset.busy = isBusy('core:' + p.id) ? '1' : '';
      install.disabled = isBusy('core:' + p.id);
    }
    var sw = btn('toggleProvider');
    sw.dataset.key = p.id;
    sw.setAttribute('aria-checked', p.isEnabled !== false ? 'true' : 'false');
    sw.setAttribute('aria-label', T('启用 {provider}', { provider: PNAME[p.id] || p.name }));
    btn('checkProvider').dataset.busy = isBusy('provider:' + p.id) ? '1' : '';
  }

  function renderProviders() {
    var box = el('providerList');
    if (rebuildLists) box.textContent = '';
    KIT.keyed(box, providers, function (p) { return p.id; }, makeProvider, fillProvider);
  }

  /* ═════════════════════════════════════════════════════ 页面 2 · 运行日志 */
  function renderLogSelect() {
    var sel = el('logTunnel');
    var want = tunnels.map(function (t) { return t.id + '|' + t.name; }).join('\n');
    if (sel._sig === want) return;
    sel._sig = want;
    var html = tunnels.length ? '' : '<option value="">' + esc(T('未选择隧道')) + '</option>';
    tunnels.forEach(function (t) { html += '<option value="' + esc(t.id) + '">' + esc(t.name) + '</option>'; });
    sel.innerHTML = html;
    if (selTunnel) sel.value = selTunnel;
  }

  function filteredLogs() {
    var list = logs[selTunnel] || [];
    var q = logQuery.trim().toLowerCase();
    return list.filter(function (l) {
      if (logLevel !== 'all') {
        var lv = String(l.level || '').toLowerCase();
        if (logLevel === 'info' && lv !== 'info' && lv !== 'debug') return false;
        if (logLevel === 'warn' && lv !== 'warn' && lv !== 'warning') return false;
        if (logLevel === 'error' && lv !== 'error' && lv !== 'fatal') return false;
      }
      if (q && (String(l.message || '') + ' ' + (l.providerId || '')).toLowerCase().indexOf(q) < 0) return false;
      return true;
    });
  }

  function logLevelClass(lv) {
    lv = String(lv || '').toLowerCase();
    if (lv === 'error' || lv === 'fatal') return 'err';
    if (lv === 'warn' || lv === 'warning') return 'am';
    return 'off';
  }

  function makeLog(l) {
    var row = document.createElement('div');
    row.className = 'lrow';
    row.innerHTML = '<time class="lt mono"></time><span class="pst lv"></span><span class="lp"></span><span class="lm"></span>';
    return row;
  }
  function fillLog(row, l) {
    put1(row.querySelector('.lt'), 'text', fmtTime(l.createdAt));
    var lv = row.querySelector('.lv');
    put1(lv, 'text', String(l.level || 'INFO').toUpperCase());
    put1(lv, 'class', 'pst lv ' + logLevelClass(l.level));
    put1(row.querySelector('.lp'), 'text', l.providerId ? (PMARK[l.providerId] || l.providerId) : T('应用'));
    put1(row.querySelector('.lm'), 'text', l.message || '');
  }

  function renderLogs() {
    var box = el('logList');
    var rows = filteredLogs();
    el('logEmpty').hidden = rows.length > 0;
    if (rebuildLists) box.textContent = '';
    KIT.keyed(box, rows, function (l) { return String(l.id); }, makeLog, fillLog);
  }

  /* ═══════════════════════════════════════════════════════ 页面 3 · 设置 */
  var segMcp = null, segLang = null, segTheme = null, swMcp = null, swWh = null;
  var DEFAULT_LISTEN = { host: '127.0.0.1', port: '17890' };

  function splitListen(v) {
    v = (v || '').trim();
    if (!v) return { host: '', port: '' };
    if (v.charAt(0) === '[') {
      var end = v.indexOf(']');
      if (end > 1 && v.charAt(end + 1) === ':') {
        return { host: v.slice(1, end), port: v.slice(end + 2) };
      }
    }
    var i = v.lastIndexOf(':');
    if (i < 0) return { host: v, port: '' };
    return { host: v.slice(0, i), port: v.slice(i + 1) };
  }
  function joinListen(host, port) {
    host = (host || '').trim(); port = (port || '').trim();
    if (host.charAt(0) === '[' && host.charAt(host.length - 1) === ']') {
      host = host.slice(1, -1);
    }
    if (!host && !port) return { ok: true, value: '' };
    if (!host || !port) return { ok: false, why: T('主机地址和端口需要同时填写，或同时留空以停止监听。') };
    if (!/^\d+$/.test(port) || +port < 1 || +port > 65535) return { ok: false, why: T('端口必须是 1 到 65535 之间的整数。') };
    return { ok: true, value: (host.indexOf(':') >= 0 ? '[' + host + ']' : host) + ':' + port };
  }
  function baseUrl(listen) { return listen ? 'http://' + listen : ''; }

  function ifState(set) {
    if (!set.enabled) return { text: T('已停用'), tone: 'off' };
    if ((set.state || '').toUpperCase() === 'ERROR') return { text: T('启动失败'), tone: 'err' };
    return { text: T('运行中'), tone: 'live' };
  }

  var PERM_DETAIL = {
    BASIC: '查看最近 30 天更新的隧道、运行、日志和 Webhook，以及当前服务商配置。不能新增或修改任何内容。',
    ADVANCED: '包含基础权限，并可创建或启动隧道、运行健康检查。不能停止或替换活跃运行，也不能修改或删除现有配置。',
    FULL: '访问全部历史数据，并管理隧道、服务商、静态站点、Webhook、投递设置和运行时变量。监听地址与令牌轮换仍只能在应用设置中修改。'
  };

  function listenDirty() {
    if (!apiSet) return false;
    var cur = splitListen(apiSet.listen);
    return el('listenHost').value.trim() !== cur.host || el('listenPort').value.trim() !== cur.port;
  }

  var listenBusy = false;

  function syncAsciiControls() {
    $$('#asciiGrid .ascii-card').forEach(function (card) {
      card.setAttribute('aria-pressed', card.dataset.key === asciiPreset ? 'true' : 'false');
    });
    if (el('asciiOff')) el('asciiOff').setAttribute('aria-pressed', asciiPreset ? 'false' : 'true');
  }

  function applyAsciiPreset(persist) {
    var canvas = el('asciiBg');
    if (canvas) canvas.hidden = !asciiPreset;
    if (asciiBg) asciiBg.setPreset(asciiPreset);
    syncAsciiControls();
    if (persist) KIT.kv.set('ascii', asciiPreset);
  }

  function initAscii() {
    asciiPreset = KIT.kv.get('ascii', '');
    if (!window.ASCII || !window.ASCII.isPreset(asciiPreset)) asciiPreset = '';
    if (!window.ASCII || !el('asciiBg')) return;
    asciiBg = window.ASCII.mount(el('asciiBg'), asciiPreset, { lazy: false });
    asciiCards = [];
    $$('#asciiGrid .ascii-card').forEach(function (card) {
      asciiCards.push(window.ASCII.mount(card.querySelector('canvas'), card.dataset.key, { lazy: true }));
    });
    applyAsciiPreset(false);
  }

  function syncListen() {
    var d = listenDirty();
    var j = joinListen(el('listenHost').value, el('listenPort').value);
    var hint = el('listenHint');
    el('listenBox').classList.toggle('dirty', d);
    el('listenSave').disabled = !d || listenBusy;
    el('listenReset').disabled = !d || listenBusy;
    el('listenRestore').disabled = listenBusy ||
      (el('listenHost').value.trim() === DEFAULT_LISTEN.host && el('listenPort').value.trim() === DEFAULT_LISTEN.port);
    if (!j.ok) {
      hint.textContent = j.why;
      hint.classList.add('err');
    } else {
      hint.classList.remove('err');
      hint.textContent = d ? (j.value ? T('保存后监听 {listen}', { listen: j.value }) : T('保存后停止监听')) : '';
    }
    return j;
  }

  function nudgeListenSave() {
    var btn = el('listenSave');
    btn.classList.add('nudge');
    setTimeout(function () { btn.classList.remove('nudge'); }, 500);
  }

  var listenSynced = false;                // 首次拿到快照时无条件回填一次（否则空输入永远被判成 dirty）

  function renderSettings() {
    if (apiSet) {
      var cur = splitListen(apiSet.listen);
      var editing = document.activeElement === el('listenHost') || document.activeElement === el('listenPort');
      if (!listenSynced || (!listenDirty() && !editing)) {
        el('listenHost').value = cur.host;
        el('listenPort').value = cur.port;
        listenSynced = true;
      }
      put1(el('listenCur'), 'text', apiSet.listen || T('未监听'));
      var ap = ifState(apiSet);
      setPill(el('apiPst'), ap.text, ap.tone);
      put1(el('apiBase'), 'text', apiSet.enabled ? baseUrl(apiSet.listen) + '/api/v1' : '—');
      put1(el('apiToken'), 'text', tokens.api ? tokens.api : (apiSet.tokenMasked || '••••••'));
      el('apiToken').classList.toggle('revealed', !!tokens.api);
    }
    if (mcpSet) {
      var mp = ifState(mcpSet);
      setPill(el('mcpPst'), mp.text, mp.tone);
      put1(el('mcpUrl'), 'text', (apiSet && apiSet.enabled) ? baseUrl(apiSet.listen) + '/mcp' : '—');
      put1(el('mcpToken'), 'text', tokens.mcp ? tokens.mcp : (mcpSet.tokenMasked || '••••••'));
      if (segMcp) segMcp.set(['BASIC', 'ADVANCED', 'FULL'].indexOf(mcpSet.permission || 'BASIC'), true);
      put1(el('mcpPermHint'), 'text', T(PERM_DETAIL[mcpSet.permission || 'BASIC']));
      if (swMcp) swMcp.setIf(mcpSet.enabled);
    }
    if (whSet) {
      setIf(el('whTimeout'), whSet.timeoutSeconds);
      setIf(el('whAttempts'), whSet.maxAttempts);
      setIf(el('whRetry'), whSet.retryBaseSeconds);
      setIf(el('whFail'), whSet.failureThreshold);
      setIf(el('whConc'), whSet.maxConcurrency);
      put1(el('whEvents'), 'text', T('{count} 种事件', { count: whEvents.length }) + ' · ' + T('指数退避 + Retry-After'));
      if (swWh) swWh.setIf(whSet.enabled);
    }
    put1(el('lastLocal'), 'text', lastLocal || '—');
    put1(el('appVersion'), 'text', version || '—');
    put1(el('appRuntime'), 'text', (backend === 'desktop' ? 'Wails · ' : 'Web · ') + (version || ''));
    if (segLang) segLang.set(window.I18N.lang === 'en-US' ? 1 : 0, true);
    if (segTheme) segTheme.set(KIT.theme.i, true);
    syncAsciiControls();
    syncListen();
  }
  function setIf(input, v) { if (document.activeElement !== input) input.value = v == null ? '' : String(v); }
  function setPill(pill, text, tone) { put1(pill, 'text', text); put1(pill, 'class', 'pst ' + tone); }

  function siteUsedBy(id) {
    var names = [];
    tunnels.forEach(function (t) { if (t.staticSiteId === id) names.push(t.name); });
    return names;
  }
  function renderSites() {
    var box = el('siteList');
    if (!sitesLoaded) { box.innerHTML = '<p class="hint">' + esc(T('正在加载静态站点')) + '</p>'; return; }
    if (!sites.length) { box.innerHTML = '<p class="hint">' + esc(T('还没有已保存的静态站点。上传并保存静态隧道后会显示在这里。')) + '</p>'; return; }
    if (rebuildLists) box.textContent = '';
    KIT.keyed(box, sites, function (s) { return s.id; }, function (s) {
      var row = document.createElement('div');
      row.className = 'site-row';
      row.innerHTML = '<div class="site-copy"><b class="mono se"></b><small class="sm"></small></div>' +
        '<button type="button" class="sq h sm ib" data-act="delSite">' + IC.svg('trash') + '</button>';
      return row;
    }, function (row, s) {
      put1(row.querySelector('.se'), 'text', s.entryPath || s.id);
      var used = siteUsedBy(s.id);
      put1(row.querySelector('.sm'), 'text', T('{count} 个文件，{size} · 更新于 {time}', { count: s.fileCount, size: fileSize(s.totalSize), time: relTime(s.updatedAt) })
        + (used.length ? ' · ' + T('正在被 {names} 使用', { names: used.join(', ') }) : ''));
      var b = row.querySelector('[data-act="delSite"]');
      b.dataset.key = s.id;
      b.disabled = used.length > 0;
      b.dataset.tip = used.length ? T('站点正在被隧道使用，无法删除') : T('删除站点');
      b.setAttribute('aria-label', T('删除站点'));
    });
  }

  /* ══════════════════════════════════════════════════════════════ 快照渲染 */
  function renderAll() {
    renderSub();
    renderTunnels();
    renderProviders();
    renderLogSelect();
    renderLogs();
    renderSettings();
    renderSites();
    rebuildLists = false;
  }

  function applySnapshot(s) {
    if (!s) return;
    version = s.version || version;
    providers = (s.providers || []).slice();
    coreSources = (s.coreDownloadSources || coreSources || []).slice();
    tunnels = (s.tunnels || []).slice();
    apiSet = s.api || apiSet;
    mcpSet = s.mcp || mcpSet;
    whSet = s.webhooks || whSet;
    whEvents = s.webhookEvents || whEvents;
    if (selTunnel && !tunnels.some(function (t) { return t.id === selTunnel; })) selTunnel = '';
    if (!selTunnel && tunnels.length) selTunnel = tunnels[0].id;
  }

  /* ══════════════════════════════════════════════════════════ 表单 · 隧道 */
  function defaultProviderIds() {
    return providers.filter(function (p) { return p.isEnabled !== false; })
      .sort(function (a, b) { return a.priority - b.priority; })
      .map(function (p) { return p.id; }).slice(0, 1);
  }

  function readTunnelForm() {
    var ids = [];
    $$('#fProvs [role="switch"][aria-checked="true"]').forEach(function (sw) {
      if (!sw.disabled) ids.push(sw.dataset.provider);
    });
    return {
      name: el('fName').value.trim(),
      sourceType: el('fSrc') && el('fSrc')._v ? el('fSrc')._v : 'LOCAL',
      localUrl: el('fUrl') ? el('fUrl').value.trim() : '',
      ids: ids,
      autoStart: el('fAuto').getAttribute('aria-checked') === 'true',
      healthPath: el('fPath').value.trim() || '/',
      interval: parseInt(el('fInterval').value, 10) || 30,
      min: parseInt(el('fMin').value, 10) || 200,
      max: parseInt(el('fMax').value, 10) || 399,
      staticSiteId: (F && F.draft && F.draft.staticSiteId) || ''
    };
  }

  function openTunnelSheet(t) {
    var d = t ? {
      name: t.name, sourceType: t.sourceType || 'LOCAL', localUrl: t.localUrl || '', ids: pids(t),
      autoStart: !!t.autoStart, healthPath: t.healthPath || '/', interval: t.healthIntervalSeconds || 30,
      min: t.expectedStatusMin || 200, max: t.expectedStatusMax || 399,
      staticSiteId: t.staticSiteId || '', staticSite: t.staticSite || null
    } : {
      name: '', sourceType: 'LOCAL', localUrl: lastLocal || '', ids: defaultProviderIds(),
      autoStart: true, healthPath: '/', interval: 30, min: 200, max: 399, staticSiteId: '', staticSite: null
    };
    F = { type: 'tunnel', id: t ? t.id : '', version: t ? t.version : 0, draft: d, isNew: !t };
    renderTunnelSheet();
  }

  function renderTunnelSheet() {
    var d = F.draft, isNew = F.isNew;
    var provs = providers.slice().sort(function (a, b) { return a.priority - b.priority; });
    var routes = provs.map(function (p) {
      var on = d.ids.indexOf(p.id) >= 0;
      var name = PNAME[p.id] || p.name;
      var off = p.isEnabled === false;
      return '<div class="rw prw' + (off ? ' off' : '') + '">' +
        '<span class="ty sm" aria-hidden="true">' + (PMARK[p.id] || '') + '</span>' +
        '<span class="t"><b>' + esc(name) + '</b>' +
        '<small>' + esc(off ? T('已全局停用') : T(PDESC[p.id] || '')) + '</small></span>' +
        '<button type="button" class="sw" role="switch" data-provider="' + esc(p.id) + '" aria-checked="' +
          (!off && on ? 'true' : 'false') + '" aria-label="' + esc(T('启用 {provider}', { provider: name })) + '"' +
          (off ? ' disabled' : '') + '><i></i></button>' +
        '</div>';
    }).join('');

    var srcSeg = isNew
      ? '<div class="sg" id="fSrc" role="radiogroup" aria-label="' + esc(T('创建方式')) + '">' +
          '<i class="th" aria-hidden="true"></i>' +
          '<button type="button" role="radio" data-key="LOCAL" aria-checked="' + (d.sourceType !== 'STATIC') + '">' + esc(T('本地地址')) + '</button>' +
          '<button type="button" role="radio" data-key="STATIC" aria-checked="' + (d.sourceType === 'STATIC') + '">' + esc(T('静态站点')) + '</button>' +
        '</div>'
      : '<p class="hint mono">' + esc(d.sourceType === 'STATIC' ? T('静态站点') : T('本地地址')) + '</p>';

    var staticRow = '<div class="fld" id="fStaticRow"' + (d.sourceType === 'STATIC' ? '' : ' hidden') + '>' +
      '<span class="lbl">' + esc(T('静态站点文件')) + '</span>' +
      '<div class="drop">' +
        '<p class="hint" id="fStaticInfo">' + esc(d.staticSite ? (d.staticSite.entryPath + ' · ' + T('{count} 个文件，{size}', { count: d.staticSite.fileCount, size: fileSize(d.staticSite.totalSize) })) : T('选择或拖入 HTML 站点文件夹，上传后会自动创建静态站点。')) + '</p>' +
        '<div class="bgroup">' +
          '<button type="button" class="btn sm" data-act="pickStaticFiles">' + esc(T('选择文件')) + '</button>' +
          '<button type="button" class="btn sm" data-act="pickStaticDir">' + esc(T('选择文件夹')) + '</button>' +
          '<input type="file" id="fStaticInput" multiple hidden>' +
          '<input type="file" id="fStaticDir" webkitdirectory hidden>' +
        '</div>' +
      '</div>' +
    '</div>';

    var html =
      '<header class="sh-head">' +
        '<h2 id="sheetTitle">' + esc(T(isNew ? '新建隧道' : '编辑隧道')) + '</h2>' +
        '<button type="button" class="sq h" data-close aria-label="' + esc(T('关闭')) + '">' + IC.svg('x') + '</button>' +
      '</header>' +
      '<div class="sh-body">' +
        '<label class="fld"><span class="lbl">' + esc(T('名称')) + '</span>' +
          '<span class="in2"><input id="fName" maxlength="80" autocomplete="off" value="' + esc(d.name) + '" placeholder="' + esc(T('例如：设计预览')) + '"></span></label>' +
        '<div class="fld"><span class="lbl">' + esc(T('来源')) + '</span>' + srcSeg + '</div>' +
        '<label class="fld" id="fUrlRow"' + (d.sourceType === 'STATIC' ? ' hidden' : '') + '><span class="lbl">' + esc(T('本地地址')) + '</span>' +
          '<span class="in2"><input id="fUrl" autocomplete="off" placeholder="http://localhost:3000" value="' + esc(d.localUrl) + '"></span></label>' +
        staticRow +
        '<div class="fld"><span class="lbl">' + esc(T('服务商路由')) + '</span><div class="chks" id="fProvs">' + routes + '</div></div>' +
        '<div class="rw"><div class="t"><b>' + esc(T('自动启动')) + '</b><small>' + esc(T('应用打开时启动此隧道。')) + '</small></div>' +
          '<button type="button" class="sw2" id="fAuto" role="switch" aria-checked="' + (d.autoStart ? 'true' : 'false') + '"></button></div>' +
        '<div class="row4">' +
          '<label class="fld"><span class="lbl">' + esc(T('健康检查路径')) + '</span><span class="in2"><input id="fPath" value="' + esc(d.healthPath) + '"></span></label>' +
          '<label class="fld nr"><span class="lbl">' + esc(T('检查间隔（秒）')) + '</span><span class="in2"><input id="fInterval" inputmode="numeric" value="' + esc(d.interval) + '"></span></label>' +
          '<label class="fld nr"><span class="lbl">' + esc(T('最小状态码')) + '</span><span class="in2"><input id="fMin" inputmode="numeric" value="' + esc(d.min) + '"></span></label>' +
          '<label class="fld nr"><span class="lbl">' + esc(T('最大状态码')) + '</span><span class="in2"><input id="fMax" inputmode="numeric" value="' + esc(d.max) + '"></span></label>' +
        '</div>' +
        '<p class="hint">' + esc(T('公网连续失败三次后，路由会标记为降级，但链接不会自动替换。')) + '</p>' +
        '<p class="hint">' + esc(T('服务商 45 秒内未生成公网链接时，会自动停止该路由。')) + '</p>' +
        '<p class="err" id="fErr" role="alert"></p>' +
      '</div>' +
      '<footer class="sh-foot">' +
        '<button type="button" class="btn" data-close>' + esc(T('取消')) + '</button>' +
        '<button type="button" class="btn pri" data-act="saveTunnel" id="fSave">' + esc(T(isNew ? '创建隧道' : '保存隧道')) + '</button>' +
      '</footer>';

    window.UI.openSheet(html, { center: true, focus: false });
    el('fName').focus();
    $$('#fProvs [role="switch"]').forEach(function (routeSwitch) {
      window.UI.bindSwitch(routeSwitch, routeSwitch.getAttribute('aria-checked') === 'true');
    });

    if (el('fSrc')) {
      var seg = window.UI.Seg(el('fSrc'), function (v) {
        el('fSrc')._v = v;
        el('fUrlRow').hidden = v === 'STATIC';
        el('fStaticRow').hidden = v !== 'STATIC';
      });
      el('fSrc')._v = d.sourceType === 'STATIC' ? 'STATIC' : 'LOCAL';
      seg.live();
    }
    var fAuto = el('fAuto');
    fAuto.addEventListener('click', function () {
      var on = fAuto.getAttribute('aria-checked') !== 'true';
      fAuto.setAttribute('aria-checked', on ? 'true' : 'false');
    });
    ['fStaticInput', 'fStaticDir'].forEach(function (id) {
      var inp = el(id);
      if (!inp) return;
      inp.addEventListener('change', function () {
        if (inp.files && inp.files.length) uploadStaticFiles(inp.files);
        inp.value = '';
      });
    });
  }

  function uploadStaticFiles(fileList) {
    var files = Array.prototype.slice.call(fileList);
    if (!files.length) return;
    var info = el('fStaticInfo');
    if (info) info.textContent = T('正在写入静态站点') + ' …';
    var draftId = '';
    api('BeginStaticSite').then(function (r) {
      if (!r.ok) throw { code: r.code };
      draftId = r.data.id;
      var chain = Promise.resolve();
      files.forEach(function (f, i) {
        chain = chain.then(function () {
          if (info) info.textContent = T('正在写入静态站点') + ' ' + (i + 1) + ' / ' + files.length;
          var path = f.webkitRelativePath || f.name;
          return fileToBase64(f).then(function (data) {
            return api('AddStaticSiteFile', draftId, path, data);
          }).then(function (x) { if (!x.ok) throw { code: x.code }; });
        });
      });
      return chain.then(function () { return api('CompleteStaticSite', draftId); });
    }).then(function (r) {
      if (!r.ok) throw { code: r.code };
      var site = r.data;
      if (!F) return;
      F.draft.staticSiteId = site.id;
      F.draft.staticSite = site;
      if (info) info.textContent = site.entryPath + ' · ' + T('{count} 个文件，{size}', { count: site.fileCount, size: fileSize(site.totalSize) });
      window.UI.toast(T('静态站点已挂载到所选服务商路由'), 'ok');
    }).catch(function (e) {
      if (info) info.textContent = errText(e.code || 'UNKNOWN');
      window.UI.toast(errText(e.code || 'UNKNOWN'), 'err');
      if (draftId) api('DiscardStaticSiteDraft', draftId);
    });
  }

  function saveTunnel() {
    if (!F || F.type !== 'tunnel') return;
    var d = readTunnelForm();
    var errEl = el('fErr');
    function fail(msg) { errEl.textContent = msg; window.UI.toast(msg, 'err'); return false; }

    if (!d.name) { el('fName').focus(); return fail(T('请输入隧道名称')); }
    if (d.sourceType === 'LOCAL' && !/^https?:\/\/[^\s]+$/i.test(d.localUrl)) { el('fUrl').focus(); return fail(T('请输入有效的本地地址，例如 http://localhost:3000')); }
    if (d.sourceType === 'STATIC' && !d.staticSiteId) { return fail(T('请先上传静态站点文件')); }
    if (!d.ids.length) { return fail(T('保存前请至少添加一条服务商路由。')); }
    if (d.min > d.max) { return fail(T('最小状态码不能大于最大状态码。')); }

    var btn = el('fSave');
    btn.disabled = true;
    btn.dataset.busy = '1';                                  // 忙碌态只换状态不换文案：按钮宽度不变
    btn.setAttribute('aria-busy', 'true');

    var p;
    if (F.isNew) {
      p = api('CreateTunnel', {
        name: d.name, sourceType: d.sourceType,
        localUrl: d.sourceType === 'STATIC' ? '' : d.localUrl,
        staticSiteId: d.staticSiteId || '',
        providerId: d.ids[0], providerIds: d.ids,
        autoStart: d.autoStart, healthPath: d.healthPath,
        healthIntervalSeconds: d.interval, expectedStatusMin: d.min, expectedStatusMax: d.max
      });
    } else {
      p = api('UpdateTunnel', F.id, {
        name: d.name, localUrl: d.sourceType === 'STATIC' ? undefined : d.localUrl,
        providerId: d.ids[0], providerIds: d.ids,
        autoStart: d.autoStart, healthPath: d.healthPath,
        healthIntervalSeconds: d.interval, expectedStatusMin: d.min, expectedStatusMax: d.max,
        version: F.version
      });
    }
    p.then(function (r) {
      btn.disabled = false;
      delete btn.dataset.busy;
      btn.removeAttribute('aria-busy');
      if (!r.ok) { if (r.code === 'VERSION_CONFLICT') refreshSoon(); return fail(r.error); }
      var wasNew = F.isNew;
      if (wasNew && d.sourceType === 'LOCAL') lastLocal = d.localUrl;
      F = null;
      window.UI.closeSheet();
      window.UI.toast(T(wasNew ? (d.sourceType === 'STATIC' ? '静态站点已挂载到所选服务商路由' : '隧道已保存') : '隧道配置已更新'), 'ok');
      tick();
    });
  }

  /* ══════════════════════════════════════════════════════ 表单 · 服务商配置 */
  function findProvider(id) {
    for (var i = 0; i < providers.length; i++) if (providers[i].id === id) return providers[i];
    return null;
  }
  function renderProviderSourceHint() {
    var select = el('pCoreSource');
    var hint = el('pSourceHint');
    if (!select || !hint) return;
    if (select.value === 'auto') {
      hint.textContent = T('版本与 SHA-256 只取自官方发布元数据；官方下载失败时可切换镜像传输。');
      return;
    }
    var source = null;
    for (var i = 0; i < coreSources.length; i++) if (coreSources[i].id === select.value) source = coreSources[i];
    hint.textContent = T('下一次安装或更新使用 {source}；下载后仍校验 SHA-256。', {
      source: source ? source.name + ' · ' + source.baseUrl : select.value
    });
  }
  function openProviderSheet(id) {
    var p = findProvider(id); if (!p) return;
    F = { type: 'provider', id: id, draft: { endpoint: p.endpoint || '', coreMode: p.coreMode || 'BUILTIN', corePath: p.corePath || '', coreDownloadSource: p.coreDownloadSource || 'auto', sshHost: p.sshHost || '', sshPort: p.sshPort || 22, sshUser: p.sshUser || '', priority: p.priority || 0 } };
    var d = F.draft;
    var isCF = id === 'cloudflare';
    var hasSSH = id === 'serveo' || id === 'localhost.run' || id === 'srv.us';
    var sourceOptions = '<option value="auto">' + esc(T('自动（官方优先，失败时切换镜像）')) + '</option>';
    coreSources.forEach(function (source) {
      sourceOptions += '<option value="' + esc(source.id) + '">' + esc(source.name) + '</option>';
    });
    var html =
      '<header class="sh-head"><h2 id="sheetTitle">' + esc(T('配置')) + ' · ' + esc(PNAME[id] || p.name) + '</h2>' +
        '<button type="button" class="sq h" data-close aria-label="' + esc(T('关闭')) + '">' + IC.svg('x') + '</button></header>' +
      '<div class="sh-body">' +
        '<div class="fld"><span class="lbl">' + esc(T('核心模式')) + '</span>' +
          (isCF
            ? '<div class="sg" id="pCoreMode" role="radiogroup" aria-label="' + esc(T('核心模式')) + '"><i class="th" aria-hidden="true"></i>' +
              '<button type="button" role="radio" data-key="MANAGED" aria-checked="' + (d.coreMode !== 'EXTERNAL') + '">' + esc(T('托管核心')) + '</button>' +
              '<button type="button" role="radio" data-key="EXTERNAL" aria-checked="' + (d.coreMode === 'EXTERNAL') + '">' + esc(T('本地文件')) + '</button></div>'
            : '<p class="hint">' + esc(coreModeLabel(p.coreMode)) + '</p>') +
        '</div>' +
        '<label class="fld"><span class="lbl">' + esc(T('服务端点')) + '</span><span class="in2"><input id="pEndpoint" value="' + esc(d.endpoint) + '" autocomplete="off"></span></label>' +
        (isCF ? '<label class="fld"><span class="lbl">' + esc(T('核心路径')) + '</span><span class="in2"><input id="pCorePath" value="' + esc(d.corePath) + '" autocomplete="off" placeholder="' + esc(T('留空则自动托管')) + '"></span></label>' : '') +
        (isCF ? '<div class="fld"><span class="lbl">' + esc(T('核心下载源')) + '</span>' +
          '<div class="bgroup"><select id="pCoreSource" class="sel1 grow" aria-label="' + esc(T('核心下载源')) + '">' + sourceOptions + '</select>' +
          '<button type="button" class="btn" data-act="optimizeCoreSource" data-key="' + esc(id) + '">' + esc(T('测速优选')) + '</button></div>' +
          '<p class="hint" id="pSourceHint"></p><div class="src-results" id="pSourceResult" aria-live="polite"></div></div>' : '') +
        (hasSSH ? (
          '<label class="fld"><span class="lbl">' + esc(T('SSH 主机')) + '</span><span class="in2"><input id="pSshHost" value="' + esc(d.sshHost) + '" autocomplete="off"></span></label>' +
          '<div class="row2">' +
            '<label class="fld nr"><span class="lbl">' + esc(T('端口')) + '</span><span class="in2"><input id="pSshPort" inputmode="numeric" value="' + esc(d.sshPort) + '"></span></label>' +
            '<label class="fld"><span class="lbl">' + esc(T('用户')) + '</span><span class="in2"><input id="pSshUser" value="' + esc(d.sshUser) + '" autocomplete="off"></span></label>' +
          '</div>'
        ) : '') +
        '<label class="fld nr"><span class="lbl">' + esc(T('优先级')) + '</span><span class="in2"><input id="pPriority" inputmode="numeric" value="' + esc(d.priority) + '"></span></label>' +
        '<p class="hint">' + esc(T('仅使用 Cloudflare 官方发布版本更新，并在替换前校验 SHA-256。')) + '</p>' +
        '<p class="err" id="pErr" role="alert"></p>' +
      '</div>' +
      '<footer class="sh-foot">' +
        (isCF ? '<button type="button" class="btn" data-act="installCore" data-key="' + esc(id) + '">' + esc(T(p.coreVersion ? '更新核心' : '安装核心')) + '</button>' +
                '<button type="button" class="btn" data-act="rollbackCore" data-key="' + esc(id) + '">' + esc(T('回滚到上一版本')) + '</button>' : '') +
        '<button type="button" class="btn pri" data-act="saveProvider" data-key="' + esc(id) + '">' + esc(T('保存配置')) + '</button>' +
      '</footer>';
    window.UI.openSheet(html, { center: true });
    if (el('pCoreMode')) {
      var seg = window.UI.Seg(el('pCoreMode'), function (i) { el('pCoreMode')._v = i === 0 ? 'MANAGED' : 'EXTERNAL'; });
      el('pCoreMode')._v = d.coreMode === 'EXTERNAL' ? 'EXTERNAL' : 'MANAGED';
      seg.live();
    }
    if (el('pCoreSource')) {
      el('pCoreSource').value = d.coreDownloadSource;
      el('pCoreSource').addEventListener('change', renderProviderSourceHint);
      renderProviderSourceHint();
    }
  }

  function saveProvider(id) {
    var p = findProvider(id); if (!p) return;
    var input = { endpoint: el('pEndpoint').value.trim(), priority: parseInt(el('pPriority').value, 10) || 0 };
    if (id === 'cloudflare') {
      input.coreMode = (el('pCoreMode') && el('pCoreMode')._v) || 'MANAGED';
      input.corePath = el('pCorePath').value.trim();
      input.coreDownloadSource = el('pCoreSource').value;
    }
    if (el('pSshHost')) { input.sshHost = el('pSshHost').value.trim(); input.sshPort = parseInt(el('pSshPort').value, 10) || 22; input.sshUser = el('pSshUser').value.trim(); }
    markBusy('provider:' + id, 1);
    api('UpdateProvider', id, input).then(function (r) {
      markBusy('provider:' + id, 0);
      if (!r.ok) { el('pErr').textContent = r.error; window.UI.toast(r.error, 'err'); return; }
      F = null; window.UI.closeSheet();
      window.UI.toast(T('服务商配置已保存'), 'ok');
      tick();
    });
  }

  /* ══════════════════════════════════════════════════════════ Webhook 面板 */
  function openWebhookList(tunnelId) {
    var t = tunnels.filter(function (x) { return x.id === tunnelId; })[0]; if (!t) return;
    F = { type: 'webhooks', id: tunnelId };
    window.UI.openSheet(
      '<header class="sh-head"><h2 id="sheetTitle">Webhook · ' + esc(t.name) + '</h2>' +
        '<button type="button" class="sq h" data-close aria-label="' + esc(T('关闭')) + '">' + IC.svg('x') + '</button></header>' +
      '<div class="sh-body" id="whBody"><p class="hint">' + esc(T('正在加载订阅')) + '…</p></div>' +
      '<footer class="sh-foot"><button type="button" class="btn pri" data-act="newWebhook" data-key="' + esc(tunnelId) + '">' + esc(T('添加 Webhook')) + '</button></footer>',
      { center: true, focus: false });

    api('ListWebhooks', tunnelId).then(function (r) {
      if (!r.ok) { el('whBody').innerHTML = '<p class="err">' + esc(r.error) + '</p>'; return; }
      renderWebhookList(tunnelId, r.data || []);
    });
  }

  function renderWebhookList(tunnelId, list) {
    var body = el('whBody'); if (!body) return;
    if (!whSet || !whSet.enabled) {
      body.innerHTML = '<p class="note warn">' + esc(T('全局 Webhook 投递已停用。请先在设置中启用，再配置订阅。')) + '</p>';
    } else if (!list.length) {
      body.innerHTML = '<div class="empty"><b>' + esc(T('尚未配置 Webhook')) + '</b><p>' + esc(T('添加订阅后，匹配的隧道事件会异步投递。')) + '</p></div>';
      return;
    } else body.innerHTML = '';

    if (!list.length) return;
    var wrap = document.createElement('div');
    wrap.className = 'wh-list';
    list.forEach(function (w) {
      var row = document.createElement('div');
      row.className = 'wh-row';
      var stateTone = w.state === 'ACTIVE' ? 'live' : (w.state === 'PAUSED' ? 'am' : 'off');
      row.innerHTML =
        '<div class="wh-copy"><b>' + esc(w.name) + '</b>' +
          '<span class="pst ' + stateTone + '">' + esc(T(w.state === 'ACTIVE' ? '运行中' : w.state === 'PAUSED' ? '已暂停' : '已停用')) + '</span>' +
          '<small class="mono">' + esc(dispUrl(w.urlTemplate, 44)) + '</small>' +
          '<small>' + esc(T('{count} 种事件', { count: (w.eventTypes || []).length })) + (w.lastError ? ' · ' + esc(w.lastError) : '') + '</small>' +
        '</div>' +
        '<div class="wh-act">' +
          '<button type="button" class="sq h sm ib" data-act="testWebhook" data-key="' + esc(w.id) + '" data-tid="' + esc(tunnelId) + '" data-tip="' + esc(T('测试')) + '">' + IC.svg('play') + '</button>' +
          '<button type="button" class="sq h sm ib" data-act="deliveries" data-key="' + esc(w.id) + '" data-tid="' + esc(tunnelId) + '" data-tip="' + esc(T('投递记录')) + '">' + IC.svg('inbox') + '</button>' +
          '<button type="button" class="sq h sm ib" data-act="editWebhook" data-key="' + esc(w.id) + '" data-tid="' + esc(tunnelId) + '" data-tip="' + esc(T('编辑 Webhook')) + '">' + IC.svg('pencil') + '</button>' +
          '<button type="button" class="sq h sm ib" data-act="toggleWebhook" data-key="' + esc(w.id) + '" data-tid="' + esc(tunnelId) + '" data-tip="' + esc(T(w.state === 'PAUSED' ? '启用' : '暂停')) + '">' + IC.svg(w.state === 'PAUSED' ? 'play' : 'stop') + '</button>' +
          '<button type="button" class="sq h sm ib" data-act="delWebhook" data-key="' + esc(w.id) + '" data-tid="' + esc(tunnelId) + '" data-tip="' + esc(T('删除 Webhook')) + '">' + IC.svg('trash') + '</button>' +
        '</div>';
      wrap.appendChild(row);
    });
    body.appendChild(wrap);
  }

  function openWebhookEditor(tunnelId, webhook) {
    F = { type: 'webhook', id: tunnelId, wid: webhook ? webhook.id : '', version: webhook ? webhook.version : 0, editing: webhook || null };
    var w = webhook || { name: '', urlTemplate: '', bodyTemplate: '', headers: {}, eventTypes: [], allowPrivateTargets: false };
    var evs = whEvents.map(function (e) {
      var on = (w.eventTypes || []).indexOf(e.type) >= 0;
      return '<label class="chk"><input type="checkbox" value="' + esc(e.type) + '"' + (on ? ' checked' : '') + '><span class="chk-t"><b>' + esc(e.type) + '</b><small>' + esc(T(e.description || '')) + '</small></span></label>';
    }).join('');
    var hdr = Object.keys(w.headers || {}).map(function (k) { return k + ': ' + w.headers[k]; }).join('\n');
    window.UI.openSheet(
      '<header class="sh-head"><h2 id="sheetTitle">' + esc(T(webhook ? '编辑 Webhook' : '添加 Webhook')) + '</h2>' +
        '<button type="button" class="sq h" data-close aria-label="' + esc(T('关闭')) + '">' + IC.svg('x') + '</button></header>' +
      '<div class="sh-body">' +
        '<label class="fld"><span class="lbl">' + esc(T('名称')) + '</span><span class="in2"><input id="wName" value="' + esc(w.name) + '" placeholder="' + esc(T('例如：发布通知')) + '"></span></label>' +
        '<label class="fld"><span class="lbl">' + esc(T('URL 模板')) + '</span><span class="in2"><input id="wUrl" value="' + esc(w.urlTemplate) + '" placeholder="https://example.com/hook"></span></label>' +
        '<label class="fld"><span class="lbl">' + esc(T('JSON 请求体模板')) + '</span><span class="in2 ta"><textarea id="wBody" rows="3" placeholder="' + esc(T('留空会发送完整事件信封。')) + '">' + esc(w.bodyTemplate || '') + '</textarea></span></label>' +
        '<label class="fld"><span class="lbl">' + esc(T('HTTP 请求头')) + '</span><span class="in2 ta"><textarea id="wHeaders" rows="2" placeholder="Authorization: Bearer {system.time.utc}">' + esc(hdr) + '</textarea></span></label>' +
        '<div class="fld"><span class="lbl">' + esc(T('订阅事件')) + '</span><div class="chks" id="wEvents">' + evs + '</div></div>' +
        '<div class="rw"><div class="t"><b>' + esc(T('允许私有网络目标')) + '</b><small>' + esc(T('仅对可信的内部端点启用。公网目标仍建议使用 HTTPS。')) + '</small></div>' +
          '<button type="button" class="sw2" id="wPrivate" role="switch" aria-checked="' + (w.allowPrivateTargets ? 'true' : 'false') + '"></button></div>' +
        '<p class="err" id="wErr" role="alert"></p>' +
      '</div>' +
      '<footer class="sh-foot">' +
        '<button type="button" class="btn" data-act="webhookList" data-key="' + esc(tunnelId) + '">' + esc(T('返回')) + '</button>' +
        '<button type="button" class="btn pri" data-act="saveWebhook" data-key="' + esc(tunnelId) + '">' + esc(T('保存 Webhook')) + '</button>' +
      '</footer>', { center: true });
    el('wPrivate').addEventListener('click', function () {
      this.setAttribute('aria-checked', this.getAttribute('aria-checked') === 'true' ? 'false' : 'true');
    });
  }

  function saveWebhook(tunnelId) {
    var name = el('wName').value.trim();
    var url = el('wUrl').value.trim();
    var errEl = el('wErr');
    function fail(m) { errEl.textContent = m; window.UI.toast(m, 'err'); }
    if (!name) { el('wName').focus(); return fail(T('请输入 Webhook 名称。')); }
    if (!url) { el('wUrl').focus(); return fail(T('请输入 URL 模板。')); }
    var events = [];
    $$('#wEvents input:checked').forEach(function (c) { events.push(c.value); });
    if (!events.length) return fail(T('请至少选择一个事件。'));

    var headers = {};
    el('wHeaders').value.split('\n').forEach(function (line) {
      var i = line.indexOf(':'); if (i < 0) return;
      var k = line.slice(0, i).trim(), v = line.slice(i + 1).trim();
      if (k) headers[k] = v;
    });
    var input = {
      name: name, urlTemplate: url, bodyTemplate: el('wBody').value,
      headers: headers, eventTypes: events,
      allowPrivateTargets: el('wPrivate').getAttribute('aria-checked') === 'true'
    };
    var p = F.wid
      ? api('UpdateWebhook', tunnelId, F.wid, Object.assign({}, input, { version: F.version }))
      : api('CreateWebhook', tunnelId, input);
    p.then(function (r) {
      if (!r.ok) return fail(r.error);
      window.UI.toast(T(F.wid ? 'Webhook 已保存' : 'Webhook 已创建'), 'ok');
      if (r.data && r.data.signingSecret) window.UI.toast(T('签名密钥只显示一次') + ' · ' + r.data.signingSecret, 'ok', 8000);
      openWebhookList(tunnelId);
    });
  }

  function openDeliveries(tunnelId, webhookId) {
    window.UI.openSheet(
      '<header class="sh-head"><h2 id="sheetTitle">' + esc(T('投递记录')) + '</h2>' +
        '<button type="button" class="sq h" data-close aria-label="' + esc(T('关闭')) + '">' + IC.svg('x') + '</button></header>' +
      '<div class="sh-body" id="dlBody"><p class="hint">' + esc(T('正在加载投递记录')) + '…</p></div>', { center: true, focus: false });
    api('ListWebhookDeliveries', tunnelId, webhookId, 20).then(function (r) {
      var body = el('dlBody'); if (!body) return;
      if (!r.ok) { body.innerHTML = '<p class="err">' + esc(r.error) + '</p>'; return; }
      var list = r.data || [];
      if (!list.length) { body.innerHTML = '<div class="empty"><b>' + esc(T('还没有投递记录。发送一个测试事件以验证端点。')) + '</b></div>'; return; }
      body.innerHTML = list.map(function (d) {
        var tone = d.state === 'SUCCEEDED' ? 'live' : d.state === 'FAILED' ? 'err' : 'am';
        var label = T(d.state === 'SUCCEEDED' ? '成功' : d.state === 'FAILED' ? '失败' : d.state === 'RETRYING' ? '等待重试' : '已排队');
        return '<div class="dl-row">' +
          '<span class="pst ' + tone + '">' + esc(label) + '</span>' +
          '<b class="mono">' + esc(d.eventType || '') + '</b>' +
          '<small class="tnum">' + esc(fmtTime(d.createdAt)) + ' · ' + esc(T('{count} 次尝试', { count: d.attemptCount || 0 })) + (d.responseStatus ? ' · HTTP ' + d.responseStatus : '') + '</small>' +
          (d.lastError ? '<small class="err">' + esc(d.lastError) + '</small>' : '') +
          '<button type="button" class="btn sm" data-act="replayDelivery" data-key="' + esc(d.id) + '" data-tid="' + esc(tunnelId) + '" data-wid="' + esc(webhookId) + '">' + esc(T('重放投递')) + '</button>' +
        '</div>';
      }).join('');
    });
  }

  /* ══════════════════════════════════════════════════════════════ QR 弹窗 */
  function openQr(url, name, providerId) {
    name = name || T('隧道');
    providerId = providerId || '';
    window.UI.openSheet(
      '<header class="sh-head"><h2 id="sheetTitle">' + esc(name) + '</h2>' +
        '<button type="button" class="sq h" data-close aria-label="' + esc(T('关闭')) + '">' + IC.svg('x') + '</button></header>' +
      '<div class="sh-body qr-body">' +
        '<div class="qr-box"><canvas id="qrCv" width="1080" height="1350" role="img" aria-label="' + esc(T('{title} 二维码', { title: name })) + '"></canvas></div>' +
        '<p class="qr-url mono">' + esc(url) + '</p>' +
        '<p class="hint">' + esc(T('二维码在本地生成，不会上传给第三方。')) + '</p>' +
      '</div>' +
      '<footer class="sh-foot">' +
        '<button type="button" class="btn" data-act="qrDownload">' + esc(T('下载 PNG')) + '</button>' +
        '<button type="button" class="btn pri" data-cp="' + esc(url) + '">' + esc(T('复制链接')) + '</button>' +
      '</footer>', { center: true, focus: false });
    var cv = el('qrCv');
    var options = {
      provider: providerId,
      providerName: PNAME[providerId] || providerId,
      providerLabel: T('服务提供商'),
      providerMark: PMARK[providerId] || ''
    };
    cv.dataset.url = url;
    cv.dataset.provider = options.provider;
    cv.dataset.providerName = options.providerName;
    cv.dataset.providerLabel = options.providerLabel;
    cv.dataset.providerMark = options.providerMark;
    cv._qrReady = window.QR.draw(cv, url, options);
  }

  /* ══════════════════════════════════════════════════════════════ 动作表 */
  function findTunnel(id) { for (var i = 0; i < tunnels.length; i++) if (tunnels[i].id === id) return tunnels[i]; return null; }

  function refreshSoon() { if (refreshSoon.t) clearTimeout(refreshSoon.t); refreshSoon.t = setTimeout(function () { tick(); }, 250); }

  var operationTimers = {};
  function watchOperation(id, done) {
    if (!id) return done({ ok: false, error: errText('UNKNOWN') });
    var attempts = 0;
    function finish(result) {
      delete operationTimers[id];
      done(result);
    }
    function poll() {
      attempts++;
      api('GetOperation', id).then(function (r) {
        if (!r.ok) {
          if (r.code === 'NETWORK_ERROR' && attempts < 40) {
            operationTimers[id] = setTimeout(poll, 3000);
            return;
          }
          return finish(r);
        }
        var op = r.data || {};
        if (op.state === 'SUCCEEDED') return finish({ ok: true, data: op });
        if (op.state === 'FAILED' || op.state === 'CANCELLED') {
          return finish({ ok: false, data: op, error: op.error || errText('UNKNOWN') });
        }
        if (attempts >= 1200) return finish({ ok: false, data: op, error: errText('OPERATION_TIMEOUT') });
        operationTimers[id] = setTimeout(poll, 1000);
      });
    }
    poll();
  }

  var ACT = {
    /* —— 隧道 —— */
    newTunnel: function () { openTunnelSheet(null); },
    editTunnel: function (t) { var x = findTunnel(t.dataset.key); if (x) openTunnelSheet(x); },
    delTunnel: function (t) {
      var x = findTunnel(t.dataset.key); if (!x) return;
      window.UI.confirm({ title: T('删除隧道“{name}”？', { name: x.name }), body: T('隧道配置、运行状态及相关记录都会被删除，且无法撤销。'), ok: T('删除隧道') })
        .then(function (yes) {
          if (!yes) return;
          api('DeleteTunnel', x.id).then(function (r) {
            if (!r.ok) return window.UI.toast(r.error, 'err');
            window.UI.toast(T('隧道已删除'), 'ok'); tick();
          });
        });
    },
    toggleTunnel: function (t) {
      var x = findTunnel(t.dataset.key); if (!x) return;
      if (isBusy('toggle:' + x.id)) return;
      markBusy('toggle:' + x.id, 1);
      var want = !x.isEnabled;
      var p = want
        ? api('SetTunnelEnabled', x.id, true).then(function (r) { return r.ok ? api('StartTunnel', x.id, false) : r; })
        : api('StopTunnel', x.id).then(function (r) { return r.ok ? api('SetTunnelEnabled', x.id, false) : r; });
      p.then(function (r) {
        markBusy('toggle:' + x.id, 0);
        if (!r.ok) window.UI.toast(r.error, 'err');
        else window.UI.toast(T(want ? '隧道已启用' : '隧道已停用'), 'ok');
        tick();
      });
    },
    expandTunnel: function (t) { openIds[t.dataset.key] = !openIds[t.dataset.key]; renderTunnels(); },
    refreshTunnel: function (t) {
      var id = t.dataset.key; if (isBusy('refresh:' + id)) return;
      markBusy('refresh:' + id, 1); renderTunnels();
      api('RefreshTunnelLink', id).then(function (r) {
        markBusy('refresh:' + id, 0);
        window.UI.toast(r.ok ? T('已生成新链接') + ' · ' + T('之前的链接已失效') : r.error, r.ok ? 'ok' : 'err');
        tick();
      });
    },
    copyUrl: function (t) { window.UI.copy(t.dataset.key || '').then(function (ok) { window.UI.toast(ok ? T('已复制公网链接') : T('剪贴板不可用'), ok ? 'ok' : 'err'); }); },
    openUrl: function (t) { api('OpenExternalURL', t.dataset.key || ''); },
    qr: function (t) { openQr(t.dataset.key || '', t.dataset.name || '', t.dataset.pid || ''); },
    checkRoute: function (t) {
      var key = 'health:' + t.dataset.key + ':' + t.dataset.pid;
      if (isBusy(key)) return;
      markBusy(key, 1); renderTunnels();
      var p = t.dataset.run ? api('CheckTunnelRunHealth', t.dataset.key, t.dataset.run) : api('CheckTunnelHealth', t.dataset.key);
      p.then(function (r) {
        markBusy(key, 0);
        if (r.ok && r.data) window.UI.toast(T('健康检查完成') + ' · ' + T('得分 {score}，延迟 {latency} ms', { score: r.data.score, latency: r.data.latencyMs }), 'ok');
        else if (!r.ok) window.UI.toast(r.error, 'err');
        tick();
      });
    },
    refreshRoute: function (t) {
      var key = 'refresh:' + t.dataset.key + ':' + t.dataset.pid;
      if (isBusy(key)) return;
      markBusy(key, 1); renderTunnels();
      api('RefreshTunnelProviderLink', t.dataset.key, t.dataset.pid).then(function (r) {
        markBusy(key, 0);
        window.UI.toast(r.ok ? T('{provider} 链接已刷新', { provider: PNAME[t.dataset.pid] || t.dataset.pid }) : r.error, r.ok ? 'ok' : 'err');
        tick();
      });
    },
    removeRoute: function (t) {
      var x = findTunnel(t.dataset.key); if (!x) return;
      window.UI.confirm({ title: T('移除 {provider} 路由', { provider: PNAME[t.dataset.pid] }), body: T('已单独停止并移除 {provider}，其他路由保持运行。', { provider: PNAME[t.dataset.pid] }), ok: T('移除') })
        .then(function (yes) {
          if (!yes) return;
          api('RemoveTunnelProvider', x.id, t.dataset.pid).then(function (r) {
            window.UI.toast(r.ok ? T('服务商路由已移除') : r.error, r.ok ? 'ok' : 'err'); tick();
          });
        });
    },

    /* —— 隧道表单 —— */
    saveTunnel: function () { saveTunnel(); },
    saveForm: function () { if (F && F.type === 'tunnel') saveTunnel(); },
    pickStaticFiles: function () { el('fStaticInput').click(); },
    pickStaticDir: function () { el('fStaticDir').click(); },

    /* —— Webhook —— */
    webhooks: function (t) { openWebhookList(t.dataset.key); },
    webhookList: function (t) { openWebhookList(t.dataset.key); },
    newWebhook: function (t) { openWebhookEditor(t.dataset.key, null); },
    editWebhook: function (t) {
      api('ListWebhooks', t.dataset.tid).then(function (r) {
        if (!r.ok) return window.UI.toast(r.error, 'err');
        var w = (r.data || []).filter(function (x) { return x.id === t.dataset.key; })[0];
        if (w) openWebhookEditor(t.dataset.tid, w);
      });
    },
    delWebhook: function (t) {
      window.UI.confirm({ title: T('删除 Webhook“{name}”？', { name: '' }), body: T('Webhook 配置和投递记录都会被删除，且无法撤销。'), ok: T('删除') })
        .then(function (yes) {
          if (!yes) return;
          api('DeleteWebhook', t.dataset.tid, t.dataset.key).then(function (r) {
            window.UI.toast(r.ok ? T('Webhook 已删除') : r.error, r.ok ? 'ok' : 'err');
            openWebhookList(t.dataset.tid);
          });
        });
    },
    toggleWebhook: function (t) {
      api('ListWebhooks', t.dataset.tid).then(function (r) {
        if (!r.ok) return;
        var w = (r.data || []).filter(function (x) { return x.id === t.dataset.key; })[0]; if (!w) return;
        var want = w.state === 'PAUSED' ? 'ACTIVE' : 'PAUSED';
        api('UpdateWebhook', t.dataset.tid, w.id, { state: want, version: w.version }).then(function (x) {
          window.UI.toast(x.ok ? T('Webhook 已保存') : x.error, x.ok ? 'ok' : 'err');
          openWebhookList(t.dataset.tid);
        });
      });
    },
    testWebhook: function (t) {
      api('SendWebhookTest', t.dataset.tid, t.dataset.key, '').then(function (r) {
        window.UI.toast(r.ok ? T('测试事件已排队') : r.error, r.ok ? 'ok' : 'err');
      });
    },
    saveWebhook: function (t) { saveWebhook(t.dataset.key); },
    deliveries: function (t) { openDeliveries(t.dataset.tid, t.dataset.key); },
    replayDelivery: function (t) {
      api('ReplayWebhookDelivery', t.dataset.tid, t.dataset.wid, t.dataset.key).then(function (r) {
        window.UI.toast(r.ok ? T('投递已重新排队') : r.error, r.ok ? 'ok' : 'err');
        if (r.ok) openDeliveries(t.dataset.tid, t.dataset.wid);
      });
    },

    /* —— 服务商 —— */
    checkProvider: function (t) {
      var id = t.dataset.key; if (isBusy('provider:' + id)) return;
      markBusy('provider:' + id, 1); renderProviders();
      api('CheckProvider', id).then(function (r) {
        markBusy('provider:' + id, 0);
        window.UI.toast(r.ok ? T('核心检查完成') + (r.data && r.data.message ? ' · ' + r.data.message : '') : r.error, r.ok ? 'ok' : 'err');
        tick();
      });
    },
    configProvider: function (t) { openProviderSheet(t.dataset.key); },
    toggleProvider: function (t) {
      var p = findProvider(t.dataset.key); if (!p) return;
      api('UpdateProvider', p.id, { isEnabled: p.isEnabled === false }).then(function (r) {
        if (!r.ok) return window.UI.toast(r.error, 'err');
        window.UI.toast(T('服务商配置已保存'), 'ok'); tick();
      });
    },
    saveProvider: function (t) { saveProvider(t.dataset.key); },
    installCore: function (t) {
      var id = t.dataset.key;
      if (isBusy('core:' + id)) return;
      var p = findProvider(id);
      var wasInstalled = !!(p && p.coreVersion);
      markBusy('core:' + id, 1);
      t.dataset.busy = '1';
      t.disabled = true;
      renderProviders();
      api('InstallProviderCore', t.dataset.key).then(function (r) {
        if (!r.ok) {
          markBusy('core:' + id, 0);
          renderProviders();
          window.UI.toast(r.error, 'err');
          tick();
          return;
        }
        window.UI.toast(T(wasInstalled ? '核心更新已开始' : '核心安装已开始'), 'ok');
        watchOperation(r.data && r.data.id, function (result) {
          markBusy('core:' + id, 0);
          renderProviders();
          window.UI.toast(
            result.ok
              ? T(wasInstalled ? '核心更新完成' : '核心安装完成')
              : T(wasInstalled ? '核心更新失败：{error}' : '核心安装失败：{error}', {
                error: result.error || errText('UNKNOWN')
              }),
            result.ok ? 'ok' : 'err'
          );
          tick();
        });
      });
    },
    optimizeCoreSource: function (t) {
      var id = t.dataset.key;
      if (isBusy('source:' + id)) return;
      markBusy('source:' + id, 1);
      t.dataset.busy = '1';
      t.disabled = true;
      api('OptimizeCoreSource', id).then(function (r) {
        markBusy('source:' + id, 0);
        t.disabled = false;
        delete t.dataset.busy;
        if (!r.ok) {
          window.UI.toast(r.error, 'err');
          return;
        }
        var result = r.data || {};
        var rows = (result.sources || []).map(function (source) {
          return '<span class="src-res ' + (source.available ? 'ok' : 'fail') + '"' +
            (source.error ? ' title="' + esc(source.error) + '"' : '') + '>' +
            '<b>' + esc(source.name) + '</b><span>' +
            esc(source.available ? source.latencyMs + ' ms' : T('不可用')) + '</span></span>';
        }).join('');
        if (el('pSourceResult')) el('pSourceResult').innerHTML = rows;
        if (result.recommended && el('pCoreSource')) {
          el('pCoreSource').value = result.recommended;
          if (F && F.type === 'provider' && F.draft) F.draft.coreDownloadSource = result.recommended;
          renderProviderSourceHint();
        }
        window.UI.toast(
          result.recommended
            ? T('测速完成，已选择最快下载源：{source}', { source: coreSourceName(result.recommended) })
            : T('测速完成，但没有可用的下载源。'),
          result.recommended ? 'ok' : 'err'
        );
        tick();
      });
    },
    rollbackCore: function (t) {
      var id = t.dataset.key;
      if (isBusy('core:' + id)) return;
      markBusy('core:' + id, 1);
      renderProviders();
      api('RollbackProviderCore', id).then(function (r) {
        if (!r.ok) {
          markBusy('core:' + id, 0);
          renderProviders();
          window.UI.toast(r.error, 'err');
          tick();
          return;
        }
        window.UI.toast(T('核心回滚已开始'), 'ok');
        watchOperation(r.data && r.data.id, function (result) {
          markBusy('core:' + id, 0);
          renderProviders();
          window.UI.toast(
            result.ok
              ? T('核心回滚完成')
              : T('核心回滚失败：{error}', { error: result.error || errText('UNKNOWN') }),
            result.ok ? 'ok' : 'err'
          );
          tick();
        });
      });
    },

    /* —— 日志 —— */
    logRefresh: function () { if (selTunnel) loadLogs(selTunnel); },

    /* —— 设置 —— */
    lang: function (t) { setLang(t.dataset.key); },
    pickAscii: function (t) {
      var next = t.dataset.key || '';
      asciiPreset = window.ASCII && window.ASCII.isPreset(next) ? next : '';
      applyAsciiPreset(true);
    },
    toggleApiToken: function () {
      if (tokens.api) { tokens.api = ''; renderSettings(); return; }
      api('RevealAPIToken').then(function (r) { if (r.ok) { tokens.api = r.data || ''; renderSettings(); } else window.UI.toast(r.error, 'err'); });
    },
    copyApiToken: function () {
      if (tokens.api) return window.UI.copy(tokens.api).then(function (ok) { window.UI.toast(ok ? T('已复制 API 令牌') : T('剪贴板不可用'), ok ? 'ok' : 'err'); });
      api('RevealAPIToken').then(function (r) { if (r.ok) window.UI.copy(r.data || '').then(function (ok) { window.UI.toast(ok ? T('已复制 API 令牌') : T('剪贴板不可用'), ok ? 'ok' : 'err'); }); });
    },
    rotateApiToken: function () {
      window.UI.confirm({ title: T('轮换令牌'), body: T('之前的令牌已失效'), ok: T('轮换') }).then(function (yes) {
        if (!yes) return;
        api('RotateAPIToken').then(function (r) {
          if (!r.ok) return window.UI.toast(r.error, 'err');
          apiSet = r.data; tokens.api = '';
          api('RevealAPIToken').then(function (x) { if (x.ok) tokens.api = x.data || ''; renderSettings(); });
          window.UI.toast(T('令牌已轮换'), 'ok');
        });
      });
    },
    toggleMcpToken: function () {
      if (tokens.mcp) { tokens.mcp = ''; renderSettings(); return; }
      api('RevealMCPToken').then(function (r) { if (r.ok) { tokens.mcp = r.data || ''; renderSettings(); } else window.UI.toast(r.error, 'err'); });
    },
    copyMcpToken: function () {
      if (tokens.mcp) return window.UI.copy(tokens.mcp).then(function (ok) { window.UI.toast(ok ? T('已复制 MCP 令牌') : T('剪贴板不可用'), ok ? 'ok' : 'err'); });
      api('RevealMCPToken').then(function (r) { if (r.ok) window.UI.copy(r.data || '').then(function (ok) { window.UI.toast(ok ? T('已复制 MCP 令牌') : T('剪贴板不可用'), ok ? 'ok' : 'err'); }); });
    },
    rotateMcpToken: function () {
      window.UI.confirm({ title: T('轮换 MCP 令牌'), body: T('之前的 MCP 令牌已失效，REST 令牌不受影响。'), ok: T('轮换') }).then(function (yes) {
        if (!yes) return;
        api('RotateMCPToken').then(function (r) {
          if (!r.ok) return window.UI.toast(r.error, 'err');
          mcpSet = r.data; tokens.mcp = '';
          api('RevealMCPToken').then(function (x) { if (x.ok) tokens.mcp = x.data || ''; renderSettings(); });
          window.UI.toast(T('MCP 令牌已轮换'), 'ok');
        });
      });
    },
    copyApiBase: function () { window.UI.copy(baseUrl(apiSet && apiSet.listen) + '/api/v1'); },
    copyMcpUrl: function () { window.UI.copy(baseUrl(apiSet && apiSet.listen) + '/mcp'); },
    applyListen: function () {
      if (listenBusy) return;
      var j = joinListen(el('listenHost').value, el('listenPort').value);
      if (!j.ok) {
        el('listenHint').textContent = j.why;
        el('listenHint').classList.add('err');
        (el('listenHost').value.trim() ? el('listenPort') : el('listenHost')).focus();
        nudgeListenSave();
        return;
      }
      if (!listenDirty()) return;
      listenBusy = true;
      el('listenSave').setAttribute('data-busy', '1');
      syncListen();
      api('UpdateLocalInterfaceSettings', j.value).then(function (r) {
        listenBusy = false;
        el('listenSave').removeAttribute('data-busy');
        if (!r.ok) {
          syncListen();
          el('listenHint').textContent = r.error;
          el('listenHint').classList.add('err');
          window.UI.toast(r.error, 'err');
          return;
        }
        apiSet = r.data.api; mcpSet = r.data.mcp;
        window.UI.toast(r.data.api.enabled ? T('本机接口已启用') + ' · ' + r.data.api.listen : T('本机接口已停用'), 'ok');
        renderSettings();
      });
    },
    resetListen: function () {
      if (!apiSet) return;
      var c = splitListen(apiSet.listen);
      el('listenHost').value = c.host; el('listenPort').value = c.port;
      syncListen();
    },
    restoreListen: function () {
      el('listenHost').value = DEFAULT_LISTEN.host;
      el('listenPort').value = DEFAULT_LISTEN.port;
      syncListen();
      el('listenSave').focus();
    },
    saveListen: function () { ACT.applyListen(); },
    saveWebhookPolicy: function () {
      var input = {
        timeoutSeconds: parseInt(el('whTimeout').value, 10) || 10,
        maxAttempts: parseInt(el('whAttempts').value, 10) || 8,
        retryBaseSeconds: parseInt(el('whRetry').value, 10) || 300,
        failureThreshold: parseInt(el('whFail').value, 10) || 8,
        maxConcurrency: parseInt(el('whConc').value, 10) || 4
      };
      api('UpdateWebhookSettings', input).then(function (r) {
        if (!r.ok) return window.UI.toast(r.error, 'err');
        whSet = r.data;
        window.UI.toast(T('Webhook 投递') + ' · ' + T('超时 {timeout} 秒，最多尝试 {attempts} 次', { timeout: whSet.timeoutSeconds, attempts: whSet.maxAttempts }), 'ok');
        renderSettings();
      });
    },
    backup: function () {
      markBusy('backup', 1);
      api('BackupData').then(function (r) {
        markBusy('backup', 0);
        if (!r.ok) return window.UI.toast(r.error, 'err');
        put1(el('dataHint'), 'text', r.data.path);
        window.UI.toast(T('数据备份完成'), 'ok');
      });
    },
    restorePick: function () { el('restoreFile').click(); },
    delSite: function (t) {
      window.UI.confirm({ title: T('删除静态站点文件'), body: T('将永久删除该站点及其全部静态文件。正在被隧道引用的站点不会被删除。'), ok: T('删除站点') })
        .then(function (yes) {
          if (!yes) return;
          api('DeleteStaticSite', t.dataset.key).then(function (r) {
            window.UI.toast(r.ok ? T('静态站点已删除') : r.error, r.ok ? 'ok' : 'err');
            loadSites();
          });
        });
    },
    qrDownload: function () {
      var cv = el('qrCv'); if (!cv) return;
      var options = {
        provider: cv.dataset.provider || '',
        providerName: cv.dataset.providerName || '',
        providerLabel: cv.dataset.providerLabel || '',
        providerMark: cv.dataset.providerMark || ''
      };
      var ready = cv._qrReady || window.QR.draw(cv, cv.dataset.url || '', options);
      Promise.resolve(ready).then(function () {
        if (!el('qrCv')) return;
        var a = document.createElement('a');
        a.href = cv.toDataURL('image/png');
        a.download = 'apace-qr.png';
        document.body.appendChild(a);
        a.click();
        a.remove();
      });
    }
  };
  window.ACT = ACT;

  /* ══════════════════════════════════════════════════════════ 轮询与事件 */
  var inflight = false;
  function tick() {
    if (inflight) return;
    inflight = true;
    api('Snapshot').then(function (r) {
      inflight = false;
      if (!r.ok) { if (online) { online = 0; renderSub(); } return; }
      var wasOffline = !online;
      online = 1;
      applySnapshot(r.data);
      renderAll();
      if (wasOffline) window.UI.toast(T('已重新连接'), 'ok');
      if (page === 2 && logFollow && selTunnel) loadLogs(selTunnel, true);
    });
  }

  function loadLogs(id, silent) {
    if (!id) return;
    selTunnel = id;
    api('ListLogs', id, 200).then(function (r) {
      if (!r.ok) { if (!silent) window.UI.toast(r.error, 'err'); return; }
      logs[id] = r.data || [];
      if (page === 2) renderLogs();
    });
  }

  function loadSites() {
    api('ListStaticSites', 100, 0).then(function (r) {
      if (!r.ok) return;
      sites = (r.data && r.data.sites) || [];
      sitesLoaded = true;
      renderSites();
    });
  }

  function initEvents() {
    if (backend === 'web') {
      try {
        var es = new EventSource('ui-api/events');
        ['tunnel:state', 'tunnel:url', 'tunnel:health', 'provider:core-state', 'provider:changed',
          'webhook:settings', 'webhook:changed'].forEach(function (n) { es.addEventListener(n, refreshSoon); });
        es.addEventListener('tunnel:log', function () { if (selTunnel) loadLogs(selTunnel, true); });
      } catch (e) { /* 无 SSE：3s 轮询兜底 */ }
    } else if (backend === 'desktop') {
      window._wails = window._wails || {};
      window._wails.dispatchWailsEvent = function (ev) {
        var n = (ev && ev.name) || '';
        if (n === 'tunnel:log') { if (selTunnel) loadLogs(selTunnel, true); }
        refreshSoon();
      };
    }
  }

  /* ══════════════════════════════════════════════════════════ 语言切换 */
  function commitLang(lang) {
    window.I18N.set(lang);
    document.documentElement.lang = lang;
    document.title = T('Apace 快速隧道');
    window.I18N.apply(document);
    window.UI.buildRail();
    window.UI.aim();
    rebuildLists = true;
    el('logTunnel')._sig = '';
    if (window.STAGE && window.STAGE.relabel) window.STAGE.relabel();
    renderAll();
  }

  function setLang(lang, event) {
    if (
      !event ||
      !document.startViewTransition ||
      KIT.calm ||
      KIT.QL > 1 ||
      !event.clientX
    ) {
      commitLang(lang);
      return;
    }
    var x = event.clientX;
    var y = event.clientY;
    var radius = Math.hypot(Math.max(x, innerWidth - x), Math.max(y, innerHeight - y));
    document.startViewTransition(function () { commitLang(lang); }).ready.then(function () {
      document.documentElement.animate(
        {
          clipPath: [
            'circle(0 at ' + x + 'px ' + y + 'px)',
            'circle(' + radius + 'px at ' + x + 'px ' + y + 'px)'
          ]
        },
        {
          duration: 520,
          easing: 'cubic-bezier(.4,0,.2,1)',
          pseudoElement: '::view-transition-new(root)'
        }
      );
    }).catch(function () { });
  }

  /* ══════════════════════════════════════════════════════════ 控件接线 */
  var segLog = null;

  function onMcpPerm(perm) {
    var cur = mcpSet ? mcpSet.permission : 'BASIC';
    if (perm === cur) return;
    var enabling = mcpSet && mcpSet.enabled;
    var go = function (ack) {
      api('UpdateMCPSettings', !!enabling, perm, !!ack).then(function (r) {
        if (!r.ok) { window.UI.toast(r.error, 'err'); if (segMcp) segMcp.set(['BASIC', 'ADVANCED', 'FULL'].indexOf(cur), true); return; }
        mcpSet = r.data; renderSettings();
        window.UI.toast(T('MCP 设置已保存'), 'ok');
      });
    };
    if (perm === 'FULL' && cur !== 'FULL') {
      window.UI.confirm({ title: T('启用完整权限需要确认'), body: T('MCP 客户端将获得全部资源数据和管理工具的访问权限。'), ok: T('确认完整权限') })
        .then(function (yes) {
          if (yes) go(true);
          else if (segMcp) segMcp.set(['BASIC', 'ADVANCED', 'FULL'].indexOf(cur), true);
        });
    } else go(false);
  }

  function onMcpToggle(on) {
    var perm = mcpSet ? mcpSet.permission : 'BASIC';
    api('UpdateMCPSettings', on, perm, false).then(function (r) {
      if (!r.ok) { window.UI.toast(r.error, 'err'); if (swMcp) swMcp.set(!!(mcpSet && mcpSet.enabled), false); return; }
      mcpSet = r.data; renderSettings();
      window.UI.toast(on ? T('MCP 已启用') : T('MCP 设置已保存'), 'ok');
    });
  }

  function onWhToggle(on) {
    api('UpdateWebhookSettings', { enabled: on }).then(function (r) {
      if (!r.ok) { window.UI.toast(r.error, 'err'); if (swWh) swWh.set(!!(whSet && whSet.enabled), false); return; }
      whSet = r.data; renderSettings();
      window.UI.toast(on ? T('Webhook 投递已启用') : T('Webhook 投递已暂停'), 'ok');
    });
  }

  function onRestoreFile() {
    var f = el('restoreFile').files && el('restoreFile').files[0];
    el('restoreFile').value = '';
    if (!f) return;
    if (f.size > 40 * 1024 * 1024) return window.UI.toast(T('备份文件不能超过 40 MiB。'), 'err');
    window.UI.confirm({ title: T('恢复本地数据'), body: T('使用选定的 SQLite 备份替换当前隧道、运行、Webhook 和接口设置。'), ok: T('确认恢复') })
      .then(function (yes) {
        if (!yes) return;
        window.UI.toast(T('正在恢复'), '', 1500);
        fileToBase64(f).then(function (b) { return api('RestoreData', b); }).then(function (r) {
          if (!r.ok) return window.UI.toast(r.error, 'err');
          window.UI.toast(T('数据恢复完成') + ' · ' + (r.data.restoredAt || ''), 'ok');
          tick(); loadSites();
        });
      });
  }

  function wire() {
    el('logTunnel').addEventListener('change', function () { selTunnel = el('logTunnel').value; loadLogs(selTunnel); });
    el('logSearch').addEventListener('input', function () { logQuery = el('logSearch').value; renderLogs(); });
    el('logFollow').addEventListener('click', function () {
      logFollow = this.getAttribute('aria-checked') !== 'true';
      this.setAttribute('aria-checked', logFollow ? 'true' : 'false');
      if (logFollow) loadLogs(selTunnel, true);
    });
    ['listenHost', 'listenPort'].forEach(function (id) {
      el(id).addEventListener('input', syncListen);
      el(id).addEventListener('keydown', function (e) {
        if (e.key !== 'Enter' || e.isComposing) return;
        e.preventDefault();
        if (listenDirty()) ACT.applyListen();
      });
    });
    el('restoreFile').addEventListener('change', onRestoreFile);

    segLog = window.UI.Seg(el('logLevel'), function (key) { logLevel = key; renderLogs(); });
    segMcp = window.UI.Seg(el('mcpPerm'), onMcpPerm);
    segTheme = window.UI.Seg(el('th'), function (key, e) {
      var i = +key;
      if (i !== KIT.theme.i) KIT.theme.set(i, e, true);
    });
    segTheme.set(KIT.theme.i, true);
    segLang = window.UI.Seg(el('langSeg'), function (key, event) {
      if (key !== window.I18N.lang) setLang(key, event);
    });
    $$('details.fold').forEach(function (d) {
      window.UI.bindFold(d);
      d.addEventListener('toggle', function () {
        if (!d.open) return;
        if (d.querySelector('#mcpPerm') && segMcp) segMcp.up(true);
        if (d.querySelector('#th') && segTheme) segTheme.up(true);
        if (d.querySelector('#langSeg') && segLang) segLang.up(true);
      });
    });

    swMcp = window.UI.bindSwitch(el('mcpSw'), !!(mcpSet && mcpSet.enabled), onMcpToggle);
    swWh = window.UI.bindSwitch(el('whSw'), !!(whSet && whSet.enabled), onWhToggle);
    initAscii();
  }

  /* ══════════════════════════════════════════════════════════════ 启动 */
  function detectBackend() {
    return fetch('ui-api/info', { cache: 'no-store', headers: { Accept: 'application/json' } })
      .then(function (res) {
        if (!res.ok) return 'desktop';
        var ct = res.headers.get('content-type') || '';
        if (ct.indexOf('application/json') < 0) return 'desktop';
        return res.json().then(function (j) { return j && j.transport === 'web' ? 'web' : 'desktop'; });
      })
      .catch(function () { return 'desktop'; });
  }

  function boot() {
    return detectBackend().then(function (mode) {
      backend = mode;
      initEvents();
      return api('Snapshot').then(function (r) {
        if (r.ok) { applySnapshot(r.data); renderAll(); }
        else { online = 0; renderSub(); }
        // 次要数据不阻塞首屏
        api('LastLocalURL').then(function (x) { if (x.ok) { lastLocal = x.data || ''; renderSettings(); } });
        loadSites();
        KIT.every(3000, tick);
      });
    });
  }

  function onPage(p) {
    page = p;
    if (p === 2) {
      if (segLog) segLog.up(true);                      // 分段滑块量一次（隐藏时量不到）
      if (!selTunnel && tunnels.length) selTunnel = tunnels[0].id;
      if (selTunnel) loadLogs(selTunnel, true);
    }
    if (p === 3) { if (segMcp) segMcp.up(true); if (segTheme) segTheme.up(true); if (segLang) segLang.up(true); }
    if (p === 3) loadSites();
  }

  function start() {
    KIT = window.KIT;
    window.I18N.apply(document);
    document.title = T('Apace 快速隧道');
    window.UI.buildRail();
    wire();
    window.UI.go(Math.max(0, Math.min(3, +KIT.kv.get('cur', 0) || 0)), 0);
    el('app').classList.add('ready');
    boot();
  }
})();
