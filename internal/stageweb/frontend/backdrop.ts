// SwiftShader 逐帧合成两个整屏纹理代价很高。静止时保留原 shader 的首帧并释放上下文。
export async function snapshotSoftwareBackdrop(box: HTMLElement, active: () => boolean) {
  const end=performance.now()+2500;
  let canvases:HTMLCanvasElement[]=[];
  while (active() && performance.now()<end) {
    canvases=[...box.querySelectorAll<HTMLCanvasElement>('[data-visualizer-background="latent"] canvas')];
    if(canvases.length>=2 && canvases.every(c=>c.width>4 && c.height>4))break;
    await new Promise(resolve=>setTimeout(resolve,50));
  }
  if(!active()||!canvases.length)return;
  for (const canvas of canvases) {
    const gl=canvas.getContext('webgl2');
    if(gl)gl.finish();
  }
  const snapshots=canvases.map(canvas=>{
    const image=document.createElement('canvas');
    image.width=canvas.width;image.height=canvas.height;
    const ctx=image.getContext('2d',{willReadFrequently:true});
    if(!ctx)return null;
    ctx.drawImage(canvas,0,0);
    const mid=ctx.getImageData(image.width>>1,image.height>>1,1,1).data;
    if(!mid[3])return null;
    const layer=canvas.parentElement?.parentElement;
    return {src:image.toDataURL(),opacity:layer?getComputedStyle(layer).opacity:'1',mix:layer?getComputedStyle(layer).mixBlendMode:'normal'};
  });
  if(!active() || snapshots.some(s=>!s))return;
  return snapshots;
}
