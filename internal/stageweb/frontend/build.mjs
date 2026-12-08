// 在已锁定的 Folia 源码根目录运行，只从舞台入口构建可离线加载的资源。
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
import { build } from 'vite';
import react from '@vitejs/plugin-react';
import tailwind from '@tailwindcss/postcss';
import { icuFoliaDataPlugin } from '../dev/icuFolia/icuFoliaDataPlugin.mjs';
import { buildStrokeData, bundleFiles } from '../dev/nebbia/nebbiaStrokesPlugin.mjs';
import { traditionalLocalePlugin } from '../dev/i18n/traditionalLocalePlugin.mjs';
import { commandPinyinPlugin } from '../dev/pinyin/commandPinyinPlugin.mjs';

const root = process.cwd();
const reference = process.env.MYGO_STAGE_REFERENCE === '1';
const dist = path.join(root, reference ? 'mygo-reference' : 'mygo-dist');
const require = createRequire(import.meta.url);
const definitions = Object.fromEntries([
  'COMMIT_HASH', 'GIT_BRANCH', 'BUILD_REPO', 'BUILD_COMMIT', 'BUILD_KIND',
  'BUILD_HOST', 'APP_VERSION', 'APP_VERSION_LABEL', 'APP_RELEASE_CHANNEL', 'DOCKER_STACK_VERSION',
].map(key => [`__${key}__`, JSON.stringify('0.8.2')]));

// OpenCC 的转换表编译进分词虚拟模块，打包器不会把生成器列入运行时模块图。
const packages = new Set(['opencc-js']);
const stageBuild = {
  name: 'oh-mygo-stage',
  enforce: 'pre',
  resolveId(id) {
    // 播放器直接提供数据，舞台没有音源、插件客户端或第三方代码执行入口。
    if (id === 'virtual:folia-web-sources') return '\0oh-mygo-empty-sources';
    if (id.endsWith('/videoLayer/VideoLayer') || id.endsWith('/folium/registries/stageLayers') || id === './usePlayerChrome') {
      return '\0oh-mygo-native-chrome';
    }
  },
  load(id) {
    if (id === '\0oh-mygo-empty-sources') return 'export default [];';
    if (id === '\0oh-mygo-native-chrome') return `
      export default function VideoLayer() { return null; }
      export function FoliumStageLayerSlot() { return null; }
      export const withoutPlayerChrome = props => ({...props, alwaysShowBackButton:false, onBack:undefined});
      const noop = () => {};
      const chrome = {backButton:null, pointer:{move:noop, leave:noop, down:noop, cancel:noop}};
      export const usePlayerChrome = () => chrome;`;
  },
  transform(code, id) {
    if (!reference && id.endsWith('/styleTransition/VisualizerStyleTransition.tsx')) {
      // 复用慢速主题的认领／绘制信号，简单主题在实际挂载后即可交给宿主。
      return `import { StagePresentationContext } from '../../../../mygo/presentation';\n` + code
        .replace('const claimed = useRef(false);', 'const claimed = useRef(false);\n    const presented = useContext(StagePresentationContext);')
        .replace('if (startsRef.current) onStart(key);', 'if (startsRef.current) onStart(key);\n            if (!leaving) presented?.(style.value);')
        .replace('}), [onStart, key]);', '}), [onStart, key, leaving, presented, style.value]);')
        .replace('if (!claimed.current && startsRef.current) onStart(key);\n    }, [onStart, key]);',
          'if (!claimed.current) {\n            if (startsRef.current) onStart(key);\n            if (!leaving) presented?.(style.value);\n        }\n    }, [onStart, key, leaving, presented, style.value]);');
    }
    if (!reference && id.endsWith('/cadenza/VisualizerCadenza.tsx')) {
      // 降低动效时保留字的布局与跟唱颜色，关闭入场旋转、漂移和放大。
      return code.replace('        currentTime,', '        staticMode = false,\n        currentTime,')
        .replace('const verticalLift = Math.sin', 'const verticalLift = staticMode ? 0 : Math.sin')
        .replace('lineEnvelope.opacity.toString()', "staticMode ? '1' : lineEnvelope.opacity.toString()")
        .replace('lineEnvelope.blur > 0.05', '!staticMode && lineEnvelope.blur > 0.05')
        .replace('scale(${lineEnvelope.scale})', 'scale(${staticMode ? 1 : lineEnvelope.scale})')
        .replace('const targetScale = status', 'const targetScale = staticMode ? placement.scale : status')
        .replace('const targetRotation = status', 'const targetRotation = staticMode ? 0 : status')
        .replace('const localFloatX = Math.sin', 'const localFloatX = staticMode ? 0 : Math.sin')
        .replace('const localFloatY = Math.cos', 'const localFloatY = staticMode ? 0 : Math.cos')
        .replaceAll("status === 'passed' ? placement.passedDrift", "!staticMode && status === 'passed' ? placement.passedDrift")
        .replaceAll("status === 'waiting' ? placement.entryOffset", "!staticMode && status === 'waiting' ? placement.entryOffset")
        .replace("status === 'waiting' && !isInstantWordReveal ? 10 : 0", "!staticMode && status === 'waiting' && !isInstantWordReveal ? 10 : 0")
        .replace('const transformTransitionAmount = 1', 'const transformTransitionAmount = staticMode ? 1 : 1')
        .replace('const visualTransitionAmount = 1', 'const visualTransitionAmount = staticMode ? 1 : 1')
        .replace('if (activeLine.isChorus) {', 'if (!staticMode && activeLine.isChorus) {')
        .replace('    }, [\n        audioPower,\n        currentTime,', '    }, [\n        staticMode,\n        audioPower,\n        currentTime,');
    }
    if (!reference && id.includes('/visualizer/fume/')) {
      // 让 Chrome 软件后端直接使用 Skia 位图，避免逐帧通过 SwiftShader 往返合成文字。
      code=code.replaceAll("getContext('2d')", "getContext('2d', globalThis.mygoSoftwareStage ? {willReadFrequently:true} : undefined)");
    }
    if (!reference && id.endsWith('/backgrounds/common/entry.tsx')) {
      // 降低动效与软件渲染仍应响应暗角、几何图形开关；静态层不订阅音频和动画时钟。
      return `import StaticCommonBackground from '../../../../../mygo/StaticCommonBackground';\n` + code
        .replace('{!staticMode && (', `{staticMode ? (
                    <StaticCommonBackground config={common} color={theme.secondaryColor} />
                ) : (`);
    }
    if (!reference && id.endsWith('/backgrounds/latent/LatentBackground.tsx')) {
      // 软件 WebGL 的双层整屏 shader 占满 CPU。限制背景像素数，正文画布继续使用设备分辨率。
      return code.replaceAll('maxPixelCount={MAX_SHADER_PIXELS}','maxPixelCount={globalThis.mygoSoftwareStage ? 64000 : MAX_SHADER_PIXELS}')
        .replaceAll('webGlContextAttributes={PAPER_SHADER_CONTEXT_ATTRIBUTES}', 'webGlContextAttributes={globalThis.mygoSoftwareStage ? {...PAPER_SHADER_CONTEXT_ATTRIBUTES,preserveDrawingBuffer:true} : PAPER_SHADER_CONTEXT_ATTRIBUTES}');
    }
    if (!reference && id.endsWith('/cadenza/cadenzaEnvelopes.ts')) {
      return code.replace('    const glow = clamp(intensity, 0, 1.6);',`    const glow = clamp(intensity, 0, 1.6);
    if (globalThis.mygoSoftwareStage) return glow <= 0.01 ? 'none' : '0 0 6px ' + colorWithAlpha(color, Math.round(Math.min(glow,1)*8)/8);`);
    }
    if (id.endsWith('/analysis/beatThis.ts')) return code.replace("typeof window.electron?.runBeatThis === 'function' && modelCanRun", "typeof window.electron?.getBeatThisGpuWeights === 'function' && modelCanRun");
    if (!reference && (id.endsWith('/GlowWord.tsx') || id.endsWith('/PartitaChunk.tsx'))) {
      const chunk=id.endsWith('/PartitaChunk.tsx');
      const field=chunk?'chunkWords[0]':'word';
      const tail=chunk?'chunkWords[chunkWords.length - 1]':'word';
      // 在播放中途打开或暂停换样式时，首次订阅前已经收到了时间锚点。
      return code.replace("useState<'waiting' | 'active' | 'passed'>('waiting')",
        `useState<'waiting' | 'active' | 'passed'>(() => { const t=currentTime.get(); return t < ${field}.startTime - renderProfile.wordLookahead ? 'waiting' : t <= getGlowWordActiveEndTime(${tail},renderProfile) ? 'active' : 'passed'; })`);
    }
    // 上游浮名暂停后只画一次。直接跳到歌词中途时，弹簧第一帧还在纸面中心。
    // 只在暂停定位或减少动效时对齐阅读焦点，正常播放仍用原版镜头。
    if (!reference && id.endsWith('/fume/fumeCameraStep.ts')) {
      return code.replace('    const retargetElapsed =', `
    if (input.snap) {
        Object.assign(state.camera, { x:targetCameraX, y:targetCameraY, scale:targetCameraScale,
            focusX:targetCameraX, focusY:targetCameraY, focusScale:targetCameraScale,
            velocityX:0, velocityY:0, velocityScale:0 });
        state.retarget.bridgeMode = 'none';
        state.retarget.startedAt = time - state.retarget.duration;
        return { shouldShowOverview, overviewTextRestoreProgress: shouldShowOverview ? 1 : 0 };
    }
    const retargetElapsed =`);
    }
    if (!reference && id.endsWith('/fume/useFumeCanvasStage.ts')) {
      return `import {softwareFume} from '../../../../mygo/softwareFume';\n`+code
        .replace('let lastFrameAt: number | null = null;', 'const compositor = globalThis.mygoSoftwareStage && article ? softwareFume(canvas,article,theme) : null;\n        let lastFrameAt: number | null = null;')
        .replace('context.clearRect(0, 0, currentWidth, currentHeight);','if (!compositor) context.clearRect(0, 0, currentWidth, currentHeight);')
        .replace('const screenScale = camera.scale;',`if (compositor) {
              compositor.draw(camera,viewport.width,viewport.height,time,driver.getLineIndex(),time>=overviewStartTime);
              if (!paused) frameId = window.requestAnimationFrame(draw);
              return;
            }
            const screenScale = camera.scale;`)
        .replace('lineIndex: driver.getLineIndex(),', 'snap: paused || staticMode, lineIndex: driver.getLineIndex(),')
        .replace('const rasterLive = isGlowBlurQuantized();','const rasterLive = globalThis.mygoSoftwareStage || isGlowBlurQuantized();')
        .replace('if (!staticMode) {','if (!staticMode && !globalThis.mygoSoftwareStage) {')
        .replace('        draw();\n        return () => {', `        draw();
        const stop = paused ? currentTime.on('change', draw) : undefined;
        return () => { stop?.(); compositor?.close();`);
    }
    if (!reference && id.endsWith('/fume/fumeCanvasText.ts')) {
      return code.replace('Math.max(0, Math.round(px))','Math.max(0, Math.round(globalThis.mygoSoftwareStage ? Math.min(4, px) : px))')
        .replace('context.shadowBlur = activationBlockBlur;', 'context.shadowBlur = globalThis.mygoSoftwareStage ? Math.min(4, activationBlockBlur) : activationBlockBlur;');
    }
    return code;
  },
  generateBundle(_, bundle) {
    for (const chunk of Object.values(bundle)) {
      if (chunk.type !== 'chunk') continue;
      for (const id of Object.keys(chunk.modules)) {
        const name = id.replaceAll('\\', '/').split('/node_modules/').at(-1);
        if (!id.includes('node_modules') || name.startsWith('.')) continue;
        packages.add(name.split('/').slice(0, name.startsWith('@') ? 2 : 1).join('/'));
      }
    }
  },
};

const flags = { ...definitions, 'process.env.NODE_ENV': '"production"' };
await build({
  root, configFile: false, publicDir: false, base: './', define: flags,
  plugins: [stageBuild, icuFoliaDataPlugin(), traditionalLocalePlugin(), commandPinyinPlugin(), react()],
  resolve: { alias: { '@': path.join(root, 'src'), '@folia/folium-source-kit': path.join(root, 'packages/folium-source-kit/src/index.ts') } },
  css: { postcss: { plugins: [tailwind({ base: path.join(root, 'src/components/visualizer') })] } },
  build: {
    target: 'es2022', outDir: dist, reportCompressedSize: false, emptyOutDir: true,
    rolldownOptions: { input: path.join(root, 'mygo/index.html') },
  },
});
const data = process.env.MYGO_STROKE_DATA;
const strokes = buildStrokeData(['graphicsJaKana.txt', 'graphicsZhHans.txt', 'graphicsJa.txt'].map(name => fs.readFileSync(path.join(data, name), 'utf8')));
const licenses = ['COPYING.txt', 'ARPHICPL.TXT'].map(name => [name, fs.readFileSync(path.join(data, name))]);
for (const [name, content] of bundleFiles({ strokes, licenses })) {
  const target = path.join(dist, name);
  fs.mkdirSync(path.dirname(target), { recursive: true });
  fs.writeFileSync(target, content);
}
const licenseDir = path.join(dist, 'licenses');
fs.mkdirSync(licenseDir, { recursive: true });
for (const name of [...packages].sort()) {
  let dir = path.join(root, 'node_modules', name);
  if (!fs.existsSync(path.join(dir, 'package.json'))) {
    try { dir = path.dirname(require.resolve(`${name}/package.json`)); } catch { continue; }
  }
  const pkg = JSON.parse(fs.readFileSync(path.join(dir, 'package.json')));
  const files = fs.readdirSync(dir).filter(f => /^(licen[cs]e|notice|copying)([._-]|$)/i.test(f) && fs.statSync(path.join(dir, f)).isFile());
  const folder = path.join(licenseDir, name.replaceAll('/', '__'));
  fs.mkdirSync(folder, { recursive: true });
  fs.writeFileSync(path.join(folder, 'source.json'), JSON.stringify({ name, version: pkg.version, license: pkg.license, repository: pkg.repository }));
  for (const file of files) fs.copyFileSync(path.join(dir, file), path.join(folder, file));
  for (const extra of ['LICENSES','THIRD_PARTY_LICENSES.md']) {
    if (fs.existsSync(path.join(dir,extra))) fs.cpSync(path.join(dir,extra),path.join(folder,extra),{recursive:true});
  }
}
