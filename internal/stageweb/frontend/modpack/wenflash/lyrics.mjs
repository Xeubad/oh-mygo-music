// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 furry-maimai-fork
// mods/wenflash/lyrics.mjs
// 文闪要的是「逐字」模型：每个字有自己的起止时间、关键词颜色和随机的装饰结果。
// 时间优先取 line.words 的逐字时间，没有就按行均分。

const CJK = /[\u3400-\u9fff\uf900-\ufaff]/;
const CJK_OR_WORD = /[\u3400-\u9fff\uf900-\ufaff]+|[A-Za-z][A-Za-z'’-]*/g;
const STOP_CHARS = new Set('的了是在有我和你他她它们吗呢吧啊这那都很又还也把被让给对从向于与及就才再没不太过到说看想要会能可个么什怎为以之与而但却还只把被让给'.split(''));
const STOP_WORDS = new Set(['the', 'and', 'you', 'that', 'this', 'with', 'for', 'are', 'was', 'were', 'have', 'has', 'had', 'not', 'but', 'all', 'can', 'will', 'just', 'from', 'they', 'them', 'his', 'her', 'its', 'our', 'your', 'about', 'into', 'over', 'when', 'what', 'who', 'how', 'why', 'where']);

export const clamp = (value, min, max) => (value < min ? min : value > max ? max : value);

export const hashSeed = (text) => {
    let hash = 2166136261;
    const value = String(text ?? '');
    for (let index = 0; index < value.length; index += 1) {
        hash ^= value.charCodeAt(index);
        hash = Math.imul(hash, 16777619);
    }
    return hash >>> 0;
};

export const mulberry32 = (seed) => {
    let state = seed >>> 0;
    return () => {
        state = (state + 0x6d2b79f5) >>> 0;
        let t = Math.imul(state ^ (state >>> 15), 1 | state);
        t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
        return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
};

const buildCharTimes = (line) => {
    const text = line.fullText || '';
    const times = new Array(text.length).fill(null);
    const words = Array.isArray(line.words) ? line.words : [];
    const fallbackStart = Number.isFinite(line.startTime) ? line.startTime : 0;
    const fallbackEnd = Number.isFinite(line.endTime) ? line.endTime : fallbackStart + 4;
    let cursor = 0;

    for (const word of words) {
        const wordText = typeof word.text === 'string' ? word.text : '';
        if (!wordText) continue;
        let at = text.indexOf(wordText, cursor);
        if (at < 0) at = text.indexOf(wordText);
        if (at < 0) continue;
        const length = wordText.length;
        const start = Number.isFinite(word.startTime) ? word.startTime : fallbackStart;
        const end = Number.isFinite(word.endTime) ? word.endTime : start + 0.2;
        const duration = Math.max(0.001, end - start);
        for (let index = 0; index < length; index += 1) {
            times[at + index] = {
                start: start + (duration * index) / length,
                end: start + (duration * (index + 1)) / length,
            };
        }
        cursor = at + length;
    }

    const span = Math.max(0.001, fallbackEnd - fallbackStart);
    let knownStart = fallbackStart;
    for (let index = 0; index < times.length; index += 1) {
        if (times[index]) {
            knownStart = times[index].end;
            continue;
        }
        let next = index + 1;
        while (next < times.length && !times[next]) next += 1;
        const nextStart = next < times.length ? times[next].start : fallbackEnd;
        const gap = Math.max(0.001, nextStart - knownStart);
        const remaining = next - index;
        times[index] = {
            start: knownStart + (gap * (index - (next - remaining))) / Math.max(1, remaining),
            end: knownStart + (gap * (index - (next - remaining) + 1)) / Math.max(1, remaining),
        };
    }
    void span;
    return times;
};

/** 按字素切分，返回 UTF-16 偏移，保证和 fullText 的 offset 对得上。 */
const splitGraphemes = (text) => {
    if (typeof Intl !== 'undefined' && Intl.Segmenter) {
        try {
            const segmenter = new Intl.Segmenter('zh-CN', { granularity: 'grapheme' });
            return [...segmenter.segment(text)].map((part) => ({ text: part.segment, offset: part.index }));
        } catch {
            // 继续用 Array.from。
        }
    }
    const result = [];
    let offset = 0;
    for (const char of Array.from(text)) {
        result.push({ text: char, offset });
        offset += char.length;
    }
    return result;
};

const extractAutoKeywords = (texts, accentColor) => {
    const counts = new Map();
    for (const text of texts) {
        const seen = new Set();
        for (const match of String(text).match(CJK_OR_WORD) || []) {
            if (CJK.test(match)) {
                for (let index = 0; index + 2 <= match.length; index += 1) {
                    const gram = match.slice(index, index + 2);
                    if ([...gram].every((char) => STOP_CHARS.has(char))) continue;
                    if (seen.has(gram)) continue;
                    seen.add(gram);
                    counts.set(gram, (counts.get(gram) || 0) + 1);
                }
            } else {
                const word = match.toLowerCase();
                if (word.length < 4 || STOP_WORDS.has(word)) continue;
                if (seen.has(word)) continue;
                seen.add(word);
                counts.set(word, (counts.get(word) || 0) + 1);
            }
        }
    }
    const ranked = [...counts.entries()]
        .filter(([, count]) => count >= 3)
        .sort((a, b) => b[1] - a[1] || b[0].length - a[0].length || a[0].localeCompare(b[0]))
        .slice(0, 3);
    const base = typeof accentColor === 'string' && accentColor.startsWith('#') ? accentColor : '#e6b877';
    const palette = [base, '#e6b877', '#8fd3c0', '#e59a9a'];
    return ranked.map(([word], index) => ({ word, color: palette[index % palette.length] }));
};

const tokenHitsPhrase = (tokenText, phrase) => {
    if (!tokenText || !phrase) return false;
    if (CJK.test(phrase)) return tokenText.includes(phrase) || phrase.includes(tokenText);
    return tokenText.toLowerCase().replace(/[^\w]/g, '') === phrase.toLowerCase().replace(/[^\w]/g, '');
};

/**
 * @returns {{ lines: Array<{ text: string, start: number, end: number, renderEnd: number, chars: Array<{ text: string, offset: number, start: number, end: number, keyword: boolean, color: string }> }>, keywords: Array<{ word: string, color: string }> }}
 */
export const buildCharModel = ({ folium, lines, theme, fallbackKeywords = true }) => {
    const wordColors = Array.isArray(theme?.wordColors) ? theme.wordColors : [];
    const keywords = wordColors.length === 0 && fallbackKeywords
        ? extractAutoKeywords(lines.map((line) => line.fullText || ''), theme?.accentColor)
        : [];

    const model = lines.map((line) => {
        const text = line.fullText || '';
        const charTimes = buildCharTimes(line);
        const ranges = (() => {
            try {
                return folium.lyrics.buildWordColorRanges(text, wordColors);
            } catch {
                return [];
            }
        })();
        const chars = splitGraphemes(text)
            .map((grapheme) => {
                const timing = charTimes[grapheme.offset] || { start: line.startTime || 0, end: line.endTime || 0 };
                const range = ranges.find((item) => item.startOffset < grapheme.offset + grapheme.text.length && grapheme.offset < item.endOffset);
                const matched = !range ? keywords.find((item) => tokenHitsPhrase(grapheme.text, item.word)) : null;
                const color = range?.color || matched?.color || '';
                return {
                    text: grapheme.text,
                    offset: grapheme.offset,
                    start: Number.isFinite(timing.start) ? timing.start : (line.startTime || 0),
                    end: Number.isFinite(timing.end) ? timing.end : (line.endTime || 0),
                    space: grapheme.text.trim() === '',
                    keyword: Boolean(color),
                    color,
                };
            });
        return {
            text,
            start: Number.isFinite(line.startTime) ? line.startTime : 0,
            end: Number.isFinite(line.endTime) ? line.endTime : (line.startTime || 0) + 3,
            renderEnd: Number.isFinite(line.renderHints?.renderEndTime) ? line.renderHints.renderEndTime : (line.endTime || 0),
            chars,
        };
    });

    return { lines: model, keywords };
};
