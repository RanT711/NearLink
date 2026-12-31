# 近连 NearLink

> **HarmonyOS 适配分支** · [鸿蒙使用、构建和验证说明](harmony/README.md) · [稳定版主分支](https://github.com/RanT711/NearLink/tree/main)
>
> 鸿蒙手机可先用系统浏览器扫码。独立应用已生成未签名 HAP，尚未进行真机安装验证。下方 v1.0.0 下载链接仍指向稳定版 Windows 程序。

在手机和 Windows 电脑之间互传文件、发送文字、远程操作电脑。手机打开浏览器就能连接，不用注册账号。安卓还可以通过 USB 或无线调试在电脑上投屏并操作。

**[下载 Windows x64 免安装包](https://github.com/RanT711/NearLink/releases/download/v1.0.0/NearLink-1.0-Windows-x64.zip)** · [版本与校验值](https://github.com/RanT711/NearLink/releases/tag/v1.0.0) · [使用指南](docs/guide.md) · [技术文档](docs/architecture.md)

![电脑端文件传输页，使用示例设备和文件](docs/assets/transfer.png)

## 第一次连接

1. 将压缩包完整解压，双击 `NearLink.exe`，保留同级的 `scrcpy-win64-v5.2` 目录。电脑的默认浏览器会打开控制台。
2. 手机和电脑连接同一个可信 Wi-Fi，或一方开热点让另一方加入。在控制台选中实际联网的网卡，点击「生成连接二维码」。
3. 手机扫码，用系统浏览器打开，再点「请求连接」。两端六位数字一致后，在电脑点击「允许连接」。
4. 把文件拖进电脑网页，在手机点「保存」。反向发送时，电脑会自动存入「下载」下的「近连收件箱」。

> 只传文件时，无需开启桌面控制。若已授权，点击电脑上的「立即停止」或按住 **Ctrl + Shift + F12** 一秒即可撤销。退出请使用控制台右上角的电源按钮。

## 选择合适的连接

| 场景 | Android | iPhone |
| --- | --- | --- |
| 同一网络传文件、文字 | Wi-Fi 或热点 | Wi-Fi 或热点 |
| 数据线连接 | USB 调试直连或 USB 网络共享 | 个人热点 USB 共享，Windows 需安装 Apple 设备或 iTunes |
| 蓝牙连接 | 设备支持蓝牙网络共享和 PAN 时可用 | 个人热点与 Windows 支持 PAN 时可用 |
| 手机操作电脑 | 主屏预览、鼠标、文字和快捷键 | 同左 |
| 电脑操作手机 | 经独立授权的 scrcpy 投屏控制 | 仅控制近连网页内的图片和文字展示，无法接管 iOS |

一次连接一台手机。蓝牙配对后还需建立 PAN 网络连接。网页初始加载使用 HTTP，请只在可信网络使用。使用个人热点或网络共享时，系统的其他流量可能走移动网络。

## 文档

| 想了解的内容 | 入口 |
| --- | --- |
| USB、蓝牙设置，收件箱与故障排查 | [使用指南](docs/guide.md) |
| 双监听器、配对流程、权限与数据生命周期 | [架构设计](docs/architecture.md) |
| 请求格式、文件分块、操作权限和错误处理 | [通信协议](docs/protocol.md) |
| 构建、重新生成资源、自动化测试与实测范围 | [开发与验证](docs/development.md) |
| 授权边界、使用风险和问题报告 | [安全说明](SECURITY.md) |
| scrcpy、ADB 和其他依赖 | [第三方说明](THIRD_PARTY.txt) · [依赖许可](licenses/) |

[发行包](https://github.com/RanT711/NearLink/releases/latest)包含运行所需的安卓工具。GitHub 自动生成的源码压缩包用于开发，未包含这些工具。

## 开源许可

Copyright 2026 RanT711

近连的原创代码、文档和界面资源（含 v1.0.0）采用 [Apache License 2.0](LICENSE)（SPDX 标识符 `Apache-2.0`）。你可以按许可条款使用、修改、分发和商用。再分发时请附上许可证，保留适用的声明，并在修改过的文件中注明变更。

scrcpy、ADB、FFmpeg、TweetNaCl.js 和其他第三方组件沿用各自的许可。详见[第三方说明](THIRD_PARTY.txt)和[依赖许可](licenses/)。
