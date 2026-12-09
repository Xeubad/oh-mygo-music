import { buildWordGraphemeTimings } from '../src/utils/lyrics/graphemeTiming';
import type { FumeArticleLayout } from '../src/components/visualizer/fume/fumeTypes';

// 软件合成时把静态版面交给浏览器缓存。镜头坐标仍由 Folia 的相机计算，
// 每帧只移动一个图层，唱到下一个字时才移动印章和更新字色。
export function softwareFume(canvas: HTMLCanvasElement, article: FumeArticleLayout, theme: any) {
  const parent=canvas.parentElement!;
  const layer=document.createElement('div');
  Object.assign(layer.style,{position:'absolute',inset:'0',pointerEvents:'none',overflow:'hidden'});
  const page=document.createElement('div');
  Object.assign(page.style,{position:'absolute',inset:'0 auto auto 0',width:article.width+'px',height:article.height+'px',
    transformOrigin:'0 0',willChange:'transform',fontFamily:getComputedStyle(parent).fontFamily});
  layer.append(page);
  const stamp=document.createElement('i');
  Object.assign(stamp.style,{position:'absolute',pointerEvents:'none',background:theme.accentColor,opacity:'.34',display:'none'});
  const entries=article.blocks.map(block=>{
    const box=document.createElement('div');
    Object.assign(box.style,{position:'absolute',left:block.x+'px',top:block.y+'px',width:block.width+'px',height:block.height+'px',
      fontSize:block.fontPx+'px',lineHeight:block.lineHeight+'px',fontWeight:block.variant==='hero'?'700':'500',
      color:theme.primaryColor,opacity:'0.17'});
    const glyphs = block.line.words.flatMap(word => buildWordGraphemeTimings(word)).map(timing => {
      const node = document.createElement('span');
      node.textContent = timing.char;
      box.append(node);
      return {node, ...timing};
    });
    if (!glyphs.length) box.textContent = block.line.fullText;
    page.append(box);
    return {box,glyphs,block};
  });
  page.append(stamp);
  parent.append(layer);canvas.style.visibility='hidden';
  let previous=-2,previousGlyph=-2;
  return {
    draw(camera:{x:number;y:number;scale:number},w:number,h:number,time:number,line:number,overview:boolean) {
      page.style.transform=`translate(${w/2}px,${h/2}px) scale(${camera.scale}) translate(${-camera.x}px,${-camera.y}px)`;
      if(previous!==line) {
        const prev=entries.find(e=>e.block.sourceLineIndex===previous);
        if(prev){prev.box.style.opacity='0.22';for (const {node} of prev.glyphs) node.style.color = '';}
        previousGlyph=-2;previous=line;
      }
      const entry=entries.find(e=>e.block.sourceLineIndex===line);
      if(!entry){stamp.style.display='none';return}
      entry.box.style.opacity='1';
      const index = entry.glyphs.findIndex(glyph => time >= glyph.startTime && time < glyph.endTime);
      if(previousGlyph!==index){
        // 同一个词的多个字复用原版字素时间，印章只跟正在唱的字移动。
        for (const [i, glyph] of entry.glyphs.entries()) {
          glyph.node.style.color = i === index ? theme.accentColor : time < glyph.startTime ? theme.secondaryColor : theme.primaryColor;
        }
        previousGlyph=index;
        const active = entry.glyphs[index]?.node;
        if(active){
          Object.assign(stamp.style,{left:(entry.block.x+active.offsetLeft)+'px',top:(entry.block.y+active.offsetTop)+'px',width:active.offsetWidth+'px',height:entry.block.fontPx*.78+'px'});
        }
      }
      stamp.style.display=index>=0&&!overview?'block':'none';
    },
    close(){layer.remove();canvas.style.visibility='';},
  };
}
