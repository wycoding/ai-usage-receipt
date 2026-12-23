"use strict";
const $ = id => document.getElementById(id);
const paper = $("paper");
const money = (value, unit = "¥") => value == null ? "缺失" : unit + Number(value).toLocaleString("en-US", {minimumFractionDigits:2, maximumFractionDigits:2});
const num = n => n == null ? "—" : n.toLocaleString("en-US");
const names = {
  codex:"Codex", claude:"Claude Code", workbuddy:"WorkBuddy", opencode:"OpenCode",
  gemini:"Gemini CLI", codebuddy:"CodeBuddy", kimi:"Kimi Code", qwen:"Qwen Code",
  zcode:"ZCode", dsh:"DSH", mimo:"MiMo"
};
const nameOf = id => Object.hasOwn(names,id) ? names[id] : id;
let ink = "#272523", muted = "#68655e", red = "#b4412e";
const design = {theme:"paper",format:"long",paid:null,extra:true};
const themes={
  paper:["#272523","#68655e","#b4412e","#faf7ef","#f5f1e8","#becad7","#e5d3c8","#b3b8be"],
  mart:["#124e40","#3c6859","#d95629","#fefff6","#eef4e7","#82b8a5","#d8e2ca","#97b7a5"],
  market:["#33333d","#62626e","#c13925","#fffdf3","#f8f4e2","#f1ba63","#ffe2a7","#dca475"],
  retro:["#3b372e","#756143","#943b27","#f6e6bc","#ecdaa8","#b2a18d","#d4c2aa","#afa395"]
};
function setDesign(){
  [ink,muted,red]=themes[design.theme];
}
function zoneLabel(){
  return !data.zone || data.zone==="Asia/Shanghai" ? "上海" : data.zone;
}
function paidAmount(){
  return design.paid==null ? null : Number(design.paid);
}
function comparison(b) {
  const paid=paidAmount();
  return money(paid)+(paid && b.cny!=null ? " · 估价为 "+(Number(b.cny)/paid).toFixed(1)+" 倍" : "");
}
const W = 560, scale = 2, L = 59, R = W-L, C = W/2, topEdge = 32, edge = 26;
const mono = 'Menlo, "SFMono-Regular", Consolas, "Liberation Mono", monospace';
const sans = '"PingFang SC", "Microsoft YaHei", sans-serif';
const p = data.pricing;
function amount(item) {
  const value = p.fx ? item.cny : item.usd;
  const symbol = p.fx ? "¥" : "$";
  if (Number(item.usd)>0 && Number(value)<.005) return "<"+symbol+"0.01";
  return money(value,symbol);
}
const dateText = s => s.replaceAll("-",".");
const icons = {
  codex:["011111110","110000011","101000001","100100001","101001101","110000011","011111110"],
  claude:["001010010","101010100","011111011","111111110","001111111","011010010","100010100"],
  workbuddy:["000111000","011111110","110000011","110101011","110000011","011111110","001101100"],
  opencode:["011111110","110000011","110000011","110011111","110011111","110000011","011111110"],
  gemini:["000010000","000111000","001111100","111111111","001111100","000111000","000010000"],
  kimi:["110000110","110011000","110110000","111100000","110110000","110011000","110000110"],
  qwen:["001111100","011000110","110000011","110000011","110011011","011001110","001111011"],
  zcode:["111111110","000011100","000111000","001110000","011100000","111111110","000000000"],
  codebuddy:["001101100","011000110","110000011","110000011","110000011","011000110","001101100"],
  generic:["000111000","001111100","011101110","111000111","011101110","001111100","000111000"],
  spark:["000010000","010010010","001111100","111111111","001111100","010010010","000010000"]
};

// The barcode encodes the two calendar dates, with no account or session ID.
function barcode(ctx, digits, x, y, width) {
  const patterns = ["00110","10001","01001","11000","00101","10100","01100","00011","10010","01010"];
  let widths = [1,1,1,1];
  for(let i=0; i<digits.length; i+=2){
    const a = patterns[digits[i]], b = patterns[digits[i+1]];
    for(let j=0;j<5;j++) widths.push(+a[j]+1,+b[j]+1);
  }
  widths.push(2,1,1);
  const unit = width / widths.reduce((a,b)=>a+b);
  ctx.fillStyle = ink;
  widths.forEach((v,i) => {
    if(i%2===0)ctx.fillRect(Math.round(x*2)/2,y,Math.round((x+v*unit)*2)/2-Math.round(x*2)/2,36);
    x += v*unit;
  });
}

function contents(ctx, b) {
  let y = topEdge+51;
  function text(value, x, cy, size=18, align="left", weight=400, color=ink, max=R-L, family=mono) {
    ctx.save();
    ctx.font = weight+" "+size+"px "+family+", "+sans;
    ctx.fillStyle = color;
    ctx.textAlign = align;
    ctx.textBaseline = "middle";
    ctx.fillText(String(value),x,cy,max);
    ctx.restore();
  }
  function center(s,size,weight=400,color=ink,face=mono) {
    text(s,C,y,size,"center",weight,color,R-L,face);
  }
  function pair(left,right,size=18,weight=400,color=ink) {
    text(left,L,y,size,"left",weight,color,184);
    text(right,R,y,size,"right",weight,color,278);
  }
  function dash() {
    ctx.save();
    ctx.strokeStyle = "#969187";
    ctx.lineWidth = 1.2;
    ctx.setLineDash([6,5]);
    ctx.beginPath();ctx.moveTo(L,y);ctx.lineTo(R,y);ctx.stroke();
    ctx.restore();
  }
  function modelText(value,x,width,size){
    // Keep long provider-qualified model IDs legible on narrow paper.
    const limit=Math.floor(width/(size*.55));
    while(value.length>limit){
      const split=Math.max(value.lastIndexOf("-",limit-1),value.lastIndexOf("/",limit-1));
      const n=split>limit/2?split+1:limit;
      text(value.slice(0,n),x,y,size,"left",400,ink,width);
      value=value.slice(n);
      y+=size+4;
    }
    text(value,x,y,size,"left",400,ink,width);
  }
  function pixel(key,x,cy,unit=2.6,color=ink){
    ctx.fillStyle=color;
    const bitmap=Object.hasOwn(icons,key)?icons[key]:icons.generic;
    bitmap.forEach((line,i)=>[...line].forEach((bit,j)=>{
      if(bit==="1")ctx.fillRect(x+unit*j,cy+unit*(i-3.5),unit+.15,unit+.15);
    }));
  }
  heading(ctx,y);
  y+=48;
  pair("账期",dateText(b.first)+" – "+dateText(b.last),17);
  y+=27;
  pair("生成时间",dateText(data.generated)+"  "+zoneLabel(),17);
  y+=25;dash();y+=29;
  center("A P I  费 用 估 算"+(p.fx ? "" : " · USD"),17,500);
  y+=52;
  center(b.usd == null ? "暂无可计价记录" : amount(b),b.usd == null?36:65,800);
  y+=46;
  center((b.partial?"部分记录计价不完整":b.unpriced?"仅含已计价用量":"按记录折算")+" · 非实际支付",16,400,muted);
  y+=27;dash();y+=28;

  const metrics = [
    [L,"left","活跃天数",b.gaps===b.days.length?"缺失":b.active+" / "+b.days.length+" 天"],
    [C,"center","期内连续使用",b.streak==null?"缺失":b.streak+" 天"],
    [R,"right","活跃日均",p.fx ? money(b.average) : b.usd==null?"缺失":money(Number(b.usd)/b.active,"$")]
  ];
  for(const [x,align,label,value] of metrics) {
    text(label,x,y,16,align,400,muted);
    text(value,x,y+28,21,align,700,ink,145);
  }

  y+=102;
  const peak = Math.max(...b.days.map(day=>day.total));
  const step = (R-L+4)/b.days.length;
  b.days.forEach((d,i)=>{
    const x = L+step*i, height = d.total ? Math.max(3,Math.round(d.total/peak*50)) : 2;
    ctx.fillStyle = !d.total ? "#cdc7bb" : d.total===peak ? red : ink;
    ctx.fillRect(x,y-height,step-4,height);
  });
  y+=18;
  const caption = b.gaps ? "每日 Token · "+b.gaps+" 天缺记录" : "每日 Token";
  center(caption,15,400,muted);
  text(dateText(b.first).slice(5),L,y,15,"left",400,muted);
  text(dateText(b.last).slice(5),R,y,15,"right",400,muted);
  y+=26;dash();y+=28;
  if(b.peakDay && design.extra){
    pair("用量最高日",dateText(b.peakDay)+" · "+compact(b.peakTokens),17);
    y+=29;pair("用量最多的模型",b.topModel,17);
    if(b.nightMessages!=null){y+=29;pair("深夜记录",num(b.nightMessages)+" 条 · 00–05 时",17)}
    y+=25;dash();y+=28;
  }
  if(paidAmount()!=null){
    pair("本期订阅实付",money(paidAmount()),18,700);
    y+=27;
    center("手动录入"+(paidAmount()&&b.cny!=null ? " · 已计价部分约为实付的 "+(Number(b.cny)/paidAmount()).toFixed(1)+" 倍" : ""),15,400,muted);
    y+=25;dash();y+=28;
  }

  for(const groups of [b.known,b.partlyPriced]) {
    if(!groups.length)continue;
    pair(groups===b.known?"工具 / 模型":"部分计价 · 仅列已知金额","估算金额 ("+(p.fx?"CNY":"USD")+")",16,400,muted);
    for(const group of groups){
      y+=37;
      pixel(group.agent,L,y);
      text(nameOf(group.agent),L+35,y,22,"left",700,ink,220);
      text(amount(group),R,y,22,"right",700,ink,200);
      group.models.forEach(m=>{
        y+=30;
        ctx.fillStyle=muted;
        ctx.fillRect(L+11,y-2,4,4);
        const value = amount(m);
        const width = Math.min(170,value.length*11);
        modelText(m.model,L+35,R-L-48-width,18);
        text(value,R,y,18,"right",400,ink,170);
      });
      y+=6;
    }
    y+=22;dash();y+=28;
  }
  if(b.unknown.length) {
    pair(b.partial?"完全未计价的记录":"未计价用量",num(b.unpriced)+" Token",18,700);
    for(const group of b.unknown){
      for(const model of group.models) {
        y+=29;
        const label=nameOf(group.agent)+" / "+model.model;
        if(label.length>36) {
          text(nameOf(group.agent),L,y,16,"left",500);
          y+=24;
          modelText(model.model,L+16,290,16);
        } else {
          text(label,L,y,16,"left",400,ink,310);
        }
        text(num(model.total),R,y,16,"right",400,ink,120);
      }
    }
    y+=25;dash();y+=29;
  }
  pair("Token 总量",b.gaps===b.days.length ? "缺失" : num(b.total),21,700);
  const fields = [
    ["普通输入",b.input],["缓存读取",b.read],["缓存写入",b.write],["输出（含推理）",b.output]
  ];
  for(const [label,n] of fields) {
    y+=29;
    pair(label,b.total ? num(n) : "缺失");
  }
  y+=29;
  const input = b.input+b.read+b.write;
  pair("缓存命中率",input ? (b.read/input*100).toFixed(2)+"%" : "缺失");
  y+=25;dash();y+=28;
  if (b.usd != null) {
    center("USD "+Number(b.usd).toFixed(4)+(p.fx?"  ×  "+p.fx+"  CNY/USD":" · 缺少人民币汇率"),16,500);
    y+=25;
    center((p.fx?(p.manual?"手动汇率":"汇率日期 "+dateText(p.fxDate))+" · ":"")+(data.demo?"模拟数据 · 仅供体验":"本机用量估算"),15,400,muted);
  } else {
    center(b.total ? "未找到可用价格" : "账期内暂无可用记录",16,400,muted);
  }
  y+=31;
  const dates=(b.first+b.last).replaceAll("-","");
  barcode(ctx,dates,C-116,y,232);
  y+=53;
  center(dates.slice(0,8)+"   "+dates.slice(8),14,500);
  return y+36;
}

function compact(n){
  if(n>=100000000)return (n/100000000).toFixed(2)+" 亿";
  if(n>=10000)return (n/10000).toFixed(2)+" 万";
  return num(n);
}

function heading(ctx,y){
  ctx.save();
  const theme=design.theme;
  ctx.textAlign="center";ctx.textBaseline="middle";
  if(theme==="mart"){
    ctx.fillStyle=ink;ctx.fillRect(L,y-27,R-L,54);
    ctx.fillStyle=red;ctx.fillRect(L,y+27,R-L,5);
    ctx.fillStyle="#fffdf3";
  }else if(theme==="market"){
    ctx.fillStyle=red;
    for(let i=0;i<6;i++){
      ctx.fillRect(L+i*9,y-21,4,42);ctx.fillRect(R-i*9-4,y-21,4,42);
    }
  }else if(theme==="retro"){
    ctx.fillStyle=red;ctx.strokeStyle=red;ctx.lineWidth=1.5;
    for(let inset of [0,4])ctx.strokeRect(L+inset,y-30+inset,R-L-2*inset,60-2*inset);
  }else{
    ctx.fillStyle=ink;
    for(const x of [C-152,C+126])icons.spark.forEach((line,i)=>[...line].forEach((c,j)=>{
      if(c==="1")ctx.fillRect(x+j*2.8,y+(i-3.5)*2.8,3,3);
    }));
  }
  ctx.font='800 37px '+(theme==="retro"?'"Songti SC", SimSun, serif':sans);
  ctx.fillText(data.demo?"样例 · AI 账单":"AI 消费小票",C,y,244);
  ctx.restore();
}

function poster(ctx,b,h){
  const square=h===540, tall=h===960;
  function text(s,x,y,size=17,weight=500,color=ink,align="center",width=R-L){
    ctx.fillStyle=color;ctx.textAlign=align;ctx.textBaseline="middle";
    ctx.font=weight+" "+size+"px "+mono+", "+sans;
    ctx.fillText(s,x,y,width);
  }
  function row(label,value,y,size=18){
    text(label,L,y,size,500,muted,"left",152);
    text(value,R,y,size,700,ink,"right",280);
  }
  function line(y){
    ctx.save();ctx.setLineDash([6,5]);ctx.strokeStyle=muted;ctx.globalAlpha=.65;
    ctx.beginPath();ctx.moveTo(L,y);ctx.lineTo(R,y);ctx.stroke();ctx.restore();
  }
  heading(ctx,86);
  text(dateText(b.first)+" — "+dateText(b.last),C,136,17,500,muted);
  line(158);
  text(b.cny!=null?"API 估价 · 非实际支付":"暂无可计价记录",C,187,17);
  text(b.cny!=null?amount(b):"—",C,235,64,800);
  text(b.partial?"部分记录缺价，未计价量无法精确拆分":"未计价 "+num(b.unpriced)+" Token",C,281,16,400,muted);
  line(304);
  row("Token 总量",num(b.total),336,21);
  row("活跃天数",b.active+" / "+b.days.length+" 天",371);
  row("期内连续使用",b.streak==null?"缺失":b.streak+" 天",404);
  if(!square){
    const step=(R-L+4)/b.days.length;
    b.days.forEach((d,i)=>{
      const n=d.total?Math.max(3,d.total/b.peakTokens*48):2;
      ctx.fillStyle=!d.total?"#c8c5bd":d.total===b.peakTokens?red:ink;
      ctx.fillRect(L+step*i,481-n,step-4,n);
    });
    if(design.extra && b.peakDay){
      row("最高日",dateText(b.peakDay)+" · "+compact(b.peakTokens),511,17);
      row("常用模型",b.topModel,542,17);
      if(b.nightMessages!=null)row("深夜记录",num(b.nightMessages)+" 条 · 00–05 时",573,17);
    }else{
      row("普通输入",num(b.input),511,17);row("缓存读写",num(b.read+b.write),542,17);
      row("输出",num(b.output),573,17);
    }
  }
  if(tall){
    line(604);
    text("按用量排名  /  TOP 3",L,634,16,500,muted,"left");
    const agents=new Map();
    for(const g of [...b.known,...b.partlyPriced,...b.unknown])agents.set(g.agent,(agents.get(g.agent)??0)+g.total);
    [...agents].sort((a,b)=>b[1]-a[1]).slice(0,3).forEach(([id,n],i)=>row(nameOf(id),num(n),672+i*38,20));
    line(782);barcode(ctx,(b.first+b.last).replaceAll("-",""),C-116,805,232);
  }
  const hint=paidAmount()!=null?"订阅实付（手填） "+comparison(b):"1 USD = "+p.fx+" CNY · "+(p.manual?"手动汇率":dateText(p.fxDate));
  text(hint,C,h-76,15,500,muted);
}

function paperPath(ctx,bottom) {
  ctx.beginPath();
  ctx.moveTo(edge,topEdge);ctx.lineTo(W-edge,topEdge);ctx.lineTo(W-edge,bottom);
  const step=(W-2*edge)/42;
  for(let i=0;i<42;i++){
    ctx.lineTo(W-edge-step*(i+.5),bottom-6);
    ctx.lineTo(W-edge-step*(i+1),bottom);
  }
  ctx.closePath();
}

function grain(ctx) {
  const {width:w,height:h}=ctx.canvas;
  const pixels=ctx.getImageData(0,0,w,h), a=pixels.data;
  let seed=17847;
  for(let k=0;k<a.length;k+=4){
    seed=(Math.imul(1664525,seed)+1013904223)>>>0;
    const noise=seed>>>30 ? 0 : ((seed>>>27)&7)*2-7;
    a[k]+=noise;a[k+1]+=noise;a[k+2]+=noise;
  }
  ctx.putImageData(pixels,0,0);
}

function paint(b) {
  setDesign();
  const theme=themes[design.theme];
  const ctx=paper.getContext("2d");
  const h=({square:540,post:675,story:960})[design.format];
  const bottom=h?h-36:contents(ctx,b);
  paper.width=(h?540:W)*scale;
  paper.height=(h||bottom+42)*scale;
  ctx.scale(scale,scale);
  if(h)ctx.translate(-10,0);
  paperPath(ctx,bottom);
  ctx.save();
  ctx.shadowColor="rgba(52,36,25,.22)";
  ctx.shadowBlur=34;
  ctx.shadowOffsetY=16;
  ctx.fillStyle=theme[3];
  ctx.fill();
  ctx.restore();
  const g=ctx.createLinearGradient(edge,0,W-edge,0);
  g.addColorStop(0,theme[4]);g.addColorStop(.08,theme[3]);
  g.addColorStop(.93,theme[3]);g.addColorStop(1,theme[4]);
  ctx.fillStyle=g;ctx.fill();
  if(h)poster(ctx,b,h);else contents(ctx,b);
  grain(ctx);
  paper.setAttribute("aria-label",b.first+" 至 "+b.last+"，"+num(b.total)+" Token，API 估算 "+amount(b)+"，核对明细中有文字数据。");
}

// Export the original bitmap on a full-height backdrop, independent of scroll and viewport.
function imageData(){
  const c=document.createElement("canvas");
  c.width=paper.width;c.height=paper.height;
  const ctx=c.getContext("2d");
  const bg=ctx.createLinearGradient(0,0,c.width*.6,c.height);
  const theme=themes[design.theme];
  bg.addColorStop(0,theme[5]);bg.addColorStop(.44,theme[6]);bg.addColorStop(1,theme[7]);
  ctx.fillStyle=bg;ctx.fillRect(0,0,c.width,c.height);
  const glow=ctx.createRadialGradient(0,c.height*.5,0,0,c.height*.5,c.width);
  glow.addColorStop(0,"#f0d6bfac");glow.addColorStop(1,"#e9d8d000");
  ctx.fillStyle=glow;ctx.fillRect(0,0,c.width,c.height);
  grain(ctx);
  ctx.drawImage(paper,0,0);
  return c.toDataURL("image/png");
}

function audit(b){
  const body=$("tables");
  body.replaceChildren();
  function add(tag,content,parent=body) {
    const el=document.createElement(tag);el.textContent=content;parent.append(el);return el;
  }
  function table(head,rows){
    const wrap=add("div","");wrap.className="table";
    const t=add("table","",wrap);
    for(const [i,row] of [head,...rows].entries()){
      const tr=add("tr","",t);
      row.forEach(cell=>add(i?"td":"th",cell,tr));
    }
  }
  add("p",b.first+" 至 "+b.last+" · "+zoneLabel()+" · "+data.generated+" 生成");
  for(const warning of data.warnings)add("p",warning);
  add("h3","计价与覆盖范围");
  add("p",(data.demo?"样例共模拟 ":"本机共记录 ")+num(b.total)+" Token，完全未计价的记录共 "+num(b.unpriced)+" Token。已知部分合计 "+(b.usd==null?"缺失":"USD "+Number(b.usd).toFixed(6))+"，折合 "+money(b.cny)+"。这份估算不含订阅账单或付款记录。");
  add("p",p.fx?p.fxSource+" · "+p.fxDate+" · 1 USD = "+p.fx+" CNY，所有账期统一使用此汇率。":"缺少人民币汇率，保留美元估算。");
  if(b.partial)add("p","部分计价的记录共 "+num(b.partial)+" Token，无法精确拆分其中缺价的用量。金额只含已知部分。");
  add("p",data.demo?"样例采用虚构的用量和演示费率，未读取本机日志。":"Tokscale 4.26.1 离线统计。采用引擎提供的正数美元费用，并核对内置价格表的模型名称。无对应型号、金额为零或缺价的用量单列。含缓存、长上下文分档等规则，手填订阅仅供比较。");
  add("p","活跃日指有正用量的日期。连续天数从期末向前数到首个无用量或缺记录日，限本期。日均为已计价金额除以活跃天数。");
  add("h3","按客户端和模型核对");
  const rows=[];
  for(const group of [...b.known,...b.partlyPriced,...b.unknown])for(const m of group.models){
    rows.push([nameOf(group.agent)+" / "+m.model+(m.partial?"（部分计价）":""),...["input","read","write","output","total"].map(key=>num(m[key])),m.usd==null?"未计价":Number(m.usd).toFixed(8),m.cny??"—"]);
  }
  table(["客户端 / 模型","普通输入","缓存读","缓存写","输出","总量","USD","CNY"],rows);
  add("p","缓存命中率按缓存读取量除以全部输入计算。普通输入已扣除缓存读取和写入，推理计入输出。");
  add("h3","每日记录 · "+zoneLabel());
  add("p",data.demo?"日期与深夜消息数均为模拟数据。":"深夜记录为当地时间 00:00 至 04:59 的消息数，不代表请求次数。跨午夜的用量沿用引擎的日期分组。");
  table(["日期","总量","已知金额 CNY","工具"],b.days.map(d=>[d.day,d.total?num(d.total):"—",(d.cny??"—")+(d.partial?"（部分）":""),Object.keys(d.clients).map(nameOf).join("、")||"—"]));
}
