import { beginBeatFxTrack, setBeatFxEvents, setBeatFxLiveEffects, tickBeatFx } from '../src/services/beatFx/beatFxLive';
import { mergeBeatFxEvents } from '../src/services/beatFx/clock';
import { beatEffectPartId } from '../src/services/beatFx/beatEffects';
import { getVisualizerRegistryEntry } from '../src/components/visualizer/registry';
import { getVisualizerBackgroundRegistryEntry } from '../src/components/visualizer/backgrounds/registry';
import { refreshModelAvailability } from '../src/services/analysis/modelAvailability';
import { getTrackBeatGrid } from '../src/services/analysis/beatGrid';
import { claimStemTrack } from '../src/services/analysis/trackStemRun';
import { loadStoredDrumHits, loadTrackDrumHits } from '../src/services/analysis/drumHits';
import { loadTrackVocalEnvelope, releaseTrackVocals } from '../src/services/analysis/vocalStemRun';
import type { VisualizerMode, VisualizerBackgroundMode } from '../src/types';

type Input = { epoch:number; exporting?:boolean; analysisKey?:string; beatMode?:string; modelsReady?:boolean; audio?:string;
  mode:VisualizerMode; bg:VisualizerBackgroundMode; reduced:boolean; duration:number };
type Tell = (action:string,value?:unknown)=>Promise<unknown>;
let previous = '', key = '', task: AbortController | undefined;
const path = `/analysis/${location.hash.slice(1)}/`;
const transport = { paused:true, ended:false, currentTime:0 };

async function weights(name:string) {
  const res = await fetch(path+name+'-wgsl.bin');
  if (!res.ok) return null;
  const raw = await res.arrayBuffer();
  const view = new DataView(raw);
  if (raw.byteLength < 16 || new TextDecoder().decode(raw.slice(-16,-8)) !== 'FOLIABTW') return null;
  const offset = Number(view.getBigUint64(raw.byteLength-8,true));
  if (offset <= 0 || offset >= raw.byteLength-16) return null;
  const manifest = JSON.parse(new TextDecoder().decode(raw.slice(offset,-16)));
  return manifest.bytes === offset ? { weights:new Uint8Array(raw,0,offset),manifest } : null;
}

export function clearBeatStage() {
  task?.abort();
  if (key) releaseTrackVocals(key);
  claimStemTrack('beatFx',null);
  beginBeatFxTrack(null);
  setBeatFxLiveEffects({});
  previous=''; key='';
}

export function clockBeatStage(pos:number,playing:boolean) {
  if (!key) return;
  transport.currentTime=pos;transport.paused=!playing;
  tickBeatFx(transport as HTMLMediaElement,null);
}

export async function updateBeatStage(s:Input,tell:Tell) {
  const signature=JSON.stringify([s.epoch,s.beatMode,s.modelsReady,s.mode,s.bg,s.reduced]);
  if (previous===signature) return;
  clearBeatStage();
  previous=signature;
  if (!s.analysisKey || !s.beatMode || s.reduced) return;
  const effects=[...(getVisualizerRegistryEntry(s.mode).beatEffects||[]),...(getVisualizerBackgroundRegistryEntry(s.bg).beatEffects||[])].filter(e=>!e.retired);
  if (!effects.length) {
    // 无节拍特效的样式不会产生分析事件，导出页可以直接录制。
    if (s.exporting) await tell('analysis-ready');
    return;
  }
  const strength:Record<string,number>={};
  for (const e of effects) {
    strength[e.id]=1;
    for (const part of e.parts||[]) strength[beatEffectPartId(e.id,part.key)]=1;
  }
  key=s.analysisKey;
  const id=key;
  const control=new AbortController(); task=control;
  const signal=control.signal;
  beginBeatFxTrack(id);setBeatFxLiveEffects(strength);
  const cached=await fetch(path+'events?key='+encodeURIComponent(id),{signal}).then(r=>r.ok?r.json():null);
  if (signal.aborted) return;
  const apply=(grid:any)=>setBeatFxEvents(id,mergeBeatFxEvents(grid.beats,grid.downbeats,grid.accents),'beat_this',undefined,grid.accents?.trackScale||1);
  if (cached) {
    apply(cached);
    // 以舞台实际应用缓存为准，避免宿主看到缓存文件就提前录制。
    if (s.exporting) await tell('analysis-ready');
  }
  const drums=effects.some(e=>e.source==='drums'||e.source==='vocals');
  if (s.beatMode!=='on' || !s.modelsReady || !s.audio || !navigator.gpu) {
    if (drums) await loadStoredDrumHits(id);
    if (s.beatMode==='on' && !cached && !signal.aborted) await tell('analysis-unavailable');
    return;
  }
  // 只实现上游 GPU 工作线程使用的本地读取入口，配色、账号及应用 IPC 都在 Go 端。
  Object.assign(window,{electron:{
    getAutomixModelsPresent:async()=>({beat_this:true,htdemucs:true,htdemucs_gpu:true}),
    getBeatThisGpuWeights:()=>weights('beat_this'),getHtdemucsGpuWeights:()=>weights('htdemucs'),
  }});
  await refreshModelAvailability();
  let audio:Promise<ArrayBuffer|null>|undefined;
  const read=()=>audio??=fetch(s.audio!,{signal}).then(r=>r.ok?r.arrayBuffer():null);
  const mid=async()=>{
    const raw=await read();
    if (!raw || signal.aborted) return null;
    const decoded=await new OfflineAudioContext(1,1,22050).decodeAudioData(raw.slice(0));
    const mono=decoded.getChannelData(0).slice();
    if(decoded.numberOfChannels>1){const right=decoded.getChannelData(1);for(let i=0;i<mono.length;i++)mono[i]=(mono[i]+right[i])*0.5;}
    return mono;
  };
  if(!cached) {
    const grid=await getTrackBeatGrid(id,mid,{urgency:'onScreen'});
    if(signal.aborted)return;
    if (grid) {apply(grid);await tell('events',grid);}
    else await tell('analysis-unavailable');
  }
  if(drums && !signal.aborted) {
    claimStemTrack('beatFx',id);
    await Promise.all([loadTrackDrumHits(id,read),loadTrackVocalEnvelope(id,read,{at:()=>transport.currentTime,seconds:s.duration})]);
  }
}
