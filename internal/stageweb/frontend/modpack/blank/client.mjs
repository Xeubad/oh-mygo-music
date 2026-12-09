// public/mods/builtin/blank/client.mjs
// 「空白」歌词样式：一个不渲染任何歌词元素的模式。
//
// 为什么要有它：有人只想看视频 / 封面 / 背景，不想让歌词盖在上面。做成一个
// 样式之后，它是样式选择器里的普通一项 —— 和别的样式一样随处可选，不再需要
// 藏在设置里的开关。它同时是模式列表的兜底：不依赖歌词数据、不依赖音频分析、
// 不依赖 WebGL，任何环境下都能挂得上。

/** @typedef {import('../../../../mods/folium').FoliumClientApi} Folium */
/** @typedef {import('../../../../mods/folium').FoliumStageContext} FoliumStageContext */

/**
 * 宿主图层取舍：背景（含视频层）照旧由宿主画 —— 关掉歌词不等于关掉画面；
 * 字幕条也是歌词文字，空白样式一律不出，所以关掉。
 *
 * 导出成常量是为了让单测能钉住这个契约（「净屏 = 背景留、字幕关」）。
 */
export const BLANK_HOST_LAYERS = Object.freeze({ background: true, subtitles: false });

/**
 * 挂载一个空壳。
 *
 * 为什么不直接什么都不做、连节点都不挂：宿主把整层的不透明度、显示/隐藏都作用在
 * 容器子树上，留一个壳让「这一层存在但为空」这件事在 DOM 上可辨认（排查时能一眼
 * 看出是 blank 挂上了，而不是挂载失败）。壳里永远不放任何歌词节点。
 *
 * @param {HTMLElement} container
 * @param {FoliumStageContext} ctx 空白样式不读任何上下文 —— 这正是它「在哪都能跑」的原因。
 */
export const mountBlank = (container, ctx) => {
    void ctx;
    const shell = document.createElement('div');
    shell.style.cssText = 'position:absolute;inset:0;pointer-events:none;';
    shell.setAttribute('aria-hidden', 'true');
    shell.dataset.foliaModBlank = 'shell';
    container.appendChild(shell);
    return () => {
        shell.remove();
    };
};

/** @param {Folium} folium */
export default function activate(folium) {
    folium.registries.visualizers.register({
        id: 'blank',
        label: { 'zh-CN': '空白', en: 'Blank' },
        // 排在最后：它不是一个「效果」，是「不要效果」；同时作为列表的兜底项存在。
        order: 900,
        hostLayers: BLANK_HOST_LAYERS,
        mount: mountBlank,
    });
}
