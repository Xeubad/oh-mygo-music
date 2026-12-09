import './frames';
import { activateMods } from './mods';

// 模组要在任何样式渲染之前注册好，否则第一帧会找不到它的模式。
await activateMods();

// Motion 加载时会记住当时的 RAF。先安装舞台的停帧调度，再加载各个主题。
await import('./stage');
