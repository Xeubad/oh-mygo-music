// 识曲采集页：只做麦克风采集、下混与采样数据交付。
// 页面不联网、不调用 Go 方法，由 Go 侧用 Eval 驱动 begin/take/end。
'use strict';

const Rec = (() => {
  let context = null;
  let stream = null;
  let source = null;
  let node = null;
  let chunks = [];
  let heard = 0;
  let stopped = true;

  // 把 Float32Array 按小端序编码为 base64，Go 侧按字节还原。
  function encode(samples) {
    const bytes = new Uint8Array(samples.length * 4);
    const view = new DataView(bytes.buffer);
    for (let i = 0; i < samples.length; i++) {
      view.setFloat32(i * 4, samples[i], true);
    }
    let text = '';
    const step = 0x8000;
    for (let i = 0; i < bytes.length; i += step) {
      text += String.fromCharCode.apply(null, bytes.subarray(i, i + step));
    }
    return btoa(text);
  }

  async function begin() {
    if (!stopped) {
      return context.sampleRate;
    }
    try {
      // 关掉回声消除、降噪与自动增益：识曲要的是环境声本身。
      stream = await navigator.mediaDevices.getUserMedia({
        audio: { echoCancellation: false, noiseSuppression: false, autoGainControl: false },
      });
    } catch (error) {
      // 权限拒绝与设备缺失要分开提示，所以把 DOMException 名称交回 Go 分类，
      // 而不是抛成采集失败。
      return 'error:' + (error && error.name ? error.name : 'unknown');
    }
    context = new AudioContext({ latencyHint: 'interactive' });
    await context.resume();
    await context.audioWorklet.addModule('worklet.js');
    source = context.createMediaStreamSource(stream);
    node = new AudioWorkletNode(context, 'capture');
    node.port.onmessage = (event) => {
      if (stopped) {
        return;
      }
      chunks.push(event.data);
      heard += event.data.length;
    };
    // 不接扬声器：不能让采集的声音再放出去。
    source.connect(node);
    stopped = false;
    return context.sampleRate;
  }

  function take() {
    if (chunks.length === 0) {
      return '';
    }
    let total = 0;
    for (const chunk of chunks) {
      total += chunk.length;
    }
    const out = new Float32Array(total);
    let at = 0;
    for (const chunk of chunks) {
      out.set(chunk, at);
      at += chunk.length;
    }
    chunks = [];
    return encode(out);
  }

  function heardSamples() {
    return heard;
  }

  async function end() {
    stopped = true;
    chunks = [];
    if (node) {
      node.port.onmessage = null;
      node.disconnect();
      node = null;
    }
    if (source) {
      source.disconnect();
      source = null;
    }
    if (stream) {
      for (const track of stream.getTracks()) {
        track.stop();
      }
      stream = null;
    }
    if (context) {
      try {
        await context.close();
      } catch (error) {
        // 已经关闭时忽略：资源已经释放。
      }
      context = null;
    }
  }

  return { begin, take, heard, end, heardSamples };
})();
