// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 furry-maimai-fork
// mods/zichao/stage.mjs
// 字潮：从 Muci 的 BundledSkins/zichao/scripts/layout.js 取排版引擎，
// 在 Folia 里重写渲染层（Muci 的 scene@2 场景运行时无法直接搬）。

import { layoutLine } from './layout.mjs';

const FONT_WEIGHT = 900;
const clamp = (value, min, max) => Math.min(max, Math.max(min, value));
const easeOut = (t) => 1 - Math.pow(1 - clamp(t, 0, 1), 3);

const measureCanvas = document.createElement('canvas');
const measureCtx = measureCanvas.getContext('2d');
const segmenter = typeof Intl !== 'undefined' && Intl.Segmenter
    ? new Intl.Segmenter(undefined, { granularity: 'word' })
    : null;

const host = {
    measureText(text, size, weight, font) {
        const w = weight === 'heavy' ? 900 : (weight === 'medium' ? 500 : 300);
        measureCtx.font = `${w} ${size}px ${font || 'sans-serif'}`;
        return measureCtx.measureText(String(text)).width;
    },
    lineHeight(font, weight, size) {
        return size * 1.08;
    },
    wordStarts(text) {
        const value = String(text || '');
        if (segmenter) {
            const starts = [];
            for (const part of segmenter.segment(value)) {
                if (part.segment && /\S/.test(part.segment)) starts.push(part.index);
            }
            if (starts.length) return starts;
        }
        const starts = [];
        for (let i = 0; i < value.length; i += 1) {
            if (/\S/.test(value[i])) starts.push(i);
        }
        return starts;
    },
};
globalThis.host = host;

const lineWords = (line) => {
    const text = String(line.fullText || line.text || '');
    const start = Number.isFinite(line.startTime) ? line.startTime : (Number(line.t) || 0);
    const end = Number.isFinite(line.endTime) ? line.endTime : start + Math.max(0.6, Number(line.dur) || 3);
    const words = Array.isArray(line.words) && line.words.length
        ? line.words.map((word, index) => {
            const ws = Number.isFinite(word.startTime) ? word.startTime : (Number(word.start) || start);
            const we = Number.isFinite(word.endTime) ? word.endTime : (Number(word.end) || ws + 0.2);
            return { text: String(word.text || ''), start: ws, end: Math.max(ws + 0.05, we) };
        }).filter((word) => word.text)
        : Array.from(text).map((char, index) => {
            const span = Math.max(0.05, (end - start) / Math.max(1, text.length));
            return { text: char, start: start + index * span, end: start + (index + 1) * span };
        });
    return { text, start, end, words };
};

const themeColors = (theme) => ({
    accent: theme.accentColor || theme.primaryColor || '#9fc6ff',
    secondary: theme.secondaryColor || theme.accentColor || '#ff9fcf',
});

export const mountZichao = (container, ctx, folium) => {
    const root = document.createElement('div');
    root.className = 'zc-root';
    root.innerHTML = `
        <div class="zc-bg"></div>
        <div class="zc-blob zc-blob-a"></div>
        <div class="zc-blob zc-blob-b"></div>
        <div class="zc-particles"></div>
        <canvas class="zc-comets"></canvas>
        <div class="zc-ghost zc-ghost-a"></div>
        <div class="zc-ghost zc-ghost-b"></div>
        <div class="zc-stage"></div>
        <div class="zc-caption"></div>
        <div class="zc-grain"></div>
        <div class="zc-bar zc-bar-top"></div>
        <div class="zc-bar zc-bar-bottom"></div>
    `;
    container.appendChild(root);

    const style = document.createElement('style');
    style.textContent = `
    .zc-root { position:absolute; inset:0; overflow:hidden; background:#05070d; font-family: inherit; }
.zc-root.zc-no-bg { background: transparent; }
.zc-no-bg .zc-bg, .zc-no-bg .zc-blob, .zc-no-bg .zc-particles, .zc-no-bg .zc-comets,
.zc-no-bg .zc-ghost, .zc-no-bg .zc-grain { display: none !important; }
    .zc-bg { position:absolute; inset:0; background:
        radial-gradient(ellipse 80% 60% at 20% 20%, color-mix(in srgb, var(--zc-accent) 20%, transparent), transparent 65%),
        radial-gradient(ellipse 75% 65% at 82% 78%, color-mix(in srgb, var(--zc-secondary) 18%, transparent), transparent 65%),
        linear-gradient(160deg, #05070d 0%, #0b1020 55%, #05070d 100%); }
    .zc-blob { position:absolute; border-radius:50%; filter: blur(70px); opacity:.22; pointer-events:none; }
    .zc-blob-a { width:55vmax; height:55vmax; left:-18vmax; top:-20vmax; background: var(--zc-accent); }
    .zc-blob-b { width:50vmax; height:50vmax; right:-16vmax; bottom:-18vmax; background: var(--zc-secondary); }
    .zc-particles { position:absolute; inset:0; pointer-events:none; opacity:.7;
        background-image: radial-gradient(circle, rgba(255,255,255,.5) 0 1px, transparent 1.4px),
                          radial-gradient(circle, rgba(255,255,255,.28) 0 1px, transparent 1.5px);
        background-size: 160px 160px, 230px 230px; background-position: 0 0, 60px 90px;
        animation: zc-drift 26s linear infinite; }
    .zc-grain { position:absolute; inset:0; pointer-events:none; opacity:.06; mix-blend-mode:soft-light;
        background-image: repeating-radial-gradient(circle at 30% 20%, #fff 0 1px, transparent 1px 3px); }
    .zc-stage { position:absolute; inset:0; }
.zc-comets { position:absolute; inset:0; width:100%; height:100%; pointer-events:none; mix-blend-mode:screen; opacity:.7; }
.zc-ghost { position:absolute; left:-6%; right:-6%; font-weight:900; font-size:13vw; line-height:1; white-space:nowrap; overflow:hidden; color:#fff; opacity:.05; filter:blur(9px); pointer-events:none; }
.zc-ghost-a { top:8%; text-align:left; }
.zc-ghost-b { bottom:6%; text-align:right; }
.zc-caption { position:absolute; left:8%; right:8%; bottom:13%; text-align:center; font-weight:500; font-size:clamp(15px, 1.7vw, 26px); letter-spacing:.08em; color:rgba(255,255,255,.72); text-shadow:0 2px 18px rgba(0,0,0,.65); transition:opacity .5s ease; pointer-events:none; }
    .zc-word { position:absolute; left:0; top:0; white-space:pre; font-weight:900; color:#fff;
        line-height:1; transform-origin:50% 50%; will-change:transform,opacity; text-shadow:0 0 24px rgba(255,255,255,.25); }
    .zc-word.zc-v { writing-mode:vertical-rl; text-orientation:upright; }
    .zc-bar { position:absolute; left:0; right:0; height:0; background:#000; transition:height .55s ease; pointer-events:none; }
    .zc-bar-top { top:0; } .zc-bar-bottom { bottom:0; }
    @keyframes zc-drift { from { background-position:0 0,60px 90px; } to { background-position:160px 160px, -170px -140px; } }
    .zc-heat .zc-blob { animation: zc-heat 9s ease-in-out infinite alternate; }
    @keyframes zc-heat { from { transform: translate3d(-1%, 0, 0) scale(1.02); } to { transform: translate3d(1.5%, 1%, 0) scale(calc(1.04 + var(--zc-heat-amount, 0) * 0.08)); } }
    `;
    root.appendChild(style);

    const bg = root.querySelector('.zc-bg');
    const stage = root.querySelector('.zc-stage');
    const cometCanvas = root.querySelector('.zc-comets');
    const bgLayer = root.querySelector('.zc-bg');
    const blobs = [...root.querySelectorAll('.zc-blob')];
    const cometCtx = cometCanvas.getContext('2d');
    const ghostA = root.querySelector('.zc-ghost-a');
    const ghostB = root.querySelector('.zc-ghost-b');
    const caption = root.querySelector('.zc-caption');
    const barTop = root.querySelector('.zc-bar-top');
    const barBottom = root.querySelector('.zc-bar-bottom');

    let items = [];
    let lineIndex = -1;
    let lineStart = 0;
    let lineEnd = 0;
    let layout = null;
    let width = 0;
    let height = 0;
    let lastTime = 0;
    let lastPaint = 0;
    let paintInterval = 0;
    let disposed = false;

    const applyTheme = () => {
        const theme = ctx.getTheme();
        const colors = themeColors(theme);
        root.style.setProperty('--zc-accent', colors.accent);
        root.style.setProperty('--zc-secondary', colors.secondary);
        root.style.fontFamily = folium.theme.resolveFontStack(theme);
    };
    applyTheme();

    const applySettings = () => {
        const settings = ctx.getSettings();
        const scale = Number(settings.fontScale);
        root.style.setProperty('--zc-font-scale', String(Number.isFinite(scale) ? scale : 1));
        root.classList.toggle('zc-no-bg', settings.background !== true);
        const bars = settings.cinema === true ? Math.max(0, Math.min(18, Number(settings.cinemaBars) || 10)) : 0;
        barTop.style.height = bars + 'vh';
        barBottom.style.height = bars + 'vh';
        const cinemaStyle = String(settings.cinemaStyle || 'classic');
        const fps = settings.cinema !== true ? 0
            : (cinemaStyle === 'detached' ? 6 : (cinemaStyle === 'linger' ? 15 : (cinemaStyle === 'classic' ? 24 : 0)));
        paintInterval = fps > 0 ? 1000 / fps : 0;
        const blur = settings.cinema !== true ? 0
            : (cinemaStyle === 'detached' ? 2.4 : (cinemaStyle === 'linger' ? 1.2 : (cinemaStyle === 'classic' ? 0.5 : 0)));
        stage.style.filter = blur > 0 ? `blur(${blur}px)` : '';
        caption.style.display = settings.translation === false ? 'none' : '';
        const heat = clamp(Number(settings.heat) || 0, 0, 1);
        root.classList.toggle('zc-heat', heat > 0);
        root.style.setProperty('--zc-heat-amount', String(heat));
    };

    const resizeComets = () => {
        const dpr = Math.min(2, window.devicePixelRatio || 1);
        cometCanvas.width = Math.max(1, Math.round(width * dpr));
        cometCanvas.height = Math.max(1, Math.round(height * dpr));
        cometCtx.setTransform(dpr, 0, 0, dpr, 0, 0);
    };

    const drawOrnaments = (t, count) => {
        cometCtx.clearRect(0, 0, width, height);
        if (count <= 0) return;
        const total = Math.round(5 + count * 7);
        for (let i = 0; i < total; i += 1) {
            const speed = 14 + (i % 5) * 9;
            const x = ((i * 197 + t * speed) % (width + 260)) - 130;
            const y = ((i * 131 + Math.sin(t * 0.2 + i) * 30) % (height + 160)) - 80;
            const size = 1 + (i % 4) * 0.7;
            const alpha = 0.14 + (i % 3) * 0.08;
            if (i % 4 === 0) {
                cometCtx.globalAlpha = alpha * 1.8;
                cometCtx.strokeStyle = i % 8 === 0 ? 'var(--zc-accent)' : 'rgba(255,255,255,.8)';
                cometCtx.lineWidth = 1;
                cometCtx.beginPath();
                cometCtx.moveTo(x, y);
                cometCtx.lineTo(x - size * 30, y + size * 8);
                cometCtx.stroke();
            } else {
                cometCtx.globalAlpha = alpha;
                cometCtx.fillStyle = 'rgba(255,255,255,.9)';
                cometCtx.beginPath();
                cometCtx.arc(x, y, size, 0, Math.PI * 2);
                cometCtx.fill();
            }
        }
        cometCtx.globalAlpha = 1;
    };

    const rebuild = () => {
        const rect = root.getBoundingClientRect();
        width = Math.max(2, rect.width);
        height = Math.max(2, rect.height);
        resizeComets();
        if (lineIndex < 0) return;
        const line = (ctx.lines || [])[lineIndex];
        if (!line) return;
        const data = lineWords(line);
        const fontStack = getComputedStyle(root).fontFamily || 'sans-serif';
        layout = layoutLine(data.words, {
            seed: lineIndex,
            width: width * 0.78,
            height: height * 0.62,
            font: [fontStack, fontStack],
            weight: 'heavy',
            energy: 0.9,
            complexity: clamp(Number(ctx.getSettings().complexity) || 1, 0, 1),
        });
        const lines = ctx.lines || [];
        const prevLine = lines[lineIndex - 1];
        const nextLine = lines[lineIndex + 1];
        ghostA.textContent = String(prevLine?.fullText || prevLine?.text || '').slice(0, 36);
        ghostB.textContent = String(nextLine?.fullText || nextLine?.text || '').slice(0, 36);
        const trans = String(line.translation || '');
        caption.textContent = trans;
        caption.style.opacity = trans ? '1' : '0';
        stage.innerHTML = '';
        const wordColors = Array.isArray(ctx.getTheme().wordColors) ? ctx.getTheme().wordColors : [];
        const colorRangesOf = (text) => {
            if (!wordColors.length) return [];
            try {
                return folium.lyrics.buildWordColorRanges(text, wordColors) || [];
            } catch {
                return [];
            }
        };
        items = (layout.items || []).map((item, index) => {
            const el = document.createElement('span');
            el.className = 'zc-word' + (item.v ? ' zc-v' : '');
            const rawText = String(item.t);
            const ranges = colorRangesOf(rawText);
            const baseColor = item.role === 2 ? 'var(--zc-accent)' : '#fff';
            if (ranges.length && !item.v) {
                for (let offset = 0; offset < rawText.length; offset += 1) {
                    const piece = document.createElement('span');
                    piece.textContent = rawText[offset];
                    const range = ranges.find((entry) => entry.startOffset <= offset && entry.endOffset > offset);
                    if (range?.color) piece.style.color = range.color;
                    el.appendChild(piece);
                }
            } else {
                el.textContent = item.v ? rawText.split('').join('\n') : rawText;
                if (ranges.length && ranges[0].color) el.style.color = ranges[0].color;
            }
            const glyphs = Math.max(1, Array.from(rawText).filter((ch) => !/\s/.test(ch)).length);
            const fontSize = item.v ? item.h / (glyphs * 1.08) : item.h / 1.02;
            el.style.fontSize = Math.max(10, fontSize) + 'px';
            el.style.color = ranges.length && (item.v || ranges[0].color)
                ? el.style.color || baseColor
                : baseColor;
            el.style.textShadow = item.role === 2
                ? '0 0 30px color-mix(in srgb, var(--zc-accent) 65%, transparent)'
                : '0 0 18px rgba(255,255,255,.2)';
            el.style.opacity = '0';
            el.dataset.x = String(item.x);
            el.dataset.y = String(item.y);
            el.dataset.r = String(item.r || 0);
            el.dataset.ex = String(item.ex || 0);
            el.dataset.ey = String(item.ey || 1);
            el.dataset.start = String(item.start || 0);
            el.dataset.end = String(item.end || 0);
            el.dataset.index = String(index);
            stage.appendChild(el);
            return { el, item };
        });
        applySettings();
    };

    const findLine = (t) => {
        const lines = ctx.lines || [];
        let active = -1;
        for (let i = 0; i < lines.length; i += 1) {
            const start = Number.isFinite(lines[i].startTime) ? lines[i].startTime : (Number(lines[i].t) || 0);
            if (t >= start - 0.05) active = i;
            else break;
        }
        return active;
    };

    const frame = () => {
        if (disposed) return;
        const t = ctx.lyricTime.get();
        const index = findLine(t);
        if (index !== lineIndex) {
            lineIndex = index;
            if (index >= 0) {
                const line = ctx.lines[index];
                lineStart = Number.isFinite(line.startTime) ? line.startTime : (Number(line.t) || 0);
                lineEnd = Number.isFinite(line.endTime) ? line.endTime : lineStart + Math.max(0.6, Number(line.dur) || 3);
                rebuild();
            } else {
                stage.innerHTML = '';
                items = [];
            }
        }
        if (!items.length) return;
        const settings = ctx.getSettings();
        const now = performance.now();
        if (paintInterval > 0 && now - lastPaint < paintInterval) return;
        lastPaint = now;
        drawOrnaments(t, Number(settings.ornaments) || 0);
        const glow = clamp(Number(settings.glow) || 0, 0, 2);
        const camera = settings.camera !== false;
        const driftX = camera ? Math.sin(t * 0.19) * 6 : 0;
        const driftY = camera ? Math.cos(t * 0.23) * 4 : 0;
        const scale = Number(settings.fontScale) || 1;
        stage.style.transform = `translate3d(${driftX}px, ${driftY}px, 0) scale(${scale})`;

        for (const entry of items) {
            const { el, item } = entry;
            const start = Number(item.start) || lineStart;
            const end = Number(item.end) || lineEnd;
            if (t < start - 0.08) { el.style.opacity = '0'; continue; }
            const entryT = easeOut((t - start) / 0.6);
            const leave = t > lineEnd ? clamp((t - lineEnd) / 0.5, 0, 1) : 0;
            const ex = Number(item.ex) || 0;
            const ey = Number(item.ey) || 1;
            const travel = (1 - entryT) * 42;
            const bob = Math.sin(t * 0.7 + Number(el.dataset.index) * 0.9) * 1.8;
            const x = Number(item.x) + ex * travel;
            const y = Number(item.y) + ey * travel + bob;
            const opacity = entryT * (1 - leave);
            el.style.opacity = opacity.toFixed(3);
            el.style.transform = `translate3d(${(width / 2 + x).toFixed(2)}px, ${(height / 2 + y).toFixed(2)}px, 0) translate(-50%, -50%) rotate(${(item.r || 0).toFixed(2)}deg)`;
            const active = t >= start && t <= end;
            el.style.filter = active && glow > 0
                ? `brightness(${(1 + glow * 0.35).toFixed(2)})`
                : '';
        }
    };

    ctx.onResize(() => {
        rebuild();
    });
    ctx.onFrame(frame);
    ctx.onChange(() => {
        applyTheme();
        applySettings();
        rebuild();
    });
    applySettings();

    return () => {
        disposed = true;
        root.remove();
        items = [];
    };
};
