'use strict'
const $=id=>document.getElementById(id), show=(id,yes=true)=>$(id).hidden=!yes, txt=(id,value)=>$(id).textContent=value
const harmony=globalThis.NearHarmony
const mode=harmony?harmony.key:document.documentElement.dataset.mode,pc=mode==='pc', side=pc?'pc':'mobile'
const paths={
 swap:'M4 8h16l-4-4 M20 16H4l4 4', monitor:'M4 4h16q2 0 2 2v10H2V6q0-2 2-2 M12 16v4 M8 20h8',
 help:'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0 M9 9a3 3 0 1 1 4 3q-1 0-1 2 M12 17h.01',
 power:'M12 2v10 M6 5a9 9 0 1 0 12 0',wifi:'M2 8q10-9 20 0 M5 12q7-7 14 0 M8.5 15.5q3.5-3.5 7 0 M12 19h.01',
 refresh:'M21 4v6h-6 M3 20v-6h6 M20 10A8 8 0 0 0 5 7 M4 14a8 8 0 0 0 15 3',
 qr:'M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h3v3h4v4 M14 18v3h3 M21 14h.01',
 phone:'M7 2h10q2 0 2 2v16q0 2-2 2H7q-2 0-2-2V4q0-2 2-2 M11 18h2',
 folder:'M2 8V6q0-2 2-2h5l3 3h8q2 0 2 2v9q0 2-2 2H4q-2 0-2-2z M2 10h20',
 arrow:'M9 5l7 7-7 7',send:'M3 10l18-7-7 18-4-7z M10 14 21 3',
 inbox:'M3 13l4-9h10l4 9v6q0 1-1 1H4q-1 0-1-1z M3 13h5l2 3h4l2-3h5',
 file:'M6 2h8l5 5v15H5V2z M14 2v6h5 M9 12h6 M9 16h4',
 text:'M4 5h16 M4 10h16 M4 15h11 M4 20h6',remove:'M6 6l12 12M6 18 18 6'
}
const icon=name=>'<svg viewBox="0 0 24 24" aria-hidden="true"><path d="'+paths[name]+'"/></svg>'
document.querySelectorAll('[data-i]').forEach(i=>i.innerHTML=icon(i.dataset.i))
let latest,closed=false,waiting=false,page='files',filter='all',busy=false,aborted=false,flash,signature=''
let shared,client,check,token,miss=0
const enc=new TextEncoder,dec=new TextDecoder,hex=buf=>Array.from(buf,n=>n.toString(16).padStart(2,'0')).join(''),unhex=s=>new Uint8Array(s.match(/../g).map(k=>parseInt(k,16)))
const frag=location.hash.slice(1)
if(!harmony)history.replaceState(null,'',location.pathname)
function toast(s){txt('toast',s);show('toast');clearTimeout(flash);flash=setTimeout(()=>show('toast',false),3800)}
function failure(e){toast(e.message||String(e))}
function bind(id,fn){$(id).onclick=async()=>{try{await fn()}catch(e){failure(e)}}}
function ask(title,body,label){
 return new Promise(resolve=>{
  txt('dialogTitle',title);txt('dialogText',body);txt('ok',label||'知道了');show('back',!!label)
  const d=$('dialog');d.returnValue='';d.onclose=()=>resolve(d.returnValue==='yes')
  $('ok').onclick=()=>d.close('yes');$('back').onclick=()=>d.close('');d.showModal()
 })
}
function end(message){
 closed=true;latest=null;if(!harmony)sessionStorage.clear();shown='';if(slideURL)URL.revokeObjectURL(slideURL);if(picture)URL.revokeObjectURL(picture);show('grid',false);show('warning',false);show('stage',false);show('welcome');show('join',false);show('exit',false)
 txt('greet','连接已结束');txt('hello',message);txt('verify','');badge('已断开');$('frame').removeAttribute('src');$('items').replaceChildren()
}
function badge(s,live=false){txt('status',s);$('status').classList.toggle('live',live)}
function hello(s){show('welcome');show('grid',false);txt('hello',s)}
async function api(op,opts={},data=new Uint8Array()){
 if(closed)throw Error('本次会话已结束')
 const head=enc.encode(JSON.stringify({op,...opts})+'\n'),headers={'X-NearLink':'1'}
 let body=new Uint8Array(head.length+data.length),nonce
 body.set(head);body.set(data,head.length)
 if(pc)headers.Authorization=token
 else{
  headers['X-Peer']=client
  nonce=nacl.randomBytes(24);nonce[0]=0
  const cipher=nacl.secretbox(body,nonce,shared)
  body=new Uint8Array(24+cipher.length);body.set(nonce);body.set(cipher,24)
 }
 const ac=new AbortController(),timeout=setTimeout(()=>ac.abort(),op==='state'||op==='frame'?8000:60000)
 let res,buf
 try{if(harmony){const reply=await harmony.request(client,body);res=reply;buf=reply.bytes}else{res=await fetch('/api',{method:'POST',headers,body,signal:ac.signal,cache:'no-store',keepalive:op==='suspend'});buf=new Uint8Array(await res.arrayBuffer())}}
 catch(e){throw Error('连接中断，请检查 Wi-Fi 或热点')}
 finally{clearTimeout(timeout)}
 if(res.status===403||res.status===409){
  end(pc?'请重新打开近连。':res.status===409?'电脑正在连接其他设备，请先断开原设备。':'配对已失效，请重新扫描电脑上的二维码。')
  throw Error('会话不可用')
 }
 if(!res.ok)throw Error('请求失败 '+res.status)
 if(!pc){nonce[0]=1;buf=nacl.secretbox.open(buf,nonce,shared);if(!buf)throw Error('消息校验失败')}
 const at=buf.indexOf(10),m=JSON.parse(dec.decode(buf.subarray(0,at)))
 if(m&&m.error)throw Error(m.error)
 return op==='frame'||op==='get'?{m,bytes:buf.subarray(at+1)}:m
}
function pageTo(key){
 page=key;show('controls',key==='control');show('transfer',key!=='control')
 $('deskTab').classList.toggle('active',page==='files');$('controlTab').classList.toggle('active',page==='control')
 if(!pc)loopFrame()
}
bind('deskTab',()=>pageTo('files'));bind('controlTab',()=>pageTo('control'))
bind('help',()=>ask('使用近连','① 选择 Wi-Fi / 热点、USB 或蓝牙。按连接卡片的提示选好网卡并生成二维码。安卓 USB 直连不需要 Wi-Fi。\n\n② 用手机系统浏览器打开扫码地址，请求连接，核对数字后在电脑允许。一次连接一台手机。\n\n③ 可发送文件和文字。电脑收到的文件自动保存。手机请点「保存」，大文件需要足够浏览器内存。\n\n④ 控制电脑需单独授权。按住 Ctrl + Shift + F12 一秒可紧急停止。\n\n网页入口使用 HTTP，传输内容由应用加密。只使用可信网络。若无法连接，请检查网络隔离、代理和 Windows 防火墙的专用网络权限。'))
bind('exit',async()=>{
 if(pc){if(!await ask('退出近连？','将关闭投屏和局域网连接，清空本次临时共享。电脑已收到的文件会保留。','退出'))return;await api('exit');end('服务已停止，可以关闭此页。')}
 else{if(waiting&& !await ask('断开电脑？','将结束本次共享和控制。','断开'))return;if(waiting)await api('leave');end('请关闭此页面。')}
})
let transport='wifi'
function choose(kind){
 transport=kind
 for(const k of ['wifi','usb','bt']){
  show(k+'Guide',k===kind);$(k).classList.toggle('active',kind===k)
 }
 txt('netLabel',kind==='usb'?'USB 共享网卡':kind==='bt'?'蓝牙 PAN 网卡':'本机网络')
 return networks()
}
for(const k of ['wifi','usb','bt'])bind(k,()=>choose(k))
bind('btSettings',()=>api('btSettings'));bind('btFiles',()=>api('btFiles'))
bind('usbScan',()=>scanDevices('usbList'))
bind('direct',async()=>{
 if(!$('usbList').value)await scanDevices('usbList')
 if(!$('usbList').value)return
 $('direct').disabled=true
 try{await api('usb',{id:$('usbList').value});await poll()}finally{$('direct').disabled=false}
})
async function networks(){
 $('start').disabled=true
 const active=transport,all=await api('networks')
 if(active!==transport)return
 const list=all.filter(n=>transport==='wifi'?!n.Kind:transport==='usb'?n.Kind==='usb'||(!n.Kind&&/以太网|ethernet/i.test(n.Name)&&!/vethernet|virtual/i.test(n.Name)):n.Kind==='bt').sort((a,b)=>Number(b.Kind===transport)-Number(a.Kind===transport)),sel=$('netlist'),old=sel.value
 sel.replaceChildren(...list.map(n=>new Option(n.Name+' · '+n.IP,n.IP)))
 if(list.some(n=>n.IP===old))sel.value=old
 if(!list.length)sel.add(new Option(transport==='bt'?'尚未加入蓝牙 PAN':transport==='usb'?'未发现共享网卡':'请连接 Wi-Fi 或热点',''))
 $('start').disabled=!sel.value
}
bind('refresh',networks)
bind('start',async()=>{$('start').disabled=true;try{await api('start',{ip:$('netlist').value});await poll()}finally{$('start').disabled=!$('netlist').value}})
bind('stop',async()=>{if(latest.peer&&!await ask('关闭局域网连接？','断开手机并清空临时共享，已收到的文件保留。','关闭'))return;await api('stop');await networks();await poll()})
async function peerOp(op){await api(op,{id:latest.peer.ID});await poll()}
bind('allow',()=>peerOp('accept'));bind('deny',()=>peerOp('reject'))
bind('detach',async()=>{if(await ask('断开手机？','将清空临时共享，已保存的文件保留。','断开'))await peerOp('reject')})
bind('grant',async()=>{
 const id=latest.peer.ID
 if(await ask('允许手机控制 10 分钟？','对方将能查看主屏幕、操作电脑和输入文字。请只授权本人设备，提前关闭敏感内容。按住 Ctrl + Shift + F12 一秒可停止。','允许控制')){
 await api('control',{id});await poll()}
})
bind('stopControl',()=>peerOp('revoke'))
bind('folder',()=>api('folder'))
async function copy(s){
 try{await navigator.clipboard.writeText(s)}catch{
 const t=document.createElement('textarea');document.body.append(t);t.value=s;t.select();t.setSelectionRange(0,s.length)
 const ok=document.execCommand('copy');t.remove();if(!ok){await ask('请长按文字复制',s);return}
 }
 toast('已复制')
}
bind('address',()=>copy(latest.url))
let serial=0,applied=0
async function poll(){
 if(closed||!pc&&!waiting)return
 const n=++serial
 try{
 const s=await api('state')
 if(n<=applied||closed)return
 applied=n;miss=0;render(s)
 }catch(e){if(!closed){badge('正在重连');if(++miss===3)toast('暂时无法连接，请检查电脑和手机网络')}}
}
function render(s){
 if(closed)return
 const p=s.peer,ok=!!p?.OK
 latest=s
 if(!pc&&!ok){
  badge('等待确认');hello('请在电脑上核对以下数字并允许连接。');txt('greet','等待电脑确认');txt('verify',check);show('join',false);return
 }
 show('welcome',false);show('grid')
 badge(ok?s.idle>8?'手机暂离':'已连接':p?'待确认':s.url?'等待扫码':'未连接',ok&&s.idle<=8)
 if(pc){
  show('offline',!s.url);show('online',s.url);show('waiting',!p);show('connected',p);show('pending',!ok);show('detach',ok)
  txt('pairTitle',ok?'已连接设备':p?'新连接请求':'连接手机')
  txt('path',s.dir)
  if(s.url){
   txt('scanGuide',s.usb?'请在这台安卓手机的浏览器中输入下方地址，或扫码打开。保持数据线连接。':'用手机浏览器或近连鸿蒙版扫码，也可输入下方地址。')
   txt('netTag',s.usb?'USB 直连':s.kind==='bt'?'蓝牙 PAN':s.kind==='usb'||transport==='usb'?'USB 共享':'局域网')
   txt('stop','关闭当前连接')
  }else txt('netTag',transport==='bt'?'蓝牙 PAN':transport==='usb'?'数据线':'局域网')
  if(s.url&&!p){if($('qr').getAttribute('src')!==s.qr)$('qr').src=s.qr;txt('address',s.url)}
  if(p){txt('peerName',p.Name);txt('peerIP',p.IP+' · '+s.adapter);txt('code',p.Code)}
  $('grant').disabled=!ok||s.control
  txt('grantSub',!ok?'请先连接手机。':s.control?'按住 Ctrl + Shift + F12 一秒可紧急停止。':'')
  show('warning',s.control);txt('timer',Math.ceil(s.seconds/60)+' 分钟内到期')
  show('carousel',s.present);txt('next',s.show?'下一张':'开始展示')
  txt('slideName',s.show?slides().find(v=>v.ID===s.show)?.Name||'正在展示文字':'请先从传输页发送图片或文字')
  $('endMirror').disabled=!s.android.running
  if(s.android.message!==lastMirror){lastMirror=s.android.message;txt('androidInfo',lastMirror)}
  txt('dropSub',ok?'可一次发送多个文件':'可提前添加，手机连接后即可保存')
 }else{
  show('pad',s.control);show('pause',s.control)
  txt('remoteInfo',s.control?'轻点画面单击 · 授权剩余 '+Math.ceil(s.seconds/60)+' 分钟':'请在电脑「设备互控」中允许控制电脑。')
  txt('present',s.present?'关闭展示模式':'开启展示模式')
  if(!s.control){if(picture){URL.revokeObjectURL(picture);picture=''}$('frame').removeAttribute('src');paused=false;txt('pause','暂停画面')}
  loopFrame();display(s.show)
 }
 renderItems()
}
function compose(key){
 show('drop',key==='file');show('note',key==='text')
 for(const k of ['file','text'])$(k+'Tab').classList.toggle('active',key===k)
}
bind('fileTab',()=>compose('file'));bind('textTab',()=>compose('text'))
$('content').oninput=()=>txt('count',$('content').value.length+' / 4000')
bind('send',async()=>{
 const text=$('content').value;if(!text.trim())return toast('请先输入文字')
 await api('text',{text});$('content').value='';$('content').oninput();toast('文字已加入本次传输');await poll()
})
function size(n){let i=0;while(n>=1024&&i<3){n/=1024;i++}return (i?n.toFixed(1):n)+' '+['B','KB','MB','GB'][i]}
function add(el,tag,value,cls){const e=document.createElement(tag);if(cls)e.className=cls;if(value!=null)e.textContent=value;el.append(e);return e}
function renderItems(){
 const items=latest.items||[],next=filter+JSON.stringify(items)
 if(next===signature)return;signature=next
 const list=$('items');list.replaceChildren();txt('amount',items.length||'')
 for(const v of [...items].reverse()){
  const sent=v.From===side
  if(filter!=='all'&&(filter==='out')!==sent)continue
  const row=add(list,'div',null,'item'+(sent?' sent':'')),tile=add(row,'div',null,'tile')
  add(tile,'i').innerHTML=icon(v.Kind)
  const info=add(row,'div')
  add(info,'b',v.Kind==='file'?v.Name:v.Text)
  add(info,'small',(sent?'发出':pc&&v.Kind==='file'?'已收至电脑':'收到')+' · '+(v.Kind==='file'?size(v.Size)+' · ':'')+v.Time)
  if(v.Kind==='text')add(row,'button','复制').onclick=()=>copy(v.Text).catch(failure)
  else if(!sent)add(row,'button',pc?'收件箱':'保存').onclick=()=>pc?api('folder').catch(failure):download(v)
  if(pc){
   const btn=add(row,'button',null,'icon');btn.title=sent?'取消共享':'移除记录，保留收到的文件';btn.ariaLabel=btn.title
   add(btn,'i').innerHTML=icon('remove')
   btn.onclick=()=>api('remove',{id:v.ID}).then(poll).catch(failure)
  }
 }
 if(!list.children.length){const blank=add(list,'div',null,'blank');add(blank,'i').innerHTML=icon('inbox');add(blank,'span',items.length?'该分类下暂无记录':'还没有传输记录')}
}
for(const k of ['all','in','out'])bind(k,()=>{filter=k;for(const t of ['all','in','out'])$(t).classList.toggle('active',k===t);renderItems()})
const CHUNK=1048576
function progress(name,n,total){show('progress');const v=total?Math.floor(n/total*100):100;txt('task',v+'% · '+name);$('progress').querySelector('progress').value=v}
async function job(fn){
 if(busy)return toast('请等待当前传输完成')
 busy=true;aborted=false
 try{await fn()}catch(e){failure(e)}finally{busy=false;show('progress',false);await poll()}
}
bind('cancel',()=>{aborted=true;txt('task','正在取消…')})
async function upload(files){
 if(!files.length)return
 await job(async()=>{
  for(const [index,f] of files.entries()){
   if(aborted)throw Error('已取消传输')
   const label=(index+1)+'/'+files.length+' · '+f.name
   progress(label,0,f.size)
   const {id}=await api('init',{name:f.name,size:f.size})
   let offset=0
   try{
    do{
     const bytes=new Uint8Array(await f.slice(offset,offset+CHUNK).arrayBuffer())
     if(aborted)throw Error('已取消传输')
     const res=await api('put',{id,offset},bytes);offset=res.offset;progress(label,offset,f.size)
    }while(offset<f.size)
   }catch(e){await api('cancel',{id}).catch(()=>{});throw e}
   await poll()
  }
  toast(pc?'已加入共享，手机可保存':'文件已保存到电脑收件箱')
 })
}
bind('drop',()=>harmony?!busy&&harmony.choose(upload):$('picker').click())
$('picker').onchange=e=>{upload([...e.target.files]);e.target.value=''}
$('drop').ondragover=e=>{e.preventDefault();$('drop').classList.add('over')}
$('drop').ondragleave=()=>$('drop').classList.remove('over')
$('drop').ondrop=e=>{e.preventDefault();$('drop').classList.remove('over');upload([...e.dataTransfer.files])}
async function blob(v,onProgress,cancel){
 let chunks=[],offset=0
 do{
  if(cancel())throw Error('已取消传输')
  const {bytes}=await api('get',{id:v.ID,offset})
  if(!bytes.length&&v.Size)throw Error('文件读取中断')
  chunks.push(new Blob([bytes]));offset+=bytes.length;onProgress(offset)
 }while(offset<v.Size)
 if(cancel())throw Error('已取消传输')
 return new Blob(chunks,{type:'application/octet-stream'})
}
function download(v){job(async()=>{
 progress(v.Name,0,v.Size)
 if(harmony){
  await harmony.save(v,offset=>api('get',{id:v.ID,offset}),n=>progress(v.Name,n,v.Size),()=>aborted)
  toast('文件已保存');return
 }
 const file=await blob(v,n=>progress(v.Name,n,v.Size),()=>aborted)
 const link=add(document.body,'a');link.href=URL.createObjectURL(file);link.download=v.Name;link.click();link.remove()
 setTimeout(()=>URL.revokeObjectURL(link.href),90000);toast('已交给浏览器保存，请查看下载列表')
})}
let lastMirror='',paused=false,stream=false,picture='',shown='',slideURL=''
async function android(key,addr='',code=''){
 txt('androidInfo','正在处理…')
 try{
  const r=await api('android',{key,addr,code})
  txt('androidInfo',r.message||'');return r
 }catch(e){txt('androidInfo',e.message);throw e}
}
async function scanDevices(id){
 const r=await android('list'),sel=$(id)
 const list=r.devices.filter(d=>id==='devices'||!d.id.includes(':')&&!d.id.startsWith('emulator-')&&!d.id.includes('_adb-tls'))
 sel.replaceChildren(...list.map(d=>new Option(d.name,d.id)))
 if(!list.length){sel.add(new Option('未检测到设备',''));toast('请检查 USB 调试授权和数据线，或先配对无线设备')}
}
bind('scan',()=>scanDevices('devices'))
bind('mirror',async()=>{if(!$('devices').value)await scanDevices('devices');if($('devices').value)await android('mirror',$('devices').value)})
bind('endMirror',()=>android('stop'))
bind('pair',async()=>{const c=$('pairCode').value.trim();$('pairCode').value='';await android('pair',$('pairAddr').value.trim(),c)})
for(const k of ['connect','disconnect'])bind(k,()=>android(k,$('connectAddr').value.trim()))
function slides(){return(latest.items||[]).filter(v=>v.Display)}
async function step(d){
 const list=slides()
 if(!list.length)return toast('请先发送文字或 25 MB 以内的 JPG、PNG、WebP、GIF 图片')
 let i=list.findIndex(v=>v.ID===latest.show)
 if(i<0&&d<0)i=0
 await api('show',{id:list[(i+d+list.length)%list.length].ID});await poll()
}
bind('prev',()=>step(-1));bind('next',()=>step(1));bind('hide',async()=>{await api('show');await poll()})
async function present(on){await api('present',{key:on?'on':'off'});await poll()}
bind('present',()=>present(!latest.present))
bind('endStage',async()=>{show('stage',false);await present(false)})
async function display(id){
 if(id===shown)return
 shown=id
 if(slideURL)URL.revokeObjectURL(slideURL)
 show('slide',false);show('stage',!!id);if(!id)return
 const v=slides().find(v=>v.ID===id)
 if(!v)return show('stage',false)
 if(v.Kind==='text')return txt('slideText',v.Text)
 txt('slideText','正在载入…')
 try{
  const file=await blob(v,()=>{},()=>shown!==id)
  if(shown!==id)return
  const ext=v.Name.split('.').pop().toLowerCase()
  slideURL=URL.createObjectURL(file.slice(0,file.size,'image/'+(ext==='jpg'?'jpeg':ext)))
  $('slide').src=slideURL;show('slide');txt('slideText','')
 }catch(e){if(shown===id)txt('slideText','图片加载失败')}
}
$('slide').onerror=()=>{txt('slideText','图片格式不受支持');show('slide',false)}
function streaming(){return !pc&&page==='control'&&latest?.control&&!paused&&!closed&&!document.hidden&&!shown}
async function loopFrame(){
 if(stream||!streaming())return
 stream=true
 try{
  const {m,bytes}=await api('frame')
  if(streaming()){
   const url=URL.createObjectURL(new Blob([bytes],{type:'image/jpeg'}))
   const decoded=new Image()
   decoded.src=url
   try{await decoded.decode()}catch(e){URL.revokeObjectURL(url);throw Error('主屏画面解码失败')}
   if(!streaming()){URL.revokeObjectURL(url);return}
   $('frame').src=url;if(picture)URL.revokeObjectURL(picture);picture=url
   $('cursor').style.left=m.x*100+'%';$('cursor').style.top=m.y*100+'%'
  }
 }catch(e){if(streaming())txt('remoteInfo',e.message)}
 finally{setTimeout(()=>{stream=false;loopFrame()},latest?.slow?750:harmony?220:80)}
}
bind('pause',()=>{paused=!paused;txt('pause',paused?'恢复画面':'暂停画面');loopFrame()})
let events=Promise.resolve()
function input(key,extra={}){
 const issued=Date.now()
 events=events.then(()=>{if(latest?.control&&Date.now()-issued<1500)return api('input',{key,...extra})}).catch(failure)
 return events
}
for(const [id,list] of Object.entries({clicks:{leftClick:'左键',double:'双击',rightClick:'右键',scrollUp:'上滚',left:'←',up:'↑',right:'→',scrollDown:'下滚'},keys:{esc:'Esc',tab:'Tab',down:'↓',enter:'回车',back:'退格',space:'空格',pgup:'上页',pgdn:'下页',quieter:'音量 −',louder:'音量 +',mute:'静音',play:'播放 / 暂停'}})){
 for(const [key,label] of Object.entries(list))add($(id),'button',label).onclick=()=>key.startsWith('scroll')?input('scroll',{delta:key==='scrollUp'?3:-3}):input(key)
}
bind('typeSend',async()=>{const text=$('type').value;if(text){await input('type',{text});$('type').value=''}})
let pointer=null,deltaX=0,deltaY=0,moving=false
async function move(){
 if(moving)return;moving=true
 try{while(deltaX||deltaY){
  const x=deltaX,y=deltaY;deltaX=deltaY=0
  await input('move',{x,y})
 }}finally{moving=false}
}
const touch=$('touch')
touch.onpointerdown=e=>{touch.setPointerCapture(e.pointerId);pointer={x:e.clientX,y:e.clientY,d:0,id:e.pointerId}}
touch.onpointermove=e=>{
 if(pointer?.id!==e.pointerId)return
 const dx=e.clientX-pointer.x,dy=e.clientY-pointer.y
 pointer.d+=Math.abs(dx)+Math.abs(dy);pointer.x=e.clientX;pointer.y=e.clientY
 if(pointer.d>3){deltaX+=dx*2.4;deltaY+=dy*2.4;move()}
}
touch.onpointercancel=()=>pointer=null
touch.onpointerup=e=>{if(pointer?.id===e.pointerId&&pointer.d<4)input('leftClick');pointer=null}
$('frame').onclick=e=>{
 const r=e.target.getBoundingClientRect()
 input('tap',{x:(e.clientX-r.left)/r.width,y:(e.clientY-r.top)/r.height})
}
function phoneName(){
 const ua=navigator.userAgent
 return harmony||/OpenHarmony|HarmonyOS/i.test(ua)?'HarmonyOS 设备':/iPhone/.test(ua)?'iPhone':/iPad/.test(ua)?'iPad':/Android/.test(ua)?'Android 手机':'手机浏览器'
}
bind('join',async()=>{
 $('join').disabled=true
 try{
  const s=await api('join',{name:phoneName()})
  waiting=true;if(!harmony)sessionStorage.setItem('linked',mode);render(s)
 }finally{$('join').disabled=false}
})
async function init(){
 document.body.classList.toggle('mobile',!pc)
 for(const k of ['pcControl','project','android'])show(k,pc)
 for(const k of ['remote','phoneProject'])show(k,!pc)
 if(pc){
  token=frag||sessionStorage.getItem('admin')
  if(!token)return end('请从电脑重新启动近连。')
  sessionStorage.setItem('admin',token);await networks();await poll()
 }else{
  if(frag&&frag!==mode)return end('此二维码已过期，请扫描新的二维码。')
  const saved=!harmony&&sessionStorage.getItem('phoneKey')
  const keys=saved?nacl.box.keyPair.fromSecretKey(unhex(saved)):nacl.box.keyPair()
  if(!harmony)sessionStorage.setItem('phoneKey',hex(keys.secretKey))
  client=hex(keys.publicKey);shared=nacl.box.before(unhex(mode),keys.secretKey)
  const k=nacl.hash(shared);check=String((k[0]*65536+k[1]*256+k[2])%1000000).padStart(6,'0')
  txt('sendTitle','发送到电脑');txt('dropTitle',harmony?'从系统文件中选择':'选择文件或照片');txt('dropSub','支持多选，发送时请保持页面在前台')
  waiting=!harmony&&sessionStorage.getItem('linked')===mode
  if(harmony)txt('foot','近连 · HarmonyOS  ｜  文件仅通过本地连接传输')
  if(waiting)await poll()
  else{badge('待配对');hello('仅连接你信任的电脑。发送请求后，请核对两端显示的配对数字。')}
 }
 const watch=async()=>{if(closed)return;await poll();setTimeout(watch,document.hidden?3500:1100)}
 setTimeout(watch,900)
 if(pc)window.addEventListener('pagehide',()=>{if(!closed)api('suspend').catch(()=>{})})
 document.addEventListener('visibilitychange',()=>{if(!document.hidden)poll()})
}
init().catch(e=>{if(!closed){hello(e.message);show('join',!pc);badge('连接失败')}})
