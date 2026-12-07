// 各样式分别拥有 RAF。暂停后保留它们等待的回调，恢复时仍使用原有的同一套渲染器。
const request = window.requestAnimationFrame.bind(window);
const cancel = window.cancelAnimationFrame.bind(window);
const waiting = new Map<number, FrameRequestCallback>();
let handle = 0;
let next = 0;
let sleeping = false;
let settle: ReturnType<typeof setTimeout>;
let renders = 0;

function schedule() {
  if (!sleeping && !handle && waiting.size) handle = request(time => {
    handle = 0;
    const keys = [...waiting.keys()];
    renders++;
    for (const key of keys) {
      const fn = waiting.get(key);
      if (!fn) continue;
      waiting.delete(key);
      try { fn(time); } catch (error) { window.reportError(error); }
    }
    schedule();
  });
}
window.requestAnimationFrame = callback => {
  const id = ++next;
  waiting.set(id, callback);
  schedule();
  return id;
};
window.cancelAnimationFrame = id => {
  waiting.delete(id);
  if (!waiting.size && handle) { cancel(handle); handle = 0; }
};
export function wakeStage(playing: boolean) {
  clearTimeout(settle);
  sleeping = false;
  delete document.documentElement.dataset.held;
  schedule();
  if (!playing) settle = setTimeout(sleepStage, 450);
}
export function sleepStage() {
  clearTimeout(settle);
  sleeping = true;
  document.documentElement.dataset.held = '1';
  if (handle) cancel(handle);
  handle = 0;
}
export const frameCount = () => renders;
