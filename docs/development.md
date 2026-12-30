# 开发、构建与验证

[首页](../README.md) · [架构设计](architecture.md) · [通信协议](protocol.md)

## 编译 Windows x64 程序

1.0 版的构建环境为 Windows x64、Go 1.25.6、PowerShell。依赖版本由 [go.mod](../go.mod) 和 [go.sum](../go.sum) 记录。首次构建需要能够下载 Go 模块。以下命令在仓库根目录执行。

```powershell
$env:CGO_ENABLED = '0'
go mod download
go mod verify
go test -count=1 -v ./...
go vet ./...
go build -buildvcs=false -trimpath -ldflags '-H=windowsgui -s -w' -o NearLink.exe .
Get-FileHash .\NearLink.exe -Algorithm SHA256
```

指定 `-buildvcs=false` 可避免把仓库状态写入 EXE。1.0.0 发布包中的主程序 SHA-256 如下。

```text
ab146b61e06f9e91ceabb513b9cdbc32f3165bbe479d3d3febf9992914346698
```

仓库已包含 Windows 图标资源对象。修改 [icon.rc](../icon.rc) 或图标后，可使用 LLVM 资源工具重新生成。

```powershell
llvm-windres -F pe-x86-64 -i icon.rc -o resource_windows_amd64.syso -O coff
```

修改网页资源后需重新编译。源码中保留了打包时的网页字节，换行符变化也会影响构建校验值。

## 配置安卓工具

前往 [scrcpy v5.2 官方发布页](https://github.com/Genymobile/scrcpy/releases/tag/v5.2) 下载 Windows x64 压缩包，与[上游说明](https://github.com/Genymobile/scrcpy/blob/v5.2/doc/windows.md)的 SHA-256 比对后解压到程序旁。

```text
NearLink.exe
scrcpy-win64-v5.2/
    adb.exe
    scrcpy.exe
    scrcpy-server
    …其余发行版文件
```

不要只复制两个 EXE。USB 直连、安卓配对和投屏依赖该目录。普通 Wi-Fi 文件传输和手机控制电脑不依赖这些外部工具。

## 分层验证

### 1. 本地单元测试

`go test -v ./...` 默认运行 TestFiles 和 TestInput。前者用临时目录验证重名、路径、分块顺序、方向与文件保留。后者替换 Windows 输入接口，检查授权、失联撤销、键盘编码和事件数量。未提供设备或界面测试参数时，TestPhone 与 TestDashboard 会跳过。

### 2. 浏览器端到端测试

此测试使用临时收件箱，在默认选中的私有网卡上短时监听，打开真实桌面采集并只检查尺寸。测试前关闭敏感窗口，在可信网络运行。测试页截图可能带有本机路径和局域网地址，不要将测试输出直接提交。

```powershell
go test -c -o harness.test.exe
python -m venv .venv
.\.venv\Scripts\python.exe -m pip install playwright==1.58.0 opencv-python numpy Pillow
.\.venv\Scripts\python.exe -m playwright install chromium
.\.venv\Scripts\python.exe tests\ui.py
```

预期输出包含 QR verified、permissions OK、presentation OK、revoke OK 和 UI PASS。断开后旧客户端收到 403 属于测试预期。脚本假设初始没有已连接的蓝牙 PAN，且 Wi-Fi 页签有可用的私有网卡。

如果用 Windows 版 Playwright WebKit 模拟手机，请先安装对应 WebKit 浏览器，再将环境变量 WEBKIT 指向其 Playwright.exe，TEST_HOST 设为测试选中网卡的 IPv4 地址以绕过该地址的代理。电脑版仍由 Chromium 驱动。WebKit 结果不能代替 iPhone Safari 实机验证。

### 3. 已授权安卓设备

[TestPhone](../network_test.go) 使用 PATH 中的 adb，在目标设备上调用 nc 和 base64 传输合成数据。请仅对本人授权的调试设备执行。将下列占位值改为本次设备与网卡的实际参数。USB 测试还要求测试程序旁有完整的 scrcpy 目录。

```powershell
go test -c -o harness.test.exe
$env:TEST_PHONE = '<已授权的设备序列号>'
$env:TEST_HOST = '<电脑 WLAN IPv4>'
$env:TEST_CLIENT = '<手机 WLAN IPv4>'
$env:TEST_USB = '0'
.\harness.test.exe '-test.run' TestPhone '-test.v'

$env:TEST_USB = '1'
$env:TEST_CLIENT = '127.0.0.1'
.\harness.test.exe '-test.run' TestPhone '-test.v'
```

## v1.0.0 已有证据

| 范围 | 结果 | 尚不能据此确认的内容 |
| --- | --- | --- |
| Windows 构建 | 依赖验证、默认单元测试和 go vet 通过。按上述参数重建的主程序与发布包中 EXE 逐字节一致 | 未提供 Authenticode 数字签名 |
| Android 16 实机 | 在 WLAN 和 USB 直连分别完成 65,536 字节全零数据双向校验，USB 临时映射已清理 | 手机网络工具传输，不代表真机浏览器交互验证 |
| USB 投屏 | 限时 4 秒，解码 288 × 640 画面，测试时关闭输入与音频 | 无线调试和真实反控点击 |
| 浏览器 | Chromium 和 Windows WebKit 移动视口均通过核码、刷新、双向 2,256,789 字节随机文件、空文件、文字、图片展示和授权撤销 | iPhone 真机、移动端大文件极限 |
| Windows 桌面 | 浏览器收到 1366 × 853 主屏预览，撤销后无法继续取帧。键鼠指令通过替代接口验证 | 实际键鼠操作、受保护窗口、多显示器 |
| 网络共享 | 提供 USB 网络共享和蓝牙 PAN 网卡识别、系统设置入口 | 两种共享路径与系统蓝牙文件向导尚未实机验收 |

## 发布前检查

从干净工作树构建，核对主程序和上游组件的散列。安装包包含完整的安卓工具目录、使用说明、验证记录、[项目许可证](../LICENSE)与依赖许可。v1.0.0 的项目许可证作为独立附件发布，分发该版本时请一并附上。检查压缩包中没有凭据、开发机路径、临时截图或测试收件箱。创建指向已验证提交的版本标签，发布后再次比对远程附件大小与 SHA-256。
