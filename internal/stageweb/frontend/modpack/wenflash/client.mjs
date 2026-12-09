// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 furry-maimai-fork
// mods/wenflash/client.mjs
// Folium 歌词动画「文闪」：链式排版 + 逐字入场闪烁 + 纯色块 / 镂空 / 关键词辉光。
// 结构分四层：
//   1. 背景压暗（可选）与颗粒、暗角、电影黑边；
//   2. 链式舞台：每句按上一句末字的位置接着排，镜头跟着正在唱的字走；
//   3. 每个字三层（色块 / 字 / 镂空描边），闪烁、色块、镂空都只改这三层的显示；
//   4. 当前句的版面标记：四角括号、进度刻度、扫描线。
//
// 契约要点：ctx.lines 在挂载内不变，排版只在换歌 / 换尺寸 / 改排版设置时重算；
// 歌词时间从 lyricTime.get() 每帧读取；onChange 处理暂停、主题、设置这些时钟不走时的变化。

import { buildCharModel, clamp, hashSeed, mulberry32 } from './lyrics.mjs';

const DEFAULTS = {
    layout: 'horizontal',
    sizeScale: 1,
    textColor: '#fff9f2',
    keywordColoring: true,
    keywordScale: 1.06,
    keywordFlow: true,
    autoKeywords: true,
    flash: true,
    flashCount: 1,
    flashWindow: 0.18,
    flashDim: 0.4,
    solidChance: 26,
    blockColor: '#ff5c8a',
    outlineChance: 18,
    outlineWidth: 0.028,
    glow: 0.8,
    glowChance: 20,
    cameraFollow: true,
    impact: 1,
    stageMarks: true,
    exitSeconds: 2.6,
    grain: 0,
    letterbox: 0,
    scrim: 0.2,
};

const SETTINGS = [
    {
        key: 'layout', type: 'select', defaultValue: DEFAULTS.layout,
        options: [
            { value: 'horizontal', label: { 'zh-CN': '横排', en: 'Horizontal' } },
            { value: 'vertical', label: { 'zh-CN': '竖排', en: 'Vertical' } },
        ],
        label: { 'zh-CN': '排版', en: 'Arrangement' }, group: { 'zh-CN': '排版', en: 'Layout' },
    },
    {
        key: 'sizeScale', type: 'number', min: 0.55, max: 1.9, step: 0.01, defaultValue: DEFAULTS.sizeScale,
        label: { 'zh-CN': '字号', en: 'Size' }, group: { 'zh-CN': '排版', en: 'Layout' },
    },
    {
        key: 'textColor', type: 'color', defaultValue: DEFAULTS.textColor,
        label: { 'zh-CN': '文字颜色', en: 'Text color' }, group: { 'zh-CN': '排版', en: 'Layout' },
    },
    {
        key: 'keywordColoring', type: 'boolean', defaultValue: DEFAULTS.keywordColoring,
        label: { 'zh-CN': '关键词着色', en: 'Keyword coloring' },
        description: { 'zh-CN': '跟着「关键词配色」给重点词上色、加辉光。', en: 'Tint keyword words with the theme keyword colors and glow them.' },
        group: { 'zh-CN': '关键词', en: 'Keywords' },
    },
    {
        key: 'keywordScale', type: 'number', min: 1, max: 1.35, step: 0.01, defaultValue: DEFAULTS.keywordScale,
        label: { 'zh-CN': '关键词字号', en: 'Keyword size' }, group: { 'zh-CN': '关键词', en: 'Keywords' },
    },
    {
        key: 'keywordFlow', type: 'boolean', defaultValue: DEFAULTS.keywordFlow,
        label: { 'zh-CN': '关键词流光', en: 'Keyword flow' }, group: { 'zh-CN': '关键词', en: 'Keywords' },
    },
    {
        key: 'autoKeywords', type: 'boolean', defaultValue: DEFAULTS.autoKeywords,
        label: { 'zh-CN': '自动挑关键词', en: 'Auto keywords' },
        description: { 'zh-CN': '没有配置关键词配色时，从整首歌词里挑反复出现的词上色。', en: 'When no keyword colors are configured, pick repeated words from the song and color them.' },
        group: { 'zh-CN': '关键词', en: 'Keywords' },
    },
    {
        key: 'flash', type: 'boolean', defaultValue: DEFAULTS.flash,
        label: { 'zh-CN': '入场闪烁', en: 'Entry flash' }, group: { 'zh-CN': '闪烁', en: 'Flash' },
    },
    {
        key: 'flashCount', type: 'number', min: 1, max: 4, step: 1, defaultValue: DEFAULTS.flashCount,
        label: { 'zh-CN': '闪烁次数', en: 'Flash count' }, group: { 'zh-CN': '闪烁', en: 'Flash' },
    },
    {
        key: 'flashWindow', type: 'number', min: 0.1, max: 1.2, step: 0.01, defaultValue: DEFAULTS.flashWindow,
        label: { 'zh-CN': '闪烁时长', en: 'Flash window' }, group: { 'zh-CN': '闪烁', en: 'Flash' },
    },
    {
        key: 'flashDim', type: 'number', min: 0, max: 1, step: 0.01, defaultValue: DEFAULTS.flashDim,
        label: { 'zh-CN': '暗拍亮度', en: 'Dark beat level' }, group: { 'zh-CN': '闪烁', en: 'Flash' },
    },
    {
        key: 'solidChance', type: 'number', min: 0, max: 100, step: 1, defaultValue: DEFAULTS.solidChance,
        label: { 'zh-CN': '纯色块概率', en: 'Solid block chance' }, group: { 'zh-CN': '闪烁', en: 'Flash' },
    },
    {
        key: 'blockColor', type: 'color', defaultValue: DEFAULTS.blockColor,
        label: { 'zh-CN': '色块颜色', en: 'Block color' },
        description: { 'zh-CN': '普通字用这个颜色；关键词用关键词自己的颜色。', en: 'Used for plain glyphs; keywords use their own color.' },
        group: { 'zh-CN': '闪烁', en: 'Flash' },
    },
    {
        key: 'outlineChance', type: 'number', min: 0, max: 100, step: 1, defaultValue: DEFAULTS.outlineChance,
        label: { 'zh-CN': '镂空概率', en: 'Outline chance' }, group: { 'zh-CN': '闪烁', en: 'Flash' },
    },
    {
        key: 'outlineWidth', type: 'number', min: 0.008, max: 0.08, step: 0.002, defaultValue: DEFAULTS.outlineWidth,
        label: { 'zh-CN': '描边粗细', en: 'Outline width' }, group: { 'zh-CN': '闪烁', en: 'Flash' },
    },
    {
        key: 'glow', type: 'number', min: 0, max: 2, step: 0.05, defaultValue: DEFAULTS.glow,
        label: { 'zh-CN': '辉光', en: 'Glow' }, group: { 'zh-CN': '闪烁', en: 'Flash' },
    },
    {
        key: 'glowChance', type: 'number', min: 0, max: 100, step: 1, defaultValue: DEFAULTS.glowChance,
        label: { 'zh-CN': '普通字辉光概率', en: 'Plain glow chance' },
        description: { 'zh-CN': '关键词始终有辉光。', en: 'Keywords always glow.' },
        group: { 'zh-CN': '闪烁', en: 'Flash' },
    },
    {
        key: 'cameraFollow', type: 'boolean', defaultValue: DEFAULTS.cameraFollow,
        label: { 'zh-CN': '镜头跟随', en: 'Camera follow' }, group: { 'zh-CN': '镜头', en: 'Camera' },
    },
    {
        key: 'impact', type: 'number', min: 0, max: 2, step: 0.05, defaultValue: DEFAULTS.impact,
        label: { 'zh-CN': '换句撞击', en: 'Line impact' }, group: { 'zh-CN': '镜头', en: 'Camera' },
    },
    {
        key: 'stageMarks', type: 'boolean', defaultValue: DEFAULTS.stageMarks,
        label: { 'zh-CN': '句边标记', en: 'Stage marks' }, group: { 'zh-CN': '画面', en: 'Stage' },
    },
    {
        key: 'exitSeconds', type: 'number', min: 0, max: 5, step: 0.1, defaultValue: DEFAULTS.exitSeconds,
        label: { 'zh-CN': '上一句退场时长', en: 'Line exit time' }, group: { 'zh-CN': '画面', en: 'Stage' },
    },
    {
        key: 'scrim', type: 'number', min: 0, max: 0.8, step: 0.01, defaultValue: DEFAULTS.scrim,
        label: { 'zh-CN': '背景压暗', en: 'Backdrop scrim' }, group: { 'zh-CN': '画面', en: 'Stage' },
    },
    {
        key: 'grain', type: 'number', min: 0, max: 0.2, step: 0.005, defaultValue: DEFAULTS.grain,
        label: { 'zh-CN': '颗粒', en: 'Grain' }, group: { 'zh-CN': '画面', en: 'Stage' },
    },
    {
        key: 'letterbox', type: 'number', min: 0, max: 20, step: 1, defaultValue: DEFAULTS.letterbox,
        label: { 'zh-CN': '电影黑边', en: 'Letterbox' }, group: { 'zh-CN': '画面', en: 'Stage' },
    },
];

const STYLE = `
.wf-root { position: absolute; inset: 0; overflow: hidden; --wf-ink: #fff9f2; }
.wf-scrim { position: absolute; inset: 0; pointer-events: none; transition: opacity .4s ease; }
.wf-vignette { position: absolute; inset: 0; pointer-events: none; background: radial-gradient(ellipse at center, rgba(0,0,0,0) 52%, rgba(0,0,0,.38) 100%); }
.wf-grain { position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none; }
.wf-stage { position: absolute; left: 0; top: 0; transform-origin: 0 0; will-change: transform; }
.wf-line { position: absolute; left: 0; top: 0; transform-origin: 0 0; }
.wf-row { display: flex; align-items: flex-start; }
.wf-char {
  position: relative; display: block; flex: none; line-height: 1;
  font-weight: 900; letter-spacing: 0; transform-origin: 50% 55%;
}
.wf-glyph { position: relative; z-index: 2; display: block; text-align: center; line-height: 1; text-shadow: 0 2px 20px rgba(0,0,0,.38); }
.wf-block {
  position: absolute; z-index: 0; left: -0.07em; right: -0.07em; top: 0.07em; bottom: 0.03em;
  opacity: 0; border-radius: 1px;
}
.wf-outline {
  position: absolute; z-index: 3; left: 0; right: 0; top: 0; bottom: 0;
  display: block; text-align: center; line-height: 1;
  color: transparent; opacity: 0; -webkit-text-fill-color: transparent;
  -webkit-text-stroke-color: currentColor;
}
.wf-key {
  background-image: linear-gradient(100deg, var(--wf-a) 0%, var(--wf-b) 42%, var(--wf-c) 72%, var(--wf-a) 100%);
  background-size: 260% 100%;
  -webkit-background-clip: text; background-clip: text;
  -webkit-text-fill-color: transparent;
  animation: wf-flow var(--wf-flow-duration, 6s) linear infinite;
}
@keyframes wf-flow { from { background-position: 0% 50%; } to { background-position: 200% 50%; } }
.wf-marks { position: absolute; left: 0; top: 0; pointer-events: none; color: var(--wf-ink); }
.wf-marks-corner { position: absolute; width: 0.9em; height: 0.9em; border: 0 solid currentColor; opacity: .34; }
.wf-marks-corner.tl { left: -0.55em; top: -0.55em; border-left-width: 2px; border-top-width: 2px; }
.wf-marks-corner.tr { right: -0.55em; top: -0.55em; border-right-width: 2px; border-top-width: 2px; }
.wf-marks-corner.bl { left: -0.55em; bottom: -0.55em; border-left-width: 2px; border-bottom-width: 2px; }
.wf-marks-corner.br { right: -0.55em; bottom: -0.55em; border-right-width: 2px; border-bottom-width: 2px; }
.wf-marks-ticks {
  position: absolute; left: 0; right: 0; bottom: -0.75em; height: 0.38em; opacity: .2;
  background-image: repeating-linear-gradient(90deg, currentColor 0 1px, transparent 1px 0.42em);
}
.wf-marks-progress { position: absolute; left: 0; bottom: -0.75em; height: 0.38em; background: currentColor; opacity: .4; }
.wf-marks-scan { position: absolute; top: -0.35em; bottom: -0.35em; width: 2px; background: currentColor; opacity: .4; box-shadow: 0 0 10px currentColor; }
.wf-letterbox { position: absolute; left: 0; right: 0; height: 0; background: #05070a; pointer-events: none; }
.wf-letterbox.top { top: 0; }
.wf-letterbox.bottom { bottom: 0; }
`;

const hexChannels = (hex) => {
    const value = typeof hex === 'string' && /^#[0-9a-f]{6}$/i.test(hex) ? hex.slice(1) : 'ffffff';
    return [parseInt(value.slice(0, 2), 16), parseInt(value.slice(2, 4), 16), parseInt(value.slice(4, 6), 16)];
};
const rgba = (hex, alpha) => {
    const [r, g, b] = hexChannels(hex);
    return `rgba(${r},${g},${b},${clamp(alpha, 0, 1).toFixed(3)})`;
};
const damp = (current, target, lambda, dt) => current + (target - current) * (1 - Math.exp(-lambda * dt));
const easeOutCubic = (t) => 1 - Math.pow(1 - clamp(t, 0, 1), 3);

const createNoiseSprite = () => {
    const size = 180;
    const canvas = document.createElement('canvas');
    canvas.width = size;
    canvas.height = size;
    const ctx = canvas.getContext('2d');
    const image = ctx.createImageData(size, size);
    const random = mulberry32(0x1234567);
    for (let index = 0; index < image.data.length; index += 4) {
        const value = 118 + Math.floor(random() * 128);
        image.data[index] = value;
        image.data[index + 1] = value;
        image.data[index + 2] = value;
        image.data[index + 3] = 255;
    }
    ctx.putImageData(image, 0, 0);
    return canvas;
};

const mountWenflash = (folium, container, ctx) => {
    const settingsOf = () => ({ ...DEFAULTS, ...(ctx.getSettings() || {}) });

    const root = document.createElement('div');
    root.className = 'wf-root';
    const scrim = document.createElement('div');
    scrim.className = 'wf-scrim';
    const vignette = document.createElement('div');
    vignette.className = 'wf-vignette';
    const grain = document.createElement('canvas');
    grain.className = 'wf-grain';
    const stage = document.createElement('div');
    stage.className = 'wf-stage';
    stage.style.opacity = '0';
    const letterboxTop = document.createElement('div');
    letterboxTop.className = 'wf-letterbox top';
    const letterboxBottom = document.createElement('div');
    letterboxBottom.className = 'wf-letterbox bottom';
    const style = document.createElement('style');
    style.textContent = STYLE;
    root.append(style, scrim, stage, vignette, grain, letterboxTop, letterboxBottom);
    container.appendChild(root);
    scrim.style.zIndex = '0';
    stage.style.zIndex = '2';
    vignette.style.zIndex = '3';
    grain.style.zIndex = '4';
    letterboxTop.style.zIndex = '5';
    letterboxBottom.style.zIndex = '5';

    const grainCtx = grain.getContext('2d');
    const noiseSprite = createNoiseSprite();
    const noisePattern = grainCtx.createPattern(noiseSprite, 'repeat');
    const measureCanvas = document.createElement('canvas');
    const measureCtx = measureCanvas.getContext('2d');

    let width = 0;
    let height = 0;
    let dpr = 1;
    let model = { lines: [], keywords: [] };
    let sceneLines = [];
    let lineEls = new Map();
    let fontStack = 'system-ui, sans-serif';
    let fontWeight = 900;
    let theme = ctx.getTheme();
    let settings = settingsOf();
    let settingsKey = JSON.stringify(settings);
    let displayKey = '';
    let layoutKey = '';
    let camX = 0;
    let camY = 0;
    let targetX = 0;
    let targetY = 0;
    let impactX = 0;
    let impactY = 0;
    let impactVX = 0;
    let impactVY = 0;
    let activeIndex = -1;
    let lastTime = 0;
    let marksEl = null;
    let marksLine = -1;
    let clock = 0;
    let lastNow = 0;
    let disposed = false;
    let firstPaint = true;

    const readSize = () => {
        const nextWidth = Math.max(2, Math.round(root.clientWidth || container.clientWidth || 1200));
        const nextHeight = Math.max(2, Math.round(root.clientHeight || container.clientHeight || 800));
        const nextDpr = clamp(window.devicePixelRatio || 1, 1, 1.75);
        if (nextWidth === width && nextHeight === height && nextDpr === dpr) return false;
        width = nextWidth;
        height = nextHeight;
        dpr = nextDpr;
        grain.width = Math.round(width * 0.5);
        grain.height = Math.round(height * 0.5);
        return true;
    };

    const measure = (text) => {
        measureCtx.font = `${fontWeight} 100px ${fontStack}`;
        return measureCtx.measureText(text).width / 100;
    };

    const buildLayout = () => {
        for (const element of lineEls.values()) element.remove();
        lineEls.clear();
        marksEl = null;
        marksLine = -1;
        const baseFontSize = clamp(height * 0.088, 30, 118) * (settings.sizeScale || 1) * (ctx.getDisplay().lyricsFontScale || 1);
        const maxWidth = width * 0.8;
        const random = mulberry32(hashSeed(`${ctx.song?.id ?? ''}|${ctx.song?.title ?? ''}|wf-layout`));
        const vertical = settings.layout === 'vertical';
        let cursorX = 0;
        let cursorY = 0;
        sceneLines = model.lines.map((line, lineIndex) => {
            const fontSize = vertical ? baseFontSize * 1.02 : baseFontSize * (0.9 + random() * 0.24);
            const rowHeight = fontSize * 1.16;
            const rows = [];
            let currentRow = [];
            let currentWidth = 0;
            for (const char of line.chars) {
                const charWidth = char.space ? fontSize * 0.34 : Math.max(fontSize * 0.12, measure(char.text) * fontSize);
                if (vertical) {
                    rows.push({ chars: [{ ...char, width: Math.max(fontSize, charWidth) }] });
                    continue;
                }
                if (currentWidth + charWidth > maxWidth && currentRow.length > 0) {
                    rows.push({ chars: currentRow });
                    currentRow = [];
                    currentWidth = 0;
                }
                currentRow.push({ ...char, width: charWidth });
                currentWidth += charWidth;
            }
            if (currentRow.length > 0) rows.push({ chars: currentRow });
            const blockWidth = vertical ? fontSize : rows.reduce((max, row) => {
                const widthOfRow = row.chars.reduce((sum, char) => sum + char.width, 0);
                return Math.max(max, widthOfRow);
            }, fontSize);
            const blockHeight = Math.max(rowHeight, rows.length * rowHeight);

            const x = cursorX;
            const y = cursorY;
            if (vertical) {
                cursorX -= fontSize * 1.32;
            } else {
                const lastRow = rows[rows.length - 1];
                const lastRowWidth = lastRow ? lastRow.chars.reduce((sum, char) => sum + char.width, 0) : blockWidth;
                cursorX += Math.max(fontSize * 0.6, lastRowWidth - fontSize * 0.45);
                cursorY += blockHeight + fontSize * 0.2;
            }

            const lineRandom = mulberry32(hashSeed(`${ctx.song?.id ?? ''}|${lineIndex}|wf-line`));
            const decoratedRows = rows.map((row, rowIndex) => ({
                ...row,
                y: rowIndex * rowHeight,
                chars: row.chars.map((char, charIndex) => {
                    const rand = mulberry32(hashSeed(`${ctx.song?.id ?? ''}|${lineIndex}|${char.offset}|wf-char`));
                    const keyword = settings.keywordColoring && char.keyword && !char.space;
                    return {
                        ...char,
                        keyword,
                        rowIndex,
                        offsetX: row.chars.slice(0, charIndex).reduce((sum, item) => sum + item.width, 0),
                        solid: !char.space && rand() * 100 < settings.solidChance,
                        hollow: !char.space && rand() * 100 < settings.outlineChance,
                        glow: !char.space && (keyword || rand() * 100 < settings.glowChance),
                        tilt: (rand() * 2 - 1) * 1.6,
                        entryRotate: (rand() * 2 - 1) * 5.2,
                        entryDelay: rand() * 0.07,
                        entryScale: 1.32 + rand() * 0.24,
                    };
                }),
            }));
            return {
                ...line,
                fontSize,
                rowHeight,
                blockWidth,
                blockHeight,
                x,
                y,
                rotate: (lineRandom() * 2 - 1) * 1.1,
                rows: decoratedRows,
                chars: decoratedRows.flatMap((row) => row.chars),
            };
        });
        if (sceneLines.length > 0) {
            // 把整条链挪到画面中央附近，镜头第一帧不至于从很远的地方飞过来。
            const first = sceneLines[0];
            sceneLines = sceneLines.map((line) => ({ ...line, x: line.x - first.x, y: line.y - first.y }));
            camX = width * 0.5;
            camY = height * 0.5;
            targetX = camX;
            targetY = camY;
        }
    };

    const ensureLine = (index) => {
        const existing = lineEls.get(index);
        if (existing) return existing;
        const line = sceneLines[index];
        if (!line) return null;
        const lineEl = document.createElement('div');
        lineEl.className = 'wf-line';
        lineEl.style.width = `${line.blockWidth}px`;
        lineEl.style.height = `${line.blockHeight}px`;
        lineEl.style.fontSize = `${line.fontSize}px`;
        lineEl.style.transform = `translate3d(${line.x.toFixed(2)}px, ${line.y.toFixed(2)}px, 0) rotate(${line.rotate.toFixed(2)}deg)`;

        line.rows.forEach((row) => {
            const rowEl = document.createElement('div');
            rowEl.className = 'wf-row';
            rowEl.style.height = `${line.rowHeight}px`;
            row.chars.forEach((char) => {
                const charEl = document.createElement('span');
                charEl.className = 'wf-char';
                charEl.style.width = `${char.width}px`;
                charEl.style.fontSize = `${line.fontSize * (char.keyword ? settings.keywordScale : 1)}px`;
                charEl.style.opacity = '0';
                charEl.style.transform = 'translateY(10px) scale(1.35)';

                const block = document.createElement('span');
                block.className = 'wf-block';
                block.style.background = char.keyword ? (char.color || settings.blockColor) : settings.blockColor;
                block.style.opacity = '0';

                const glyph = document.createElement('span');
                glyph.className = 'wf-glyph';
                glyph.textContent = char.space ? '\u00A0' : char.text;
                if (char.keyword) {
                    const color = char.color || theme.accentColor || '#e6b877';
                    glyph.classList.add('wf-key');
                    glyph.style.setProperty('--wf-a', color);
                    glyph.style.setProperty('--wf-b', '#ffffff');
                    glyph.style.setProperty('--wf-c', color);
                    glyph.style.setProperty('--wf-flow-duration', '6s');
                    if (!settings.keywordFlow) glyph.style.animation = 'none';
                    const glow = clamp(settings.glow, 0, 2);
                    if (glow > 0) glyph.style.filter = `drop-shadow(0 0 ${(10 * glow).toFixed(1)}px ${rgba(color, 0.45 * glow)})`;
                } else {
                    glyph.style.color = settings.textColor;
                    if (char.glow) {
                        const glow = clamp(settings.glow, 0, 2);
                        if (glow > 0) glyph.style.textShadow = `0 0 ${(12 * glow).toFixed(1)}px ${rgba(settings.textColor, 0.4 * glow)}`;
                    }
                }

                const outline = document.createElement('span');
                outline.className = 'wf-outline';
                outline.textContent = char.space ? '' : char.text;
                outline.style.webkitTextStrokeWidth = `${settings.outlineWidth}em`;
                const outlineColor = char.keyword ? (char.color || settings.textColor) : settings.textColor;
                outline.style.color = outlineColor;
                outline.style.webkitTextStrokeColor = outlineColor;
                outline.style.opacity = '0';

                charEl.append(block, glyph, outline);
                rowEl.appendChild(charEl);
                char.el = charEl;
                char.blockEl = block;
                char.glyphEl = glyph;
                char.outlineEl = outline;
                char.lastKey = '';
            });
            lineEl.appendChild(rowEl);
        });
        stage.appendChild(lineEl);
        lineEls.set(index, lineEl);
        line.element = lineEl;
        return lineEl;
    };

    const dropLine = (index) => {
        const element = lineEls.get(index);
        if (!element) return;
        element.remove();
        lineEls.delete(index);
        const line = sceneLines[index];
        if (line) {
            line.element = null;
            for (const char of line.chars) {
                char.el = null;
                char.blockEl = null;
                char.glyphEl = null;
                char.outlineEl = null;
            }
        }
        if (marksLine === index) {
            marksEl = null;
            marksLine = -1;
        }
    };

    const ensureMarks = (index) => {
        if (!settings.stageMarks || settings.layout === 'vertical') return null;
        const line = sceneLines[index];
        if (!line || !line.element) return null;
        if (marksLine === index && marksEl) return marksEl;
        if (marksEl) marksEl.remove();
        const marks = document.createElement('div');
        marks.className = 'wf-marks';
        marks.style.width = `${line.blockWidth}px`;
        marks.style.height = `${line.blockHeight}px`;
        marks.style.fontSize = `${line.fontSize}px`;
        for (const corner of ['tl', 'tr', 'bl', 'br']) {
            const element = document.createElement('div');
            element.className = `wf-marks-corner ${corner}`;
            marks.appendChild(element);
        }
        const ticks = document.createElement('div');
        ticks.className = 'wf-marks-ticks';
        const progress = document.createElement('div');
        progress.className = 'wf-marks-progress';
        const scan = document.createElement('div');
        scan.className = 'wf-marks-scan';
        marks.append(ticks, progress, scan);
        line.element.appendChild(marks);
        marksEl = marks;
        marksLine = index;
        return marks;
    };

    const indexAt = (seconds) => {
        if (sceneLines.length === 0) return -1;
        let found = -1;
        for (let index = 0; index < sceneLines.length; index += 1) {
            if (sceneLines[index].start <= seconds + 0.001) found = index;
            else break;
        }
        return found;
    };

    const charAtTime = (line, seconds) => {
        let found = -1;
        for (let index = 0; index < line.chars.length; index += 1) {
            if (line.chars[index].start <= seconds) found = index;
        }
        return found;
    };

    const exitProgress = (index, seconds) => {
        const line = sceneLines[index];
        const next = sceneLines[index + 1];
        if (!line) return 1;
        const nextStart = next ? next.start : line.end;
        const exitStart = nextStart + 0.5;
        if (seconds < exitStart) return 0;
        return clamp((seconds - exitStart) / Math.max(0.001, settings.exitSeconds), 0, 1);
    };

    const render = () => {
        if (disposed) return;
        const now = performance.now();
        const dt = lastNow > 0 ? clamp((now - lastNow) / 1000, 0.001, 0.08) : 0.016;
        lastNow = now;
        clock = now * 0.001;
        const sizeChanged = readSize();
        if (sizeChanged && width > 1) {
            layoutKey = '';
            buildLayout();
            camX = targetX;
            camY = targetY;
        }
        if (width < 2 || height < 2 || sceneLines.length === 0) {
            if (sceneLines.length === 0) stage.style.opacity = '0';
            return;
        }
        stage.style.opacity = '1';

        const seconds = ctx.lyricTime.get();
        const paused = ctx.isPaused();
        const index = indexAt(seconds);
        if (index !== activeIndex) {
            if (activeIndex >= 0 && index > activeIndex && settings.impact > 0) {
                const angle = Math.random() * Math.PI * 2;
                const power = 16 * settings.impact;
                impactX = Math.cos(angle) * power;
                impactY = Math.sin(angle) * power;
            }
            activeIndex = index;
        }
        impactX = damp(impactX, 0, 6, dt);
        impactY = damp(impactY, 0, 6, dt);

        const active = activeIndex;
        if (active < 0) return;
        const activeLine = sceneLines[active];
        const charIndex = charAtTime(activeLine, seconds);
        const activeChar = charIndex >= 0 ? activeLine.chars[charIndex] : null;

        if (settings.cameraFollow) {
            const anchor = activeChar || activeLine.chars[0];
            const anchorX = activeChar ? activeChar.offsetX + activeChar.width * 0.5 : activeLine.blockWidth * 0.5;
            const anchorY = activeChar ? (activeChar.rowIndex + 0.5) * activeLine.rowHeight : activeLine.rowHeight * 0.5;
            targetX = width * 0.5 - (activeLine.x + anchorX);
            targetY = height * 0.52 - (activeLine.y + anchorY);
            camX = damp(camX, targetX, paused ? 10 : 4.2, dt);
            camY = damp(camY, targetY, paused ? 10 : 4.2, dt);
        } else {
            camX = damp(camX, width * 0.5, 6, dt);
            camY = damp(camY, height * 0.5, 6, dt);
        }
        stage.style.transform = `translate3d(${(camX + impactVX).toFixed(2)}px, ${(camY + impactVY).toFixed(2)}px, 0)`;

        // 渲染窗口：当前句 + 前两句（退场中）；更早的直接撤掉。
        const windowStart = Math.max(0, active - 2);
        const windowEnd = active;
        for (let lineIndex = windowStart; lineIndex <= windowEnd; lineIndex += 1) ensureLine(lineIndex);
        for (const lineIndex of [...lineEls.keys()]) {
            if (lineIndex < windowStart || lineIndex > windowEnd) dropLine(lineIndex);
        }

        const expression = settings.flash;
        sceneLines.forEach((line, lineIndex) => {
            if (lineIndex < windowStart || lineIndex > windowEnd) return;
            const element = line.element;
            if (!element) return;
            const exit = lineIndex === active ? 0 : exitProgress(lineIndex, seconds);
            const dissolution = exit > 0 ? (0.72 + 0.28 * Math.sin(seconds * 29 + line.start * 3)) : 1;
            const lineOpacity = lineIndex === active ? 1 : (1 - exit) * dissolution;
            element.style.opacity = clamp(lineOpacity, 0, 1).toFixed(3);
            if (exit >= 1) {
                element.style.visibility = 'hidden';
                return;
            }
            element.style.visibility = 'visible';

            for (const char of line.chars) {
                if (!char.el) continue;
                const since = seconds - char.start - char.entryDelay;
                let opacity = 0;
                let scale = 1;
                let rotate = char.tilt;
                let beat = 0;
                if (since >= 0) {
                    const entry = easeOutCubic(clamp(since / 0.44, 0, 1));
                    opacity = lineIndex === active ? entry : lineOpacity;
                    scale = 1 + (char.entryScale - 1) * (1 - entry);
                    rotate += char.entryRotate * (1 - entry);
                    if (expression && lineIndex === active && since < settings.flashWindow) {
                        const cycles = Math.max(1, Math.round(settings.flashCount));
                        const phase = ((since / Math.max(0.05, settings.flashWindow)) * cycles) % 1;
                        const dark = phase > 0.55;
                        if (dark) {
                            opacity *= settings.flashDim;
                            beat = 2;
                        } else {
                            beat = 1;
                        }
                    }
                }
                if (lineIndex !== active) {
                    opacity = Math.min(opacity, lineOpacity);
                }
                const blockVisible = Boolean(char.solid) && beat === 1 && since >= 0;
                const hollowVisible = Boolean(char.hollow) && beat === 1 && since >= 0;
                const key = `${opacity.toFixed(3)}|${scale.toFixed(3)}|${rotate.toFixed(1)}|${blockVisible}|${hollowVisible}`;
                if (key === char.lastKey) continue;
                char.lastKey = key;
                char.el.style.opacity = opacity.toFixed(3);
                char.el.style.transform = `translateY(${((1 - Math.min(1, Math.max(0, since >= 0 ? since / 0.44 : 0))) * 10).toFixed(2)}px) scale(${scale.toFixed(3)}) rotate(${rotate.toFixed(2)}deg)`;
                char.blockEl.style.opacity = blockVisible ? '0.92' : '0';
                char.glyphEl.style.opacity = hollowVisible ? '0' : '1';
                char.outlineEl.style.opacity = hollowVisible ? '0.95' : '0';
            }
        });

        // 句边标记：只画当前句。
        if (settings.stageMarks && settings.layout !== 'vertical' && activeChar) {
            const marks = ensureMarks(active);
            if (marks) {
                const progress = activeLine.chars.length > 1 ? (charIndex + 1) / activeLine.chars.length : 1;
                const progressEl = marks.querySelector('.wf-marks-progress');
                const scanEl = marks.querySelector('.wf-marks-scan');
                if (progressEl) progressEl.style.width = `${(progress * 100).toFixed(1)}%`;
                if (scanEl) {
                    scanEl.style.left = `${(activeChar.offsetX + activeChar.width * progress).toFixed(1)}px`;
                    scanEl.style.top = `${(activeChar.rowIndex * activeLine.rowHeight).toFixed(1)}px`;
                    scanEl.style.height = `${activeLine.rowHeight.toFixed(1)}px`;
                }
            }
        } else if (marksEl) {
            marksEl.remove();
            marksEl = null;
            marksLine = -1;
        }

        if (firstPaint) {
            firstPaint = false;
            stage.style.opacity = '1';
        }
        lastTime = seconds;
        void firstPaint;
        void lastTime;
    };

    const applyTheme = () => {
        theme = ctx.getTheme();
        fontStack = folium.theme.resolveFontStack(theme);
        fontWeight = Math.max(400, folium.theme.resolveFontWeight(theme, 900));
        const daylight = Boolean(theme.isDaylight);
        const ink = settings.textColor;
        root.style.setProperty('--wf-ink', ink);
        scrim.style.background = daylight
            ? `radial-gradient(ellipse 75% 65% at 50% 48%, rgba(255,255,255,0.82) 0%, rgba(255,255,255,0.42) 46%, rgba(255,255,255,0) 76%)`
            : `radial-gradient(ellipse 75% 65% at 50% 48%, rgba(4,8,14,0.82) 0%, rgba(4,8,14,0.44) 46%, rgba(4,8,14,0) 76%)`;
        scrim.style.opacity = String(clamp(settings.scrim, 0, 0.8));
        const barHeight = clamp(settings.letterbox, 0, 20) / 100 * height * 0.22;
        letterboxTop.style.height = `${barHeight.toFixed(1)}px`;
        letterboxBottom.style.height = `${barHeight.toFixed(1)}px`;
        const grainAmount = clamp(settings.grain, 0, 0.2);
        grain.style.display = grainAmount > 0 ? 'block' : 'none';
        grainCtx.clearRect(0, 0, grain.width, grain.height);
        if (grainAmount > 0) {
            grainCtx.globalAlpha = grainAmount;
            if (noisePattern) {
                grainCtx.fillStyle = noisePattern;
                grainCtx.fillRect(0, 0, grain.width, grain.height);
            }
            grainCtx.globalAlpha = 1;
        }
    };

    const rebuildModel = () => {
        model = buildCharModel({
            folium,
            lines: ctx.lines,
            theme: ctx.getTheme(),
            fallbackKeywords: settings.autoKeywords !== false,
        });
        buildLayout();
        buildLayoutKey();
    };

    const buildLayoutKey = () => {
        layoutKey = `${width}x${height}|${settings.layout}|${settings.sizeScale}|${ctx.getDisplay().lyricsFontScale}|${settings.keywordScale}|${settings.keywordColoring}|${settings.blockColor}|${settings.outlineWidth}|${settings.textColor}|${fontStack}|${fontWeight}`;
        displayKey = String(ctx.getDisplay().lyricsFontScale);
    };

    readSize();
    applyTheme();
    rebuildModel();
    if (document.fonts?.ready?.then) {
        document.fonts.ready.then(() => {
            if (disposed) return;
            rebuildModel();
        }).catch(() => {});
    }

    ctx.onResize(() => {
        if (readSize()) {
            applyTheme();
            rebuildModel();
        }
    });

    ctx.onFrame(render);

    ctx.onChange(() => {
        const next = settingsOf();
        const nextKey = JSON.stringify(next);
        const layoutSettingsChanged = next.layout !== settings.layout
            || next.sizeScale !== settings.sizeScale
            || next.textColor !== settings.textColor
            || next.keywordColoring !== settings.keywordColoring
            || next.keywordScale !== settings.keywordScale
            || next.keywordFlow !== settings.keywordFlow
            || next.autoKeywords !== settings.autoKeywords
            || next.blockColor !== settings.blockColor
            || next.outlineWidth !== settings.outlineWidth
            || next.glow !== settings.glow
            || next.glowChance !== settings.glowChance;
        const themeChanged = ctx.getTheme() !== theme;
        const fontScaleChanged = ctx.getDisplay().lyricsFontScale !== Number(displayKey);
        settings = next;
        settingsKey = nextKey;
        applyTheme();
        if (layoutSettingsChanged || themeChanged || fontScaleChanged) {
            rebuildModel();
        }
    });

    return () => {
        disposed = true;
        for (const element of lineEls.values()) element.remove();
        lineEls.clear();
        root.remove();
    };
};

export default function activate(folium) {
    folium.registries.visualizers.register({
        id: 'wenflash',
        label: { 'zh-CN': '文闪', en: 'Wenflash' },
        order: 450,
        hostLayers: { background: true, subtitles: true },
        settings: SETTINGS,
        mount: (container, ctx) => mountWenflash(folium, container, ctx),
    });
}
