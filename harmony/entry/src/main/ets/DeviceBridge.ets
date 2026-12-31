import { common } from '@kit.AbilityKit'
import { http } from '@kit.NetworkKit'
import { fileIo as fs, fileUri, picker } from '@kit.CoreFileKit'
import { util } from '@kit.ArkTS'
import { webview } from '@kit.ArkWeb'

export class Endpoint {
  address: string = ''
  key: string = ''
}

export function parseEndpoint(raw: string): Endpoint {
  const input = raw.trim()
  const match = /^(?:http:\/\/)?(\d{1,3}(?:\.\d{1,3}){3}):(\d{1,5})\/?(?:#([a-fA-F0-9]{64}))?$/.exec(input)
  if (!match) throw new Error('请填写电脑上的 IPv4 地址和端口')
  const parts = match[1].split('.')
  const a = Number(parts[0])
  const b = Number(parts[1])
  const port = Number(match[2])
  for (const part of parts) {
    if (Number(part) > 255 || String(Number(part)) !== part) throw new Error('无效的 IPv4 地址')
  }
  if (!(a === 10 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168)) ||
    port < 1 || port > 65535) throw new Error('仅可连接局域网中的近连电脑端')
  const result = new Endpoint()
  result.address = 'http://' + match[1] + ':' + port
  result.key = (match[3] || '').toLowerCase()
  return result
}

export async function checkServer(target: Endpoint): Promise<string> {
  const query = http.createHttp()
  try {
    const response = await query.request(target.address + '/', {
      method: http.RequestMethod.GET, usingCache: false, usingProxy: false,
      expectDataType: http.HttpDataType.STRING, maxLimit: 262144, connectTimeout: 4500, readTimeout: 5500
    })
    const found = /data-mode="([0-9a-f]{64})"/.exec(response.result as string)
    if (response.responseCode !== 200 || !found) throw new Error('未找到近连服务，请检查地址')
    if (target.key && found[1] !== target.key) throw new Error('二维码已过期，请重新扫描')
    return found[1]
  } finally {
    query.destroy()
  }
}

class Command {
  op: string = ''
  peer: string = ''
  data: string = ''
  name: string = ''
  index: number = 0
  offset: number = 0
  length: number = 0
}
class Item {
  name: string = ''
  size: number = 0
}
class Answer {
  items?: Item[]
  error?: string
  data?: string
  status?: number
  opened?: boolean
}

// ArkWeb loads only the built-in page. File handles never come from the page.
export class DeviceBridge {
  private ctx: common.UIAbilityContext
  private controller: webview.WebviewController
  private endpoint: Endpoint
  private codec: util.Base64Helper = new util.Base64Helper()
  private pieces: Map<number,string> = new Map()
  private selected: string[] = []
  private output?: fs.File
  private closed: boolean = false

  constructor(ctx: common.UIAbilityContext, controller: webview.WebviewController, endpoint: Endpoint) {
    this.ctx = ctx
    this.controller = controller
    this.endpoint = endpoint
  }
  identity(): string { return this.endpoint.key }

  dispose(): void {
    this.closed = true
    this.selected = []
    this.pieces.clear()
    this.closeOutput()
  }

  send(id: number, part: string, last: boolean): void {
    if (this.closed || !Number.isSafeInteger(id) || part.length > 65536) return
    const packet = (this.pieces.get(id) || '') + part
    if (packet.length > 1600000) { this.pieces.delete(id); return }
    if (!last) { this.pieces.set(id,packet); return }
    this.pieces.delete(id)
    this.dispatch(id,packet).catch(() => {})
  }

  private async dispatch(id: number, packet: string): Promise<void> {
    let answer = new Answer()
    try {
      const command = JSON.parse(packet) as Command
      answer = await this.perform(command)
    } catch (_) {
      answer.error = '操作失败，请检查网络、文件权限和剩余空间'
    }
    const body = JSON.stringify(answer)
    for (let i=0; i<body.length && !this.closed; i+=65536) {
      const data = JSON.stringify(body.substring(i,i+65536))
      await this.controller.runJavaScript('globalThis.nearReply('+id+','+data+','+(i+65536>=body.length)+')')
    }
  }

  private async perform(cmd: Command): Promise<Answer> {
    const answer = new Answer()
    if (cmd.op === 'post') {
      if (!/^[a-f0-9]{64}$/.test(cmd.peer)) throw new Error('peer')
      const request = http.createHttp()
      try {
        const bytes = this.codec.decodeSync(cmd.data)
        const response = await request.request(this.endpoint.address+'/api',{
          method: http.RequestMethod.POST,
          header: { 'Content-Type':'application/octet-stream','X-NearLink':'1','X-Peer':cmd.peer },
          extraData: bytes.buffer, expectDataType: http.HttpDataType.ARRAY_BUFFER,
          usingCache:false, usingProxy:false, maxLimit:8388608, connectTimeout:6000, readTimeout:45000
        })
        answer.status = response.responseCode
        if (answer.status === 200) answer.data = this.codec.encodeToStringSync(new Uint8Array(response.result as ArrayBuffer))
      } finally { request.destroy() }
    } else if (cmd.op === 'choose') {
      const dialog = new picker.DocumentViewPicker(this.ctx)
      const chosen = await dialog.select({ maxSelectNumber: 10 })
      if (this.closed) throw new Error('closed')
      this.selected = chosen
      const items: Item[] = []
      for (const uri of chosen) {
        const file = await fs.open(uri,fs.OpenMode.READ_ONLY)
        try {
          const row = new Item()
          row.name = new fileUri.FileUri(uri).name
          row.size = (await fs.stat(file.fd)).size
          items.push(row)
        } finally { await fs.close(file) }
      }
      answer.items = items
    } else if (cmd.op === 'read') {
      const uri = this.selected[cmd.index]
      if (!uri || !Number.isInteger(cmd.length) || cmd.length < 0 || cmd.length > 1048576 ||
        !Number.isSafeInteger(cmd.offset) || cmd.offset < 0) throw new Error('range')
      const file = await fs.open(uri,fs.OpenMode.READ_ONLY)
      try {
        const buf = new ArrayBuffer(cmd.length)
        if (cmd.length > 0 && await fs.read(file.fd,buf,{offset:cmd.offset,length:cmd.length}) !== cmd.length) {
          throw new Error('short read')
        }
        answer.data = cmd.length ? this.codec.encodeToStringSync(new Uint8Array(buf)) : ''
      } finally { await fs.close(file) }
    } else if (cmd.op === 'clear') {
      this.selected = []
    } else if (cmd.op === 'save') {
      this.closeOutput()
      const dialog = new picker.DocumentViewPicker(this.ctx)
      const targets = await dialog.save({ newFileNames: [cmd.name] })
      if (!this.closed && targets.length > 0) {
        const file = await fs.open(targets[0], fs.OpenMode.WRITE_ONLY | fs.OpenMode.CREATE | fs.OpenMode.TRUNC)
        if (this.closed) { await fs.close(file); throw new Error('closed') }
        this.output = file
        answer.opened = true
      }
    } else if (cmd.op === 'write') {
      if (!this.output) throw new Error('closed')
      const bytes = this.codec.decodeSync(cmd.data)
      if (bytes.length > 1048576 || await fs.write(this.output.fd,bytes.buffer) !== bytes.length) {
        throw new Error('short write')
      }
    } else if (cmd.op === 'close') {
      this.closeOutput()
    } else { throw new Error('unsupported') }
    return answer
  }

  private closeOutput(): void {
    const file = this.output
    this.output = undefined
    if (file) fs.closeSync(file)
  }
}
