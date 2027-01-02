/* Apace · 动态 ASCII 背景
   渲染算法与八种预设改编自 XiGeMaX/OpenMailX（Apache-2.0）：
   https://github.com/XiGeMaX/OpenMailX/blob/main/web/src/asciiBackground.ts
   动画接入 frontend-kit 的统一帧循环，不创建额外 rAF。 */
(function (root) {
  'use strict';

  var PRESETS = [
    { id: 'rain' },
    { id: 'wave' },
    { id: 'orbit' },
    { id: 'terrain' },
    { id: 'aurora' },
    { id: 'vortex' },
    { id: 'pulse' },
    { id: 'starfield' }
  ];
  var FALLBACK_ACCENT = { red: 106, green: 155, blue: 255 };
  var MAX_GRID_CELLS = 4200;
  var TAU = Math.PI * 2;
  var STATIC_TIME = 18000;
  var FRAME_GAP = 68;
  var ASCII_RAMP = ' .:-=+*#%@';
  var RAIN_GLYPHS = '01<>[]{}/*+#';
  var ORBIT_HEAD_GLYPHS = '*+oO#@';
  var ORBIT_TRAIL_GLYPHS = '.:+*';

  function clamp(value, minimum, maximum) {
    return Math.min(maximum, Math.max(minimum, value));
  }

  function createRandom(seed) {
    var state = seed >>> 0;
    return function () {
      state = (Math.imul(state, 1664525) + 1013904223) >>> 0;
      return state / 4294967296;
    };
  }

  function mod(value, divisor) {
    return ((value % divisor) + divisor) % divisor;
  }

  function parseCssColor(value) {
    var functional = String(value || '').match(/rgba?\(([^)]+)\)/i);
    if (functional) {
      var channels = functional[1]
        .split(/[\s,/]+/)
        .filter(Boolean)
        .slice(0, 3)
        .map(Number);
      if (channels.length === 3 && channels.every(Number.isFinite)) {
        return {
          red: Math.round(clamp(channels[0], 0, 255)),
          green: Math.round(clamp(channels[1], 0, 255)),
          blue: Math.round(clamp(channels[2], 0, 255))
        };
      }
    }
    var srgb = String(value || '').match(/color\(srgb\s+([\d.]+)\s+([\d.]+)\s+([\d.]+)/i);
    if (srgb) {
      return {
        red: Math.round(clamp(Number(srgb[1]) * 255, 0, 255)),
        green: Math.round(clamp(Number(srgb[2]) * 255, 0, 255)),
        blue: Math.round(clamp(Number(srgb[3]) * 255, 0, 255))
      };
    }
    var hex = String(value || '').trim().match(/^#([0-9a-f]{6})$/i);
    if (hex) {
      return {
        red: Number.parseInt(hex[1].slice(0, 2), 16),
        green: Number.parseInt(hex[1].slice(2, 4), 16),
        blue: Number.parseInt(hex[1].slice(4, 6), 16)
      };
    }
    return FALLBACK_ACCENT;
  }

  function rgba(color, alpha) {
    return 'rgba(' + color.red + ', ' + color.green + ', ' + color.blue + ', ' + alpha.toFixed(3) + ')';
  }

  function Renderer() {
    this.width = 1;
    this.height = 1;
    this.columns = 1;
    this.rows = 1;
    this.cellWidth = 14;
    this.cellHeight = 18;
    this.fontSize = 13;
    this.preset = 'rain';
    this.rainOffsets = new Float32Array(0);
    this.rainSpeeds = new Float32Array(0);
    this.rainGlyphs = new Uint8Array(0);
    this.orbitParticles = [];
    this.starParticles = [];
  }

  Renderer.prototype.resize = function (width, height, preset) {
    this.width = Math.max(1, Math.round(width));
    this.height = Math.max(1, Math.round(height));
    this.preset = preset;

    var baseColumns = Math.ceil(this.width / 14);
    var baseRows = Math.ceil(this.height / 18);
    var cellScale = Math.sqrt(Math.max(1, (baseColumns * baseRows) / MAX_GRID_CELLS));
    this.cellWidth = 14 * cellScale;
    this.cellHeight = 18 * cellScale;
    this.columns = Math.max(1, Math.ceil(this.width / this.cellWidth));
    this.rows = Math.max(1, Math.ceil(this.height / this.cellHeight));
    this.fontSize = clamp(this.cellHeight * 0.72, 11, 18);

    var random;
    var index;
    if (preset === 'rain') {
      random = createRandom(0x0a51c9);
      var span = this.rows + Math.max(8, Math.round(this.rows * 0.22));
      this.rainOffsets = new Float32Array(this.columns);
      this.rainSpeeds = new Float32Array(this.columns);
      this.rainGlyphs = new Uint8Array(this.columns);
      for (index = 0; index < this.columns; index += 1) {
        this.rainOffsets[index] = random() * span;
        this.rainSpeeds[index] = 0.006 + random() * 0.01;
        this.rainGlyphs[index] = Math.floor(random() * RAIN_GLYPHS.length);
      }
    } else if (preset === 'orbit') {
      random = createRandom(0x0b17b1);
      var orbitCount = Math.round(clamp((this.columns * this.rows) / 55, 36, 120));
      this.orbitParticles = [];
      for (index = 0; index < orbitCount; index += 1) {
        this.orbitParticles.push({
          centerColumn: (0.18 + (index % 3) * 0.32 + (random() - 0.5) * 0.04) * this.columns,
          centerRow: (0.2 + random() * 0.6) * this.rows,
          radiusColumns: 2 + random() * Math.min(18, this.columns * 0.14),
          radiusRows: 1.5 + random() * Math.min(10, this.rows * 0.16),
          angle: random() * TAU,
          speed: (0.00012 + random() * 0.00025) * (random() > 0.5 ? 1 : -1),
          glyph: Math.floor(random() * ORBIT_HEAD_GLYPHS.length)
        });
      }
    } else if (preset === 'starfield') {
      random = createRandom(0x0c73a2);
      var starCount = Math.round(clamp((this.columns * this.rows) / 24, 56, 180));
      this.starParticles = [];
      for (index = 0; index < starCount; index += 1) {
        this.starParticles.push({
          angle: random() * TAU,
          depth: random(),
          speed: 0.000018 + random() * 0.000032,
          glyph: Math.floor(random() * RAIN_GLYPHS.length)
        });
      }
    }
  };

  Renderer.prototype.draw = function (context, time, accent) {
    context.clearRect(0, 0, this.width, this.height);
    context.font = '500 ' + this.fontSize + 'px ui-monospace, SFMono-Regular, Menlo, Consolas, monospace';
    context.textBaseline = 'top';
    context.globalAlpha = 1;
    if (this.preset === 'rain') this.drawRain(context, time, accent);
    else if (this.preset === 'wave') this.drawWave(context, time, accent);
    else if (this.preset === 'orbit') this.drawOrbit(context, time, accent);
    else if (this.preset === 'terrain') this.drawTerrain(context, time, accent);
    else if (this.preset === 'aurora') this.drawAurora(context, time, accent);
    else if (this.preset === 'vortex') this.drawVortex(context, time, accent);
    else if (this.preset === 'pulse') this.drawPulse(context, time, accent);
    else this.drawStarfield(context, time, accent);
  };

  Renderer.prototype.drawRain = function (context, time, accent) {
    var trail = clamp(Math.round(this.rows * 0.22), 7, 14);
    var span = this.rows + trail;
    var depth;
    var column;
    for (depth = trail - 1; depth >= 0; depth -= 1) {
      var intensity = 1 - depth / trail;
      context.fillStyle = rgba(accent, depth === 0 ? 0.68 : 0.06 + intensity * 0.4);
      for (column = 0; column < this.columns; column += 1) {
        var position = (time * this.rainSpeeds[column] + this.rainOffsets[column]) % span;
        var row = Math.floor(position) - depth;
        if (row < 0 || row >= this.rows) continue;
        var glyphIndex =
          (this.rainGlyphs[column] + row * 3 + Math.floor(time * 0.002)) % RAIN_GLYPHS.length;
        context.fillText(RAIN_GLYPHS[glyphIndex], column * this.cellWidth, row * this.cellHeight);
      }
    }
  };

  Renderer.prototype.drawWave = function (context, time, accent) {
    var phase = time * 0.00025;
    context.fillStyle = rgba(accent, 0.46);
    var row;
    var column;
    for (row = 0; row < this.rows; row += 1) {
      var y = row * 0.36;
      for (column = 0; column < this.columns; column += 1) {
        var x = column * 0.25;
        var value =
          Math.sin(x + phase * 1.6 + y * 0.18) * 0.5 +
          Math.cos(y * 0.72 - phase * 0.8 + x * 0.14) * 0.32 +
          Math.sin((x - y) * 0.38 + phase) * 0.18;
        var glyphIndex = Math.floor(clamp((value + 1) / 2, 0, 0.999) * ASCII_RAMP.length);
        if (glyphIndex === 0) continue;
        context.fillText(ASCII_RAMP[glyphIndex], column * this.cellWidth, row * this.cellHeight);
      }
    }
  };

  Renderer.prototype.drawOrbit = function (context, time, accent) {
    var drift = Math.floor(time * 0.00035);
    context.fillStyle = rgba(accent, 0.14);
    var row;
    var column;
    for (row = 0; row < this.rows; row += 1) {
      for (column = 0; column < this.columns; column += 1) {
        if ((column * 7 + row * 13 + drift) % 43 !== 0) continue;
        context.fillText('.', column * this.cellWidth, row * this.cellHeight);
      }
    }

    var trail = 6;
    var depth;
    for (depth = trail - 1; depth >= 0; depth -= 1) {
      var intensity = 1 - depth / trail;
      context.fillStyle = rgba(accent, depth === 0 ? 0.66 : 0.08 + intensity * 0.34);
      var index;
      for (index = 0; index < this.orbitParticles.length; index += 1) {
        var particle = this.orbitParticles[index];
        var angle = particle.angle + time * particle.speed - depth * 0.065;
        var wobble = Math.sin(angle * 0.7 + particle.glyph) * 1.15;
        column = Math.round(
          particle.centerColumn + Math.cos(angle) * particle.radiusColumns + wobble
        );
        row = Math.round(
          particle.centerRow +
            Math.sin(angle) * particle.radiusRows +
            Math.cos(angle * 0.5) * 0.8
        );
        if (column < 0 || column >= this.columns || row < 0 || row >= this.rows) continue;
        var glyph = depth === 0
          ? ORBIT_HEAD_GLYPHS[(particle.glyph + column) % ORBIT_HEAD_GLYPHS.length]
          : ORBIT_TRAIL_GLYPHS[(particle.glyph + depth + row) % ORBIT_TRAIL_GLYPHS.length];
        context.fillText(glyph, column * this.cellWidth, row * this.cellHeight);
      }
    }
  };

  Renderer.prototype.drawTerrain = function (context, time, accent) {
    var phase = time * 0.00022;
    context.fillStyle = rgba(accent, 0.42);
    var row;
    var column;
    for (row = 0; row < this.rows; row += 1) {
      var y = row * 0.34;
      for (column = 0; column < this.columns; column += 1) {
        var x = column * 0.28;
        var warp = Math.sin(y * 0.2 + phase * 0.8) * 1.4;
        var value =
          Math.sin(x * 0.22 + warp + phase) * 0.56 +
          Math.cos(y * 0.19 - phase * 0.6) * 0.28 +
          Math.sin((x + y) * 0.12 + phase * 0.45) * 0.16;
        var glyphIndex = Math.floor(clamp((value + 1) / 2, 0, 0.999) * ASCII_RAMP.length);
        if (glyphIndex === 0) continue;
        context.fillText(ASCII_RAMP[glyphIndex], column * this.cellWidth, row * this.cellHeight);
      }
    }
  };

  Renderer.prototype.drawAurora = function (context, time, accent) {
    var phase = time * 0.00016;
    context.fillStyle = rgba(accent, 0.44);
    var row;
    var column;
    for (row = 0; row < this.rows; row += 1) {
      var vertical = row * 0.21;
      var curtain = Math.sin(vertical + phase * 0.45) * 1.5;
      for (column = 0; column < this.columns; column += 1) {
        var horizontal = column * 0.115;
        var firstRibbon = Math.sin(horizontal + curtain + phase);
        var secondRibbon = Math.sin(
          horizontal * 0.42 - vertical * 0.68 - phase * 0.72 + curtain * 0.3
        );
        var fineRipple = Math.sin(horizontal * 1.55 + vertical * 0.24 + phase * 1.8);
        var value = firstRibbon * 0.48 + secondRibbon * 0.36 + fineRipple * 0.16;
        if (value < 0.04) continue;
        var glyphIndex = Math.floor(
          clamp((value + 0.18) / 1.18, 0, 0.999) * ASCII_RAMP.length
        );
        context.fillText(ASCII_RAMP[glyphIndex], column * this.cellWidth, row * this.cellHeight);
      }
    }
  };

  Renderer.prototype.drawVortex = function (context, time, accent) {
    var phase = time * 0.00024;
    var centerColumn = (this.columns - 1) * 0.5;
    var centerRow = (this.rows - 1) * 0.5;
    var rowScale = this.cellHeight / this.cellWidth;
    context.fillStyle = rgba(accent, 0.42);
    var row;
    var column;
    for (row = 0; row < this.rows; row += 1) {
      var dy = (row - centerRow) * rowScale;
      for (column = 0; column < this.columns; column += 1) {
        var dx = column - centerColumn;
        var radius = Math.hypot(dx, dy);
        var angle = Math.atan2(dy, dx);
        var spiral = Math.sin(angle * 3 + radius * 0.42 - phase * 2.1);
        var fold = Math.cos(angle * 2 - radius * 0.23 + phase);
        var value = spiral * 0.68 + fold * 0.32;
        if (value < 0.02) continue;
        var glyphIndex = Math.floor(
          clamp((value + 0.08) / 1.08, 0, 0.999) * ASCII_RAMP.length
        );
        context.fillText(ASCII_RAMP[glyphIndex], column * this.cellWidth, row * this.cellHeight);
      }
    }
  };

  Renderer.prototype.drawPulse = function (context, time, accent) {
    var phase = time * 0.00155;
    var centerColumn = (this.columns - 1) * 0.5;
    var centerRow = (this.rows - 1) * 0.5;
    var rowScale = this.cellHeight / this.cellWidth;
    var maximumRadius = Math.hypot(centerColumn, centerRow * rowScale);
    context.fillStyle = rgba(accent, 0.46);
    var row;
    var column;
    for (row = 0; row < this.rows; row += 1) {
      var dy = (row - centerRow) * rowScale;
      for (column = 0; column < this.columns; column += 1) {
        var dx = column - centerColumn;
        var radius = Math.hypot(dx, dy);
        var normalizedRadius = radius / Math.max(1, maximumRadius);
        var angle = Math.atan2(dy, dx);
        var wave = Math.sin(
          radius * 0.48 - phase * 2.3 + Math.sin(angle * 3 + phase) * 0.32
        );
        var value = (wave * 0.5 + 0.5) * (1 - normalizedRadius * 0.52);
        if (value < 0.2) continue;
        var glyphIndex = Math.floor(clamp(value, 0, 0.999) * ASCII_RAMP.length);
        context.fillText(ASCII_RAMP[glyphIndex], column * this.cellWidth, row * this.cellHeight);
      }
    }
  };

  Renderer.prototype.drawStarfield = function (context, time, accent) {
    var centerColumn = (this.columns - 1) * 0.5;
    var centerRow = (this.rows - 1) * 0.5;
    var columnRadius = Math.max(1, this.columns * 0.62);
    var rowRadius = Math.max(1, this.rows * 0.62);
    var index;
    for (index = 0; index < this.starParticles.length; index += 1) {
      var star = this.starParticles[index];
      var progress = (star.depth + time * star.speed) % 1;
      var perspective = progress * progress;
      var trailProgress = Math.max(0, progress - 0.028);
      var trailPerspective = trailProgress * trailProgress;
      var cosine = Math.cos(star.angle);
      var sine = Math.sin(star.angle);
      var column = centerColumn + cosine * columnRadius * perspective;
      var row = centerRow + sine * rowRadius * perspective;
      if (column < 0 || column >= this.columns || row < 0 || row >= this.rows) continue;
      var glyph =
        RAIN_GLYPHS[(star.glyph + Math.floor(progress * 5)) % RAIN_GLYPHS.length];
      context.fillStyle = rgba(accent, 0.12 + perspective * 0.58);
      context.fillText(glyph, Math.round(column) * this.cellWidth, Math.round(row) * this.cellHeight);

      var trailColumn = centerColumn + cosine * columnRadius * trailPerspective;
      var trailRow = centerRow + sine * rowRadius * trailPerspective;
      if (
        trailProgress > 0 &&
        trailColumn >= 0 &&
        trailColumn < this.columns &&
        trailRow >= 0 &&
        trailRow < this.rows
      ) {
        context.fillStyle = rgba(accent, 0.05 + perspective * 0.2);
        context.fillText(
          '.',
          Math.round(trailColumn) * this.cellWidth,
          Math.round(trailRow) * this.cellHeight
        );
      }
    }
  };

  var surfaces = [];
  var hooksInstalled = false;
  var lastFrame = 0;

  function installHooks() {
    if (hooksInstalled || !root.KIT) return;
    hooksInstalled = true;
    root.KIT.scene(function () {
      if (root.KIT.calm) return;
      var now = root.performance && root.performance.now ? root.performance.now() : Date.now();
      if (now - lastFrame < FRAME_GAP) return;
      lastFrame = now;
      for (var index = 0; index < surfaces.length; index += 1) surfaces[index].tick(now);
    });
    root.KIT.onTheme.push(function () {
      for (var index = 0; index < surfaces.length; index += 1) surfaces[index].refresh();
    });
    root.KIT.onQ.push(function () {
      for (var index = 0; index < surfaces.length; index += 1) surfaces[index].refresh();
    });
  }

  function mount(canvas, initialPreset, options) {
    options = options || {};
    if (!canvas || typeof canvas.getContext !== 'function') {
      return { setPreset: function () { }, refresh: function () { }, destroy: function () { } };
    }
    installHooks();

    var surface = {
      canvas: canvas,
      context: canvas.getContext('2d', { alpha: true }),
      renderer: new Renderer(),
      activePreset: initialPreset || '',
      accent: FALLBACK_ACCENT,
      width: 0,
      height: 0,
      visible: !options.lazy
    };
    var resizeObserver = null;
    var intersectionObserver = null;

    surface.refreshAccent = function () {
      if (!root.getComputedStyle) return;
      surface.accent = parseCssColor(root.getComputedStyle(canvas).color);
    };

    surface.draw = function (time) {
      if (!surface.context || !surface.activePreset || surface.width < 1 || surface.height < 1) return;
      surface.renderer.draw(surface.context, time, surface.accent);
    };

    surface.refresh = function () {
      if (!canvas.isConnected) return;
      if (!surface.activePreset) {
        if (surface.context) {
          surface.context.clearRect(0, 0, surface.width || canvas.width, surface.height || canvas.height);
        }
        return;
      }
      var width = Math.max(0, Math.round(canvas.clientWidth));
      var height = Math.max(0, Math.round(canvas.clientHeight));
      if (width < 1 || height < 1) return;
      if (canvas.width !== width || canvas.height !== height) {
        canvas.width = width;
        canvas.height = height;
      }
      if (
        surface.width !== width ||
        surface.height !== height ||
        surface.renderer.preset !== surface.activePreset
      ) {
        surface.width = width;
        surface.height = height;
        surface.renderer.resize(width, height, surface.activePreset);
      }
      surface.refreshAccent();
      var now = root.performance && root.performance.now ? root.performance.now() : Date.now();
      surface.draw(root.KIT && root.KIT.calm ? STATIC_TIME : now);
    };

    surface.tick = function (now) {
      if (!surface.visible || !canvas.isConnected || !surface.activePreset || !canvas.width) return;
      surface.draw(now);
    };

    surface.setPreset = function (preset) {
      surface.activePreset = preset || '';
      surface.refresh();
    };

    surface.destroy = function () {
      if (resizeObserver) resizeObserver.disconnect();
      if (intersectionObserver) intersectionObserver.disconnect();
      var index = surfaces.indexOf(surface);
      if (index >= 0) surfaces.splice(index, 1);
    };

    if (root.ResizeObserver) {
      resizeObserver = new root.ResizeObserver(function () { surface.refresh(); });
      resizeObserver.observe(canvas);
    } else {
      root.addEventListener('resize', surface.refresh);
    }
    if (options.lazy && root.IntersectionObserver) {
      surface.visible = false;
      intersectionObserver = new root.IntersectionObserver(
        function (entries) {
          surface.visible = !!(entries[0] && entries[0].isIntersecting);
          if (surface.visible) surface.refresh();
        },
        { rootMargin: '120px' }
      );
      intersectionObserver.observe(canvas);
    }

    surfaces.push(surface);
    surface.refresh();
    return surface;
  }

  function isPreset(value) {
    for (var index = 0; index < PRESETS.length; index += 1) {
      if (PRESETS[index].id === value) return true;
    }
    return false;
  }

  root.ASCII = {
    presets: PRESETS,
    isPreset: isPreset,
    parseCssColor: parseCssColor,
    mount: mount
  };
})(window);
