// 采集处理线程：把各声道平均成 mono，攒够一块再交给页面。
// 不接输出，也不做任何增强；重采样与指纹都在 Go 侧。
'use strict';

class CaptureProcessor extends AudioWorkletProcessor {
  constructor() {
    super();
    this.block = new Float32Array(4096);
    this.at = 0;
  }

  process(inputs) {
    const input = inputs[0];
    if (!input || input.length === 0) {
      return true;
    }
    const first = input[0];
    if (!first) {
      return true;
    }
    for (let i = 0; i < first.length; i++) {
      let sum = 0;
      for (let channel = 0; channel < input.length; channel++) {
        const data = input[channel];
        sum += data && i < data.length ? data[i] : 0;
      }
      this.block[this.at++] = sum / input.length;
      if (this.at === this.block.length) {
        this.port.postMessage(this.block);
        this.block = new Float32Array(4096);
        this.at = 0;
      }
    }
    return true;
  }
}

registerProcessor('capture', CaptureProcessor);
