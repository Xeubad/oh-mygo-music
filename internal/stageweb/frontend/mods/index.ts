// 静态舞台的内置模组：每个子目录是一个 Folium 模组，client.mjs 是它的渲染端入口。
// 宿主只实现 client 视觉器用到的那部分契约；市场、签名校验和模组管理面板都依赖 Electron，不在这里。
import { visualizersRegistry } from '../../src/mods/folium/registries/visualizers';
import { FOLIUM_THEME_HELPERS } from '../../src/mods/folium/sharedHelpers';
import type { FoliumVisualizerDef } from '../../src/mods/folium/contract';

// 模组调用 register 时只带一个参数，宿主补上它自己的 id，和上游的 modid:name 命名一致。
const modApi = (modId: string) => ({
	registries: {
		visualizers: {
			register: (def: FoliumVisualizerDef) => visualizersRegistry.register(modId, def),
			unregister: (name: string) => visualizersRegistry.unregister(`${modId}:${name}`),
		},
	},
	theme: FOLIUM_THEME_HELPERS,
});

// 目录名就是模组 id，与模组清单里的 id 保持一致。
const clients = import.meta.glob('./*/client.mjs', { eager: true }) as Record<
	string,
	{ default?: (folium: ReturnType<typeof modApi>) => void }
>;

let activated = false;

// 在每个模组自己的 try 里激活：一个模组写坏了不该带掉别的样式。
export function activateMods() {
	if (activated) return;
	activated = true;
	for (const [path, client] of Object.entries(clients)) {
		const modId = path.split('/')[1];
		try {
			client.default?.(modApi(modId));
		} catch (error) {
			console.warn(`[mod] ${modId} failed to activate`, error);
		}
	}
}
