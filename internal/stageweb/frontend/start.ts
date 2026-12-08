import './frames';

// Motion 加载时会记住当时的 RAF。先安装舞台的停帧调度，再加载各个主题。
await import('./stage');
