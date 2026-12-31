// Only bundled into the local ArkWeb page. No remote scripts or shell commands.
'use strict';
globalThis.NearHarmony = (() => {
  const native = globalThis.NearDevice
  const pending = new Map()
  let sequence = 0
  const key = native.identity()
  if (!/^[0-9a-f]{64}$/.test(key)) throw Error('配对数据不可用')
  function encode(bytes) {
    let binary = ''
    for (let i=0; i<bytes.length; i+=16384) binary += String.fromCharCode(...bytes.subarray(i,i+16384))
    return btoa(binary)
  }
  function decode(data) {
    const raw = atob(data), out = new Uint8Array(raw.length)
    for(let i=0;i<raw.length;i++) out[i] = raw.charCodeAt(i)
    return out
  }
  globalThis.nearReply = (id, data, last) => {
    const task = pending.get(id)
    if (!task) return
    task.chunks.push(data)
    if (!last) return
    pending.delete(id)
    clearTimeout(task.timer)
    try {
      const result = JSON.parse(task.chunks.join(''))
      if (result.error) task.reject(Error(result.error))
      else task.resolve(result)
    } catch (err) { task.reject(err) }
  }
  function call(op, args={}) {
    const id = ++sequence
    return new Promise((resolve,reject)=>{
      const timer = setTimeout(()=>{pending.delete(id);reject(Error('操作超时，请重试'))},
        op==='choose'||op==='save'?300000:65000)
      pending.set(id,{resolve,reject,timer,chunks:[]})
      const s=JSON.stringify({op,...args})
      try {
        for(let i=0;i<s.length;i+=65536) native.send(id,s.slice(i,i+65536),i+65536>=s.length)
      } catch(e){pending.delete(id);clearTimeout(timer);reject(e)}
    })
  }
  async function request(peer,bytes) {
    const r=await call('post',{peer,data:encode(bytes)})
    return {status:r.status,ok:r.status===200,bytes:decode(r.data||'')}
  }
  let selecting=false
  async function choose(upload) {
    if(selecting)return
    selecting=true
    try{
      const {items}=await call('choose')
      await upload(items.map((v,index)=>({
        name:v.name,size:v.size,
        slice:(start,end)=>({arrayBuffer:async()=>{
          const part=await call('read',{index,offset:start,length:Math.max(0,Math.min(end,v.size)-start)})
          const chunk=decode(part.data)
          if(chunk.length!==Math.min(end,v.size)-start)throw Error('读取中断，请重新选择文件')
          return chunk.buffer
        }})
      })))
    } finally {selecting=false;await call('clear').catch(()=>{})}
  }
  async function save(file,read,progress,cancelled) {
    const result=await call('save',{name:file.Name})
    if(!result.opened) throw Error('已取消保存')
    let offset=0
    try {
      while(offset<file.Size) {
        if(cancelled())throw Error('已取消，目标位置可能保留不完整的文件')
        const {bytes}=await read(offset)
        if(!bytes.length||offset+bytes.length>file.Size)throw Error('文件分块长度错误')
        if(cancelled())throw Error('已取消，目标位置可能保留不完整的文件')
        await call('write',{data:encode(bytes)})
        offset+=bytes.length
        progress(offset)
      }
    } finally {await call('close')}
  }
  return {key,request,choose,save}
})()

globalThis.nearLeave = () => {
  if (typeof waiting!=='undefined' && waiting && !closed) api('leave').catch(()=>{})
}
