# 轻贴 LightClip

同一 Wi-Fi 下，在电脑与手机之间双向传文字。电脑启动本地服务，手机扫码即可使用，无需账号。支持深色模式。

## 快速开始

1. 在 Releases 下载对应系统的文件。Windows x64 直接运行 exe。Mac 根据芯片选择 Apple Silicon 或 Intel，解压后运行 LightClip。程序未经开发者证书签名。
2. 保持程序运行，在电脑网页选择 Wi-Fi 地址，用手机相机扫码。若防火墙询问，仅允许可信的专用网络。
3. 粘贴文字并发送，在另一台设备上点击复制。浏览器限制自动复制时可长按复制。关闭终端或按 Ctrl+C 停止。

仅在可信网络使用。HTTP 未加密，任何持有本次配对链接的人都可读写。程序监听本机回环及私有 IPv4 地址（包括可能的 VPN 网卡）。共享文字限 256 KiB，仅保留最新一条，10 分钟后从服务端清空。不要传输密码等敏感内容。

## 构建

Go 1.24+，运行 go build -o LightClip .（Windows 使用 LightClip.exe）。二维码依赖 go-qrcode，许可见 THIRD_PARTY_LICENSE。
