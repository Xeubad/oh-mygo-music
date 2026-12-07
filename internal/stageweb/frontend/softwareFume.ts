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
    const words=block.line.words.map(word=>{
      const el=document.createElement('span');el.textContent=word.text;box.append(el);return el;
    });
    if(!words.length)box.textContent=block.line.fullText;
    page.append(box);
    return {box,words,block};
  });
  page.append(stamp);
  parent.append(layer);canvas.style.visibility='hidden';
  let previous=-2,previousWord=-2;
  return {
    draw(camera:{x:number;y:number;scale:number},w:number,h:number,time:number,line:number,overview:boolean) {
      page.style.transform=`translate(${w/2}px,${h/2}px) scale(${camera.scale}) translate(${-camera.x}px,${-camera.y}px)`;
      if(previous!==line) {
        const prev=entries.find(e=>e.block.sourceLineIndex===previous);
        if(prev){prev.box.style.opacity='0.22';for(const word of prev.words)word.style.color='';}
        previousWord=-2;previous=line;
      }
      const entry=entries.find(e=>e.block.sourceLineIndex===line);
      if(!entry){stamp.style.display='none';return}
      entry.box.style.opacity='1';
      const index=entry.block.line.words.findIndex(word=>time>=word.startTime && time<word.endTime);
      if(previousWord!==index){
        for(let i=0;i<entry.words.length;i++)entry.words[i].style.color=i===index?theme.accentColor:i>index&&index>=0?theme.secondaryColor:theme.primaryColor;
        previousWord=index;
        const active=entry.words[index];
        if(active){
          Object.assign(stamp.style,{left:(entry.block.x+active.offsetLeft)+'px',top:(entry.block.y+active.offsetTop)+'px',width:active.offsetWidth+'px',height:entry.block.fontPx*.78+'px'});
        }
      }
      stamp.style.display=index>=0&&!overview?'block':'none';
    },
    close(){layer.remove();canvas.style.visibility='';},
  };
}
