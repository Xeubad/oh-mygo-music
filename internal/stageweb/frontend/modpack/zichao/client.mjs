// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 furry-maimai-fork
// mods/zichao/client.mjs
import { mountZichao } from './stage.mjs';

const settings = [
    {
        key: 'complexity',
        type: 'number',
        label: { 'zh-CN': '版式复杂度', en: 'Layout complexity' },
        description: { 'zh-CN': '0 只排横排简单行，1 使用全部 16 种构图。', en: '0 keeps simple horizontal rows; 1 uses all 16 compositions.' },
        min: 0,
        max: 1,
        step: 0.05,
        defaultValue: 1,
    },
    {
        key: 'fontScale',
        type: 'number',
        label: { 'zh-CN': '字号', en: 'Size' },
        description: { 'zh-CN': '整句排版整体缩放。', en: 'Scales the whole line composition.' },
        min: 0.7,
        max: 1.4,
        step: 0.05,
        defaultValue: 1,
    },
    {
        key: 'glow',
        type: 'number',
        label: { 'zh-CN': '光晕', en: 'Glow' },
        description: { 'zh-CN': '当前句的发光强度。', en: 'Glow strength of the active line.' },
        min: 0,
        max: 2,
        step: 0.05,
        defaultValue: 1,
    },
    {
        key: 'camera',
        type: 'boolean',
        label: { 'zh-CN': '镜头漂移', en: 'Camera drift' },
        description: { 'zh-CN': '画面缓慢呼吸式移动。', en: 'Slow breathing camera movement.' },
        defaultValue: true,
    },
    {
        key: 'cinema',
        type: 'boolean',
        label: { 'zh-CN': '电影黑边', en: 'Cinema bars' },
        description: { 'zh-CN': '上下加黑边，模拟宽银幕。', en: 'Add top and bottom bars for a widescreen look.' },
        defaultValue: false,
    },
    {
        key: 'cinemaStyle',
        type: 'select',
        label: { 'zh-CN': '电影风格', en: 'Cinema style' },
        description: {
            'zh-CN': '抽离 6fps / 滞留 15fps / 经典 24fps / 纯净不抽帧；配合运动模糊。',
            en: 'Detached 6fps / Linger 15fps / Classic 24fps / Pure no step, with motion blur.',
        },
        options: [
            { value: 'none', label: { 'zh-CN': '关闭', en: 'Off' } },
            { value: 'detached', label: { 'zh-CN': '抽离 6fps', en: 'Detached 6fps' } },
            { value: 'linger', label: { 'zh-CN': '滞留 15fps', en: 'Linger 15fps' } },
            { value: 'classic', label: { 'zh-CN': '经典 24fps', en: 'Classic 24fps' } },
            { value: 'pure', label: { 'zh-CN': '纯净', en: 'Pure' } },
        ],
        defaultValue: 'classic',
    },
    {
        key: 'translation',
        type: 'boolean',
        label: { 'zh-CN': '翻译轨', en: 'Translation track' },
        description: { 'zh-CN': '有翻译时显示在画面下方。', en: 'Show the translation under the composition when available.' },
        defaultValue: true,
    },
    {
        key: 'ornaments',
        type: 'number',
        label: { 'zh-CN': '彗星/光点', en: 'Comets & glints' },
        description: { 'zh-CN': '背景里漂浮的彗星和光点数量。', en: 'Number of comets and glints drifting in the background.' },
        min: 0,
        max: 2,
        step: 0.1,
        defaultValue: 1,
    },
    {
        key: 'cinemaBars',
        type: 'number',
        label: { 'zh-CN': '黑边高度', en: 'Bar height' },
        description: { 'zh-CN': '黑边占画面高度的百分比。', en: 'Bar height as a percentage of the viewport.' },
        min: 2,
        max: 18,
        step: 1,
        defaultValue: 10,
    },
    {
        key: 'heat',
        type: 'number',
        label: { 'zh-CN': '热浪', en: 'Heat haze' },
        description: { 'zh-CN': '背景热空气扭曲强度。', en: 'Strength of the heat-haze distortion over the background.' },
        min: 0,
        max: 1,
        step: 0.05,
        defaultValue: 0,
    },
    {
        key: 'background',
        type: 'boolean',
        label: { 'zh-CN': '自带背景', en: 'Own background' },
        description: {
            'zh-CN': '关闭时透明，只显示字潮文字，让 Folia 背景透出来；打开才画渐变、色斑、粒子和残影。',
            en: 'When off, the visualizer is transparent and only the word tide is drawn, letting the Folia background show through.',
        },
        defaultValue: false,
    },
];

/** @param {import('../../mods/folium').FoliumClientApi} folium */
export default function activate(folium) {
    folium.registries.visualizers.register({
        id: 'zichao',
        label: { 'zh-CN': '字潮', en: 'Word Tide' },
        order: 63,
        mount: (container, ctx) => mountZichao(container, ctx, folium),
        settings,
    });
}
