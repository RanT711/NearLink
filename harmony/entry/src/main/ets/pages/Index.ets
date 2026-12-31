import { webview } from '@kit.ArkWeb'
import { common } from '@kit.AbilityKit'
import { scanBarcode, scanCore } from '@kit.ScanKit'
import { DeviceBridge, parseEndpoint, checkServer } from '../DeviceBridge'

@Entry
@Component
struct Index {
  @State private address: string = ''
  @State private hint: string = ''
  @State private busy: boolean = false
  @State private active: boolean = false
  private controller: webview.WebviewController = new webview.WebviewController()
  private bridge?: DeviceBridge

  private async scan(): Promise<void> {
    if (this.busy) return
    this.busy = true
    this.hint = ''
    try {
      const result = await scanBarcode.startScanForResult(getContext(this) as common.UIAbilityContext,
        { scanTypes: [scanCore.ScanType.QR_CODE], enableAlbum: true })
      this.busy = false
      await this.openLink(result.originalValue, true)
    } catch (_) {
      this.hint = '未读取到二维码，可重新扫描或输入电脑地址'
    } finally { this.busy = false }
  }

  private async openLink(input: string, scanned: boolean): Promise<void> {
    if (this.busy) return
    this.busy = true
    this.hint = ''
    try {
      const endpoint = parseEndpoint(input)
      if (scanned && !endpoint.key) throw new Error('请扫描近连生成的二维码')
      endpoint.key = await checkServer(endpoint)
      this.address = endpoint.address
      this.controller = new webview.WebviewController()
      this.bridge = new DeviceBridge(getContext(this) as common.UIAbilityContext,this.controller,endpoint)
      this.active = true
    } catch (err) {
      const message = (err as Error).message
      this.hint = message && /[\u4e00-\u9fa5]/.test(message) ? message : '无法连接。请检查两端是否在同一网络，地址及端口是否正确。'
    } finally { this.busy = false }
  }

  private disconnect(): void {
    this.controller.runJavaScript('globalThis.nearLeave()').catch(() => {}).finally(() => {
      this.bridge?.dispose()
      this.active = false
    })
  }
  onBackPress(): boolean {
    if (!this.active) return false
    this.askLeave()
    return true
  }
  private askLeave(): void {
    AlertDialog.show({
      title: '返回连接页？',
      message: '当前传输可能中断，已保存的文件会保留。',
      primaryButton: { value: '取消',action: () => {} },
      secondaryButton: { value: '断开',action: () => {this.disconnect()} }
    })
  }
  aboutToDisappear(): void { this.bridge?.dispose() }

  build() {
    Column() {
      if (this.active && this.bridge) {
        Row() {
          Text(this.address.replace('http://','')).fontSize(13).fontColor('#48685F').layoutWeight(1)
          Button('返回连接页').fontSize(14).fontColor('#116B52').backgroundColor('#E5F4EB')
            .height(34).onClick(() => this.askLeave())
        }.width('100%').padding({left:18,right:14,top:6,bottom:6}).backgroundColor(Color.White)
        Web({src:$rawfile('index.html'),controller:this.controller})
          .javaScriptAccess(true)
          .javaScriptProxy({object:this.bridge,name:'NearDevice',methodList:['identity','send'],controller:this.controller})
          .blockNetwork(true)
          .fileAccess(false)
          .domStorageAccess(false)
          .onLoadIntercept((event) => {
            if (!event || !event.data.isMainFrame()) return false
            const uri = event.data.getRequestUrl()
            return !(uri.startsWith('resource://') && uri.endsWith('/index.html'))
          })
          .width('100%').layoutWeight(1)
      } else {
        Scroll() {
          Column({space:18}) {
            Row({space:10}) {
              Image($r('app.media.app_icon')).width(44).height(44)
              Text('近连').fontSize(26).fontWeight(FontWeight.Bold).fontColor('#18392E')
              Text('NearLink').fontSize(16).fontColor('#577369')
              Blank()
              Text('HarmonyOS').fontSize(12).fontColor('#116B52')
            }.width('100%').padding({bottom:20})
            Column({space:16}) {
              Text('连接电脑').fontSize(26).fontWeight(FontWeight.Bold).fontColor('#153E32').width('100%')
              Text('电脑打开近连，选择 Wi-Fi 或热点并生成二维码。两端需在同一可信网络。')
                .fontSize(15).fontColor('#45675C').lineHeight(25).width('100%')
              Button('扫描电脑二维码').height(52).width('100%').borderRadius(15)
                .backgroundColor('#116B52').fontSize(17).enabled(!this.busy).onClick(() => {this.scan()})
            }.padding(24).borderRadius(24).backgroundColor('#DFF3E8').width('100%')
            Column({space:14}) {
              Text('手动连接').fontSize(18).fontColor('#17372E').fontWeight(FontWeight.Medium).width('100%')
              TextInput({text:this.address,placeholder:'例如 192.168.1.8:51234'})
                .onChange((value:string) => {this.address=value}).height(50).borderRadius(12).fontSize(16)
                .backgroundColor('#F1F5F3').fontColor('#17372E').maxLength(128)
              Button(this.busy?'正在连接…':'连接此电脑').height(48).width('100%').borderRadius(14)
                .fontColor('#116B52').backgroundColor('#E5F4EB').enabled(!this.busy && this.address.length>0)
                .onClick(() => {this.openLink(this.address,false)})
              if (this.hint) { Text(this.hint).fontSize(14).fontColor('#A43D24').width('100%') }
            }.padding(22).borderRadius(22).backgroundColor(Color.White).width('100%')
            Text('请核对两端的六位数字。仅传输文件时无需开启桌面控制。')
              .fontColor('#607A70').fontSize(13).lineHeight(22).textAlign(TextAlign.Center)
          }.width('100%').constraintSize({maxWidth:540}).padding({left:20,right:20,top:36,bottom:32})
        }.width('100%').height('100%').align(Alignment.Top)
      }
    }.width('100%').height('100%').backgroundColor('#F5F7F5')
  }
}
