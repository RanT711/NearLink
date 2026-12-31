# 近连 · HarmonyOS 适配预览

这是 `feature/harmonyos` 分支的鸿蒙工程，目标设备为 HarmonyOS NEXT 手机和平板，最低 API 12。当前已经构建未签名 HAP，尚未在鸿蒙真机安装或验收。保留原有 Windows v1.0.0 的协议，可与其配对。

## 两种使用方式

| 方式 | 操作 | 适用范围 |
| --- | --- | --- |
| 鸿蒙系统浏览器 | 打开电脑端，选择 Wi-Fi / 热点并生成二维码。手机扫码，或把下方地址输入浏览器 | 免安装。浏览器负责选文件和保存。系统可能限制大文件下载或后台传输 |
| 鸿蒙应用 | 用开发者自己的签名配置构建并安装 HAP。在应用首页扫码或输入地址 | 使用系统扫码和文档选择器，按块读写文件。网页、样式和加密脚本都随包提供 |

手机和电脑加入同一可信 Wi-Fi，或让其中一方加入另一方的热点。支持共享网络的设备也可在系统先建立 USB 共享或蓝牙 PAN，然后选相应网卡。网络需要能双向互访。系统配对或插上 USB 线本身不代表已建立网络。

1. 手机点击「请求连接」。检查手机和电脑上的六位数字一致，再在电脑允许。稳定版电脑可能显示「手机浏览器」，本分支会识别「HarmonyOS 设备」。
2. 在手机上选文件或发文字。电脑接收位置为系统下载目录内的「近连收件箱」。电脑发来的文件需要在手机点击「保存」并选定位置。应用一次可选最多 10 个文件。请保持前台，取消或中断保存可能留下部分文件。
3. 需要手机控制电脑时，在电脑「设备互控」单独授权。支持主屏预览、触控板、文字及快捷键。电脑按住 Ctrl + Shift + F12 一秒可撤销。
4. 在手机主动开启展示模式后，电脑能切换近连内的图片或文字。未提供系统级鸿蒙反控、安卓 ADB 直连或 scrcpy 反控鸿蒙的功能。
5. 结束后在手机断开，或在电脑点击「断开手机」。若手机应用被强制结束，请在电脑主动撤销控制。

## 工程结构

- [Index.ets](entry/src/main/ets/pages/Index.ets) 使用 ArkUI 实现连接页，调用 Scan Kit，支持从相册识别或手工输入，校验后加载内置页面。
- [DeviceBridge.ets](entry/src/main/ets/DeviceBridge.ets) 使用 Network Kit 连接本次选中的电脑，用 Core File Kit 的 DocumentViewPicker 访问用户主动选择的文件。清单只声明 INTERNET 权限。
- [adapter.js](adapter.js) 负责文件与请求适配。复用 [原有通信协议](../docs/protocol.md)，不将电脑提供的 HTML 作为应用代码执行。
- [pack.cjs](pack.cjs) 在 Hvigor 构建时从同级 [web](../web/) 目录生成本地页面，内嵌静态资源并为脚本设置 CSP 散列。原生桥只提供身份读取和分片消息入口，ArkWeb 禁止联网。手机原生代码负责向电脑发请求，连接页只接受私网 IPv4 与端口。
- [控制台源码](../main.go) 额外识别鸿蒙设备名，手机端界面改动位于 [app.js](../web/app.js)。

扫码方式会比对二维码中的临时公钥，手工输入裸地址时没有此约束。两种模式都要核对两端数字。网页入口和身份信息读取使用 HTTP，请只在可信网络使用。不要分享控制台链接、配对码、设备证书或实际二维码。

## 构建和签名

请检出完整分支，保留 `harmony/` 与 `web/` 的相对位置。可从 DevEco Studio 打开 `harmony/`。本次使用 Command Line Tools 5.0.5.310、SDK 5.0.1.115（API 13）、Hvigor 5.13.2、Node 18.20.1 与 Java 17。

```sh
cd harmony
ohpm install
node pack.cjs
hvigorw --mode module -p module=entry@default -p product=default -p buildMode=release assembleHap --no-daemon --no-parallel
```

- 产物为 `entry/build/default/outputs/default/entry-default-unsigned.hap`。这是未签名的构建产物，不能当作可直接安装的正式版。
- 真机调试时用自己的华为开发者账号在 DevEco Studio 项目签名设置中为当前设备配置调试签名，确认包名与签名配置一致，再构建并运行。默认包名为 `com.rant711.nearlink`。不要提交本地签名配置、私钥或证书。
- Windows 端可直接用 [v1.0.0](https://github.com/RanT711/NearLink/releases/tag/v1.0.0)，也可依照[开发说明](../docs/development.md)在本分支根目录构建。该说明中的 v1.0.0 校验值仅适用于旧版。

[官方命令行构建说明](https://developer.huawei.com/consumer/cn/doc/doccenter-deveco-studio/ide-command-line-building-app/) · [系统文件选择器](https://developer.huawei.com/consumer/cn/doc/HarmonyOS-Guides/select-user-file/) · [ArkWeb 交互接口](https://developer.huawei.com/consumer/cn/doc/harmonyos-references/arkts-apis-webview-webviewcontroller/)

## 联调与验证范围

在可信网络下从 Windows 仓库根目录执行。该测试会在默认私有网卡短时监听并读取主屏验证尺寸。请提前关闭敏感窗口。

```powershell
go test -count=1 ./...
go vet ./...
go test -c -o harness.test.exe
python -m pip install playwright
python -m playwright install chromium
python harmony/tests/hap_smoke.py harmony/entry/build/default/outputs/default/entry-default-unsigned.hap harness.test.exe
```

| 项目 | 验证结果 |
| --- | --- |
| HAP 构建 | 通过 ArkTS 编译、资源编译与 PackageHap。校验 ZIP 结构、模块声明、ABC 和内置页面 |
| 兼容性 | 从 HAP 提取页面，用 Chromium 加载，模拟原生 HTTP 及文件桥。分别对接原版与本分支的真实 Windows 测试服务 |
| 传输 | 2,097,235 字节随机文件双向逐字节比对通过，空文件上传与双向文字通过 |
| 展示与权限 | 文字展示、未授权取帧拒绝、授权预览、撤销、断开通过。没有向实际电脑发送点击或键盘输入 |
| 浏览器 | Chromium 使用鸿蒙浏览器标识完成二维码解析、配对、双向文件与文字、展示与控制授权流程 |
| 待真机 | 签名安装、系统扫码、ArkWeb 和原生桥、文件 URI 读写、后台切换、实际输入、USB 网络共享与蓝牙 PAN |

本分支未发布正式版。原有 [Apache-2.0](../LICENSE) 许可及[第三方声明](../THIRD_PARTY.txt)继续适用。
