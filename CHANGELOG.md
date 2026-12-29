# 更新记录

## v0.6.0

- 增加 Shadowsocks、SS2022、Hysteria 2、TUIC v5、AnyTLS、SOCKS5、HTTP/HTTPS Proxy 和 IKEv2/IPsec。明文代理仅限本机。更新面板不会自动安装新服务。
- 增加可重置、停用和设置有效期的多账号订阅，支持二维码、自动识别、Clash/Mihomo YAML、sing-box JSON、Base64 和 URI 列表。更新需同步部署 `/sub/` 的 Nginx 扩展。
- 新增批量创建、累计或月度配额、日/月用量统计、WireGuard 上下行限速及公网 sing-box 来源 IP 并发限制。统计和配额以采样为准，默认不设限制。
- 升级前备份数据、密钥、托管配置与站点扩展。升级将迁移 SQLite 并重启面板和 agent，需重新登录。

## v0.5.0

- 增加 VLESS、VMess、Trojan 独立服务、账号管理、客户端分享链接、本地二维码和流量统计。通过 WebSocket + TLS 共用站点 443 端口，需同步部署 Nginx 扩展。

## v0.4.0 · 首个公开版本

- 以 MIT 许可证发布完整面板源码、协议驱动、测试、构建和部署脚本。
- 支持从 GitHub Releases 安装最新稳定版或指定版本，也可从源码独立构建。
- 更新 vgate 标志、文档横幅和徽章，感谢 [Nyr](https://github.com/Nyr/openvpn-install) 的 OpenVPN 安装方案。
- 文档和界面改用通用示例。首次部署不预装协议，已有实例继续由宝塔管理。
- 从 v0.3.0 更新无需重新生成客户端配置。更新会重启面板与 agent，请重新登录。

## v0.3.0

- 新增按账号查看连接状态、最近在线时间和累计上传、下载流量。
- 增加 12 月自动显示的圣诞横幅。
