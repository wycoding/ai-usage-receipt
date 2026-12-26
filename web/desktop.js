const originalFX = $("fx").value;
const nativeWindow = window.webkit?.messageHandlers?.receipt;
const formats = {long:"完整明细",post:"小红书图文",story:"抖音竖屏",square:"朋友圈方图"};
const fees = new Map();
let scanResult, period="30d";
const mark = $("mark").cloneNode(true);
mark.removeAttribute("id");
document.querySelector("header").prepend(mark);

function demoData(){
  // Fixed synthetic workload, shared by the offline demo and README artwork.
  // Prices below are illustrative USD per million tokens, never used for real scans.
  const models=[
    ["codex","gpt-5.4",950,[2.5,.25,0,15]],
    ["codex","gpt-5.3-codex",430,[1.75,.175,0,14]],
    ["claude","claude-sonnet-4-6",475,[3,.3,3.75,15]],
    ["claude","claude-opus-4-6",165,[5,.5,6.25,25]],
    ["workbuddy","deepseek-v4-pro",420,[1.32,.044,0,3.96]],
    ["workbuddy","glm-5.3",235,[1.4,.26,0,4.4]],
    ["opencode","minimax-m4",360,[.8,.05,0,3.1]],
    ["opencode","deepseek-v4-flash",310,[.3,.006,0,1.2]],
    ["opencode","local-model",85,null],
    ["gemini","gemini-2.5-pro",108,[1.25,.125,0,10]],
    ["gemini","gemini-2.5-flash",180,[.3,.03,0,2.5]],
    ["codebuddy","hy3",305,[.132,.033,0,.528]],
    ["kimi","kimi-k2.5",92,[.5,.15,0,2.5]],
    ["qwen","qwen3-coder",64,[.3,.1,0,1]]
  ];
  const activity=[
    1,6,9,5,12,4,0,2,6,11,4,7,9,0,2,6,8,5,
    4,8,2,0,6,7,11,9,5,2,1,7,10,4,13,8,0,2,9,6,18,8,4,0,3,6,11,7,4,9
  ];
  const rows=[], nights={};
  for(const [i,load] of activity.entries()){
    if(!load)continue;
    const date=new Date(Date.UTC(2026,10,1+i)).toISOString().slice(0,10);
    nights[date]=i%3===0 ? (load*7+i)%24 : 0;
    for(const [j,[agent,model,weight,rate]] of models.entries()){
      if(j>0 && (i*13+j*11)%23 < j)continue;
      const input=load*weight*(53+(i*31+j*17)%89);
      const read=128*Math.floor(input*(3+(i+j)%9)/128);
      const write=agent==="claude" ? Math.floor(input*.18) : 0;
      const output=Math.floor(input*(9+(i*3+j)%17)/100);
      const usd=rate ? (input*rate[0]+read*rate[1]+write*rate[2]+output*rate[3])/1e6 : null;
      rows.push({date,agent,model,input,read,write,output,usd,source:"样例"});
    }
  }
  return {rows,nights,zone:"Asia/Shanghai",generated:"2026-12-18 21:30",warnings:["样例中的用量和金额均为模拟数据，仅供演示。"]};
}

function start(report,demo=false){
  const updating=!!scanResult && !data.demo && !demo;
  const oldScroll=window.scrollY;
  const edit=$("paid").value;
  const editing=document.activeElement===$("paid");
  scanResult=report;
  data.demo=demo;
  if(demo){period="30d";fees.clear()}
  $("month").length=1;
  rebuild();
  for(const k of Object.keys(data.bills)){
    if(k!=="30d")$("month").add(new Option(k.slice(0,4)+" 年 "+Number(k.slice(5))+" 月",k));
  }
  $("loading").hidden=true;
  $("side").hidden=false;
  $("paper").hidden=false;
  $("zoom").hidden=false;
  $("fresh").hidden=!!embedded;
  const keep=Object.hasOwn(data.bills,period);
  selectPeriod(keep?period:"30d");
  if(updating && keep){
    if(editing)$("paid").value=edit;
    window.scrollTo(0,oldScroll);
    if($("audit").open){
      const top=$("audit").scrollTop;
      fillAudit();
      $("audit").scrollTop=top;
    }
  }
}

function rebuild(){
  const field=$("fx");
  const rate=field.validity.valid && Number(field.value)>0 ? field.value : p.fx||originalFX;
  const report=buildReport(scanResult,rate);
  Object.assign(p,{fx:rate,fxDate:"2026-12-18",manual:rate!==originalFX,fxSource:rate===originalFX?"内置汇率快照":"手动设置"});
  Object.assign(data,report,{pricing:p});
}

function selectPeriod(key){
  period=key;
  $("recent").classList.toggle("active",period==="30d");
  $("recent").setAttribute("aria-pressed",period==="30d");
  $("month").classList.toggle("active",period!=="30d");
  $("month").value=period==="30d"?"":period;
  $("paid").value=fees.get(period)??"";
  draw();
}

function draw(){
  const b=data.bills[period];
  design.paid=fees.get(period)??null;
  const theme=themes[design.theme];
  for(let n=1;n<=3;n++)$("desk").style.setProperty("--desk"+n,theme[n+4]);
  $("extras").hidden=design.format==="square";
  paint(b);
  const agents=new Set([...b.known,...b.partlyPriced,...b.unknown].map(r=>r.agent)).size;
  $("source").textContent=agents+" 个工具 · "+(data.demo?"模拟数据":b.active+" 天活跃");
  $("sizeText").textContent=formats[design.format]+"  ·  "+paper.width+" × "+paper.height+" px";
  $("status").textContent=data.demo?"样例数据 · 非个人用量":b.total?"仅在本机处理 · "+data.generated:"该账期没有可用记录，请切换月份";
  $("save").disabled=$("copy").disabled=!b.total;
  for(const id of ["looks","sizes"]){
    const value=id==="looks"?design.theme:design.format;
    for(const button of $(id).children)button.setAttribute("aria-pressed",button.dataset.id===value);
  }
  window.scrollTo(0,0);
}
function syncStatus(text,failed=false){
  const note=$("sync");
  note.hidden=!text;
  note.textContent=text;
  note.classList.toggle("failed",failed);
}

// BEGIN LIVE SCAN
const liveCache="/* liveCache */"==="true";
let paused=false, timer;
function schedule(){
  clearTimeout(timer);
  if(liveCache && !paused)timer=setTimeout(()=>load("poll",true),30000);
}
function busy(value){
  for(const id of ["fresh","retry","clearCache","clearRecovery","doClear"])$(id).disabled=value;
}
async function request(action){
  if(nativeWindow)return JSON.parse(await nativeWindow.postMessage({action}));
  const response=await fetch(location.pathname,{method:"POST",headers:{"X-Receipt":action}});
  if(!response.ok)throw new Error(await response.text());
  return response.json();
}
async function load(action="check",quiet=false){
  if($("fresh").disabled || $("confirmClear").open || (quiet && (paused || data.demo)))return;
  paused=false;
  const updating=scanResult && !data.demo;
  busy(true);
  if(updating){
    if(!quiet)syncStatus("上次更新 "+data.generated+" · 后台更新中");
  }else if(!quiet){
    $("notice").textContent="正在整理本机用量";
    $("message").textContent="首次扫描可能需要几十秒。下次打开将优先显示本机保存的上次账单。";
    $("loading").classList.add("busy");
    $("loading").hidden=false;
    $("recovery").hidden=true;
  }
  try{
    const result=embedded || await request(action);
    if(!result.rows.length){
      if(updating){
        $("audit").close();
        $("side").hidden=$("paper").hidden=$("zoom").hidden=true;
        $("loading").hidden=false;
        scanResult=null;
      }
      $("notice").textContent="暂时没有找到用量";
      $("message").textContent="请确认这台电脑上留有 Codex、Claude Code、OpenCode 等工具的本地用量记录。仅使用网页聊天时，可能没有可统计的日志。";
    }else{
      if(!updating || JSON.stringify(scanResult)!==JSON.stringify(result))start(result);
      syncStatus("");
      return;
    }
  }catch(e){
    if(updating){
      syncStatus("更新失败，仍显示 "+data.generated+" 的账单。"+(e instanceof TypeError?"请重新打开应用。":e.message || "可点击重扫。"),true);
      return;
    }
    $("notice").textContent="暂时无法生成账单";
    $("message").textContent=!nativeWindow && e instanceof TypeError?"本机扫描服务已停止或无法连接。请重新打开应用。":e.message;
  }finally{busy(false);schedule()}
  $("recovery").hidden=false;
  $("loading").classList.remove("busy");
  $("retry").hidden=!!embedded;
  if(scanResult)$("sample").textContent="返回上次结果";
}

// END LIVE SCAN
$("mobileEdit").onclick=()=>{
  const open=$("settings").classList.toggle("open");
  $("mobileEdit").setAttribute("aria-expanded",open);
  $("mobileEdit").textContent=open?"收起设置":"样式与设置";
};
$("recent").onclick=()=>selectPeriod("30d");
$("month").onchange=e=>selectPeriod(e.target.value);
for(const btn of $("looks").children)btn.onclick=()=>{design.theme=btn.dataset.id;draw()};
for(const btn of $("sizes").children)btn.onclick=()=>{design.format=btn.dataset.id;draw()};
$("extra").onchange=e=>{design.extra=e.target.checked;draw()};
$("paid").onchange=e=>{
  const el=e.target;
  if(!el.validity.valid){
    el.value=fees.get(period)??"";
    $("status").textContent="订阅金额应为非负数，最多两位小数";
    return;
  }
  if(el.value==="")fees.delete(period);else fees.set(period,el.value);
  draw();
};
$("fx").onchange=e=>{
  const el=e.target;
  if(!el.validity.valid || !el.value || Number(el.value)<=0){
    el.value=p.fx;
    $("status").textContent="汇率应大于 0 且不超过 100";
    return;
  }
  el.value=Number(el.value).toFixed(8).replace(/0+$/,"").replace(/\.$/,"");
  rebuild();
  draw();
};
// BEGIN LIVE SCAN
$("fresh").onclick=$("retry").onclick=()=>load("scan");
$("clearCache").hidden=$("clearRecovery").hidden=!liveCache;
$("clearCache").onclick=$("clearRecovery").onclick=()=>{
  clearTimeout(timer);
  $("confirmClear").showModal();
};
$("cancelClear").onclick=()=>$("confirmClear").close();
$("confirmClear").onclose=schedule;
$("doClear").onclick=async()=>{
  busy(true);
  paused=true;
  let message="缓存已清除。重扫或重开后会重新统计。", failed=false;
  try{await request("clear")}
  catch(e){failed=true;paused=false;message=e.message || "清除失败，请稍后重试。"}
  finally{
    $("confirmClear").close();
    $("audit").close();
    busy(false);
    if(scanResult)syncStatus(message,failed);
    else $("message").textContent=message;
    schedule();
  }
};
$("sample").onclick=()=>scanResult?start(scanResult,data.demo):start(demoData(),true);
// END LIVE SCAN
function fillAudit(){
  audit(data.bills[period]);
  if(data.demo)return;
  const note=document.createElement("p");
  note.textContent="本地离线价目表取自 2026-12-19 的 LiteLLM、models.dev 和 OpenRouter 公开目录。已排除无法在目录中找到准确名称的型号。";
  $("tables").append(note);
}
$("details").onclick=()=>{
  fillAudit();
  $("audit").showModal();$("audit").scrollTop=0;
};
$("close").onclick=()=>$("audit").close();
$("audit").onclick=e=>{if(e.target===$("audit"))$("audit").close()};
$("zoom").onclick=paper.onclick=()=>{
  if(innerWidth<=760)return;
  $("zoom").textContent=paper.classList.toggle("fit")?"＋　放大查看":"⤢　查看全票";
  window.scrollTo(0,0);
};
function photo(){
  const uri=imageData();
  if(!uri.startsWith("data:image/png"))throw new Error("图片过长，请选择其他尺寸");
  return uri;
}
$("save").onclick=async()=>{
  try{
    const name=(data.demo?"样例-":"")+"AI消费小票-"+period+"-"+data.bills[period].last+"-"+design.format+".png";
    const uri=photo();
    if(nativeWindow){
      const saved=await nativeWindow.postMessage({action:"save",name,png:uri.split(",")[1]});
      $("status").textContent=saved?"已保存 PNG · "+paper.width+" × "+paper.height+" px":"已取消保存";
      return;
    }
    const link=document.createElement("a");
    link.href=uri;
    link.download=name;
    link.click();
    $("status").textContent="已请求保存 · "+paper.width+" × "+paper.height+" px";
  }catch(e){$("status").textContent=e.message}
};
$("copy").onclick=async()=>{
  try{
    const png=photo().split(",")[1];
    if(nativeWindow){
      await nativeWindow.postMessage({action:"copy",png});
    }else{
      const bytes=Uint8Array.from(atob(png),c=>c.charCodeAt(0));
      await navigator.clipboard.write([new ClipboardItem({"image/png":new Blob([bytes],{type:"image/png"})})]);
    }
    $("status").textContent="图片已复制，可直接粘贴分享";
  }catch(e){$("status").textContent=nativeWindow?e.message:"浏览器未允许复制，请点「保存 PNG」"}
};
// HTML exports are immutable. Only the live app refreshes in the background.
if(!embedded && previous?.rows?.length){
  start(previous);
}
load();
