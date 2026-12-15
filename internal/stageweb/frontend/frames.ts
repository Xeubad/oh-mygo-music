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
// 只在渲染器已经画出内容后等待合成，停帧调度器不能拦住这次交接。
export function afterStagePaint(done: () => void) {
  request(() => request(done));
}
export function wakeStage(playing: boolean, preparing = false) {
  clearTimeout(settle);
  sleeping = false;
  delete document.documentElement.dataset.held;
  schedule();
  if (playing || preparing) return;
  // 着色器和字体可能还在异步加载。让首帧画完再停，资源失败时也不能一直空转。
  const deadline = performance.now() + 5000;
  function settleAfterPaint() {
    if (performance.now() < deadline && document.querySelector('[data-picture-arriving]')) {
      settle = setTimeout(settleAfterPaint, 100);
      return;
    }
    sleepStage();
  }
  settle = setTimeout(settleAfterPaint, 450);
}
export function sleepStage() {
  clearTimeout(settle);
  sleeping = true;
  document.documentElement.dataset.held = '1';
  if (handle) cancel(handle);
  handle = 0;
}
export const frameCount = () => renders;
