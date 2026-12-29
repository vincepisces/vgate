![vgate · 自托管 VPN 与代理管理面板](docs/hero.svg)

<p align="center">
  <a href="https://github.com/vincepisces/vgate/tags"><img alt="Latest Git tag" src="https://img.shields.io/github/v/tag/vincepisces/vgate?sort=semver&amp;style=flat-square&amp;color=375BEB&amp;label=version"></a>
  <a href="LICENSE"><img alt="MIT License" src="https://img.shields.io/badge/license-MIT-0D9488?style=flat-square"></a>
  <img alt="Go" src="https://img.shields.io/badge/Go-1.27-087EA4?style=flat-square&amp;logo=go&amp;logoColor=white">
  <img alt="React" src="https://img.shields.io/badge/React-19-162544?style=flat-square&amp;logo=react">
  <img alt="Ubuntu" src="https://img.shields.io/badge/Ubuntu-24.04-E95420?style=flat-square&amp;logo=ubuntu&amp;logoColor=white">
</p>

# vgate · 完全开源的 VPN 与代理管理面板

[安装与更新](#从-github-安装或更新) · [协议支持](#按需启用服务) · [本地开发](#本地开发与测试) · [更新记录](CHANGELOG.md) · [鸣谢](#鸣谢)

**vgate** 是一款免费、自托管的 VPN 与代理管理面板。支持按需安装 15 种协议与服务，在同一处管理账号、分发多节点订阅、导出客户端配置和统计流量。

首次部署只启动面板和本机管理服务，不安装任何协议，也不开放 VPN 端口。

vgate 的前端、Go 后端、本机 agent、协议驱动、测试和部署脚本均以 MIT 许可证公开。没有付费解锁功能，不需要激活码或云端账号。可自行审阅、构建、修改和分发。第三方依赖与各协议程序沿用各自的许可证；当前部署方案依赖宝塔面板，宝塔不属于 vgate 源码。

## 从 GitHub 安装或更新

适用环境：Ubuntu 24.04 x86_64（不含 ARM）、systemd、宝塔 Nginx 和支持 Go 项目的宝塔面板。服务器需要 Git、curl、tar 和 sha256sum，不需要安装 Go 或 Node.js。

1. 在宝塔创建独立、空的站点，完成 DNS 与 SSL，确认站点启用了 `extension/域名/*.conf`。不要在其他项目重复绑定域名。需要客户端直连协议时，域名必须直指服务器而非仅支持 HTTP 的 CDN。
2. 以 root 在服务器上操作，将下方的 `panel.example.org` 替换为已配置 HTTPS 的站点域名。请确认仓库来源可信，勿在站点公开目录中存放项目。

```sh
cd /root
git clone --depth 1 https://github.com/vincepisces/vgate.git
cd vgate
./scripts/install-release.sh panel.example.org
```

**更新**：先按[运维说明](#运维)备份，然后在同一目录执行：

```sh
cd /root/vgate
git pull --ff-only
./scripts/install-release.sh panel.example.org
```

安装脚本从当前仓库的 GitHub Releases 下载最新稳定版，校验 SHA-256 后执行宝塔部署。也可在域名后指定版本，例如 `v0.4.0`。下载失败或校验不符会停止，不会回退到未经校验的安装包。校验和与安装包来自同一发布者，只能用于检查文件完整性。生产环境请先审阅脚本。

### 从源码构建并通过 SSH 部署

不使用预编译包时，在本地准备 Go 1.27.5、Node.js 24、npm、Bash、OpenSSH 和 shasum。克隆仓库后，在项目根目录执行以下命令。第一项为已有的 root SSH 别名或 `root@主机`，第二项为已有站点域名。请事先核实 SSH 主机指纹。

```sh
./scripts/deploy.sh root@server.example.org panel.example.org
```

本地脚本执行 npm ci、前端构建、Go 测试、Linux 交叉编译和传输校验。仅构建发布包可运行 `./scripts/build-release.sh`，输出到 `.vgate-release/`。维护者推送与源码版本一致的 `vX.Y.Z` 标签时，GitHub Actions 会测试、构建并创建 Release。

### 首次登录与更新影响

两种方式都通过宝塔本机 `projectModel.goModel` 创建或重启 `vgate`，不直接修改宝塔数据库。依赖本机宝塔接口，其他版本需先核对 `deploy/bt.py`。更新会短暂重启面板和 agent、注销会话，请避开正在执行的任务。部署不会重置密码或清空账号。Nginx 配置检测或站点探测失败会还原该站点原扩展，不会自动回滚程序或数据库。

在宝塔 **网站 → Go 项目 → vgate** 查看状态及日志。用浏览器访问站点，用户名 `admin`。在服务器的宝塔终端读取首次随机密码：

```sh
cat /var/lib/vgate/initial-password
```

登录后点击右上角 **admin → 修改密码**。成功后首次密码文件删除，全部会话失效。不要将账号配置、密码、数据库或加密密钥提交到 Git。建议通过宝塔将管理站点限制为可信来源。

## 运行结构

| 组件 | 位置与职责 |
| --- | --- |
| 宝塔 Go 项目 `vgate` | 普通用户 `vgate`，`/opt/vgate/web/vgate`，只监听 `127.0.0.1:8787`。不再为 Web 建立 systemd 服务。 |
| 原有宝塔站点 | 通过 `extension/<域名>/vgate.conf` 代理首页、logo、前端资源及 `/api/`（含 WebSocket）、订阅路径 `/sub/` 以及 Xray 的 `/vgate-ws/` 入口，保留原证书和 ACME 目录。 |
| `vgate-agent.service` | 独立的 root 程序 `/usr/local/lib/vgate/engine agent`，只接受本地 `/run/vgate/agent.sock` 上的固定操作。不要与 Web 二进制共享硬链接或项目目录。 |
| 数据与凭据 | `/var/lib/vgate/vgate.db`、`/var/lib/vgate/key`。SQLite 存储管理员密码哈希、加密的账号凭据及操作记录。`/etc/vgate/services` 含各服务所需的运行配置及密钥，须同等保护。 |

面板使用 Go、Gin、GORM、SQLite；React、TypeScript、Vite、Tailwind CSS 和 Radix Dialog 构建的前端嵌入可执行文件。单管理员，8 小时内存会话；任务进度使用 WebSocket 和轮询。停止面板不会停止已有协议。agent 每 15 秒检查账号到期，agent 不运行时无法及时撤销过期账号。

## 按需启用服务

在 **协议中心 → 安装** 检查网络、端口与影响，确认后才安装依赖和启动服务。查看操作日志确认结果。仅管理 vgate 自建服务，不接管已有实例。

| 协议 | 端口 | 网络 | 导出 |
| --- | --- | --- | --- |
| WireGuard | UDP 51820 | 10.91.0.0/24 | `.conf` |
| OpenVPN | UDP 1194 | 10.92.0.0/24 | `.ovpn`（默认独立证书，可选用户名和密码） |
| MTProxy | TCP 8443 | Telegram 专用代理 | 专属链接 |
| VLESS | 共享 HTTPS 443 | WebSocket + TLS | `vless://` |
| VMess | 共享 HTTPS 443 | WebSocket + TLS，AEAD | `vmess://`（Base64 JSON） |
| Trojan | 共享 HTTPS 443 | WebSocket + TLS | `trojan://` |
| Shadowsocks | TCP/UDP 8388 | AES-256-GCM | `ss://` |
| SS2022 | TCP/UDP 8389 | BLAKE3 + AES-128-GCM，服务端与个人密钥 | `ss://` |
| Hysteria 2 | UDP 8444 | QUIC + TLS | `hysteria2://` |
| TUIC v5 | UDP 8445 | QUIC + TLS | `tuic://` |
| AnyTLS | TCP 8446 | TLS | `anytls://` |
| SOCKS5 | TCP/UDP 1080 | 仅本机 127.0.0.1 | `socks5://` |
| HTTP Proxy | TCP 8081 | 仅本机 127.0.0.1 | `http://` |
| HTTPS Proxy | TCP 8447 | TLS | `https://` |
| IKEv2/IPsec | UDP 500、4500 | 10.93.0.0/24 | strongSwan `swanctl` 的 `.conf` |

- 检查端口与网段冲突、云安全组、主机防火墙。WireGuard 需要内核支持，OpenVPN 需要 `/dev/net/tun`。安装使用 apt；MTProxy 使用按提交版本和 SHA-256 固定的第三方 Python 实现，需要访问 GitHub。请在隔离测试机验证实际客户端连接后再交付使用。
- 启动公网直连服务（不含共用站点端口的 Xray） 会添加带标签的 IPv4 iptables 规则，隧道还需转发与 NAT。仅提供 IPv4 隧道，未接管 IPv6；云安全组不会被修改。重载防火墙后请复核规则。停止服务会撤销对应规则并关闭该服务自启。
- 在 **账号管理** 创建、编辑备注与到期时间、停启、重置、导出或删除。每种协议最多 253 个账号。除 WireGuard 外，更新有效凭据列表可能重启对应服务并短暂中断该协议的其他连接。卸载前先删除该协议全部账号；卸载后保留系统依赖与受保护的配置归档。

### VLESS、VMess 和 Trojan

1. 首次使用这些协议时，请完整部署面板、agent 和配套的 `deploy/vgate.conf`，不要只替换可执行文件。站点需有有效的 HTTPS 证书，并允许客户端访问 `/vgate-ws/vless`、`/vgate-ws/vmess` 或 `/vgate-ws/trojan` 对应路径。若使用反向代理，须支持 WebSocket 升级和 HTTPS 回源，管理页面及 `/api/` 可继续单独限制访问。
2. 在 **协议中心** 搜索 `Xray` 或 `V2Ray`，按需安装。每个协议单独下载并校验 Xray-core `v26.12.22` 的 Linux amd64 包，使用独立的 systemd 服务。Nginx 负责 TLS 终止并转发至本机 Unix 套接字，不新增公网监听端口，不复制站点私钥，不修改转发和 NAT。
3. 在 **账号管理 → 创建账号** 添加设备，打开 **凭据**，在支持该协议及 WebSocket + TLS 的客户端中扫码或复制链接导入。二维码由浏览器本地生成，不会将链接发送给第三方。VLESS 和 VMess 使用独立 UUID，Trojan 使用随机密码。二维码和链接均含完整凭据，请勿公开，泄露后立即重置并重新导入。当前不提供 REALITY 或原生 TCP 传输。

### sing-box 与 IKEv2

- 每个 sing-box 服务独立安装并校验 v1.14.12，使用独立账号和仅回环监听的认证控制端口（服务端口 + 20000）。无有效账号时不监听代理端口。HTTP、SOCKS5 为本机明文代理，禁止转发至公网。Hysteria 2、TUIC、AnyTLS 和 HTTPS Proxy 在启动时载入宝塔站点证书，续签后须重启对应服务。
- IKEv2 使用独立身份与随机 PSK，同一身份后连替换先连。客户端导出的配置面向 strongSwan `swanctl`，不是系统原生描述文件。安装前检查已有 IPsec、XFRM、网段和端口冲突，不要与其他 IPsec 实例共用。服务通过 systemd 只读挂载配置，不改系统安全策略。

### 订阅中心

1. 先创建 Xray 或公网 sing-box 账号，再前往 **订阅中心 → 创建订阅** 选择 1–128 个账号，设置名称和可选的到期时间。WireGuard、OpenVPN、IKEv2、MTProxy 和本机明文代理使用单独凭据，不加入通用代理订阅。
2. 打开 **订阅链接**，可复制、扫码或下载。自动模式根据客户端 User-Agent 识别 Clash/Mihomo 和 sing-box，其他默认 Base64。也可手选 `?format=clash`、`sing-box`、`base64` 或 `uri`。输出为节点及选择组，不会代替客户端的本地监听设置。请确认客户端内核支持所选节点。
3. 停用、过期、用尽配额或已删除的账号会被过滤。没有可用节点、链接无效或订阅到期均返回 404。**链接等同凭据**：仅通过 HTTPS 分发，外层反代与 CDN 也应对 `/sub/` 禁用缓存和日志。重置、停用或删除订阅只会阻止旧链接更新；如需撤回已下载的凭据，还须停用账号或重置账号密钥。

### OpenVPN 连接与认证

新安装的 OpenVPN 推送 DNS `8.8.8.8`。升级不会覆盖已有 `server.conf` 中的 DNS。修改服务端 DNS 后需重启 OpenVPN，客户端重新连接即可获取新设置，无需重新导入配置。

OpenVPN 仅使用 UDP 1194。部署升级时会移除 vgate 托管的旧 TCP 服务及其转发规则。请确认云安全组允许 UDP 1194。

**从 0.2.3 或更早版本升级到 0.2.4 后，所有设备都必须从「凭据」重新下载并导入 `.ovpn`，包括原纯 UDP 用户。** 旧配置不含 `tls-crypt` 密钥，无法握手。升级前备份 `/etc/vgate` 和 `/var/lib/vgate`。首次迁移会把旧配置和网络脚本备份到协议目录的 `pre-tls.*`，重启运行中的 OpenVPN，保留已停止状态、账号、证书和 DNS。后续部署校验并复用密钥，不自动轮换。

- 服务端和客户端使用 `tls-crypt`、`auth SHA512`。服务端使用 OpenSSL 的 FFDHE3072 参数文件 `dh.pem`。客户端配置包含共享控制通道密钥，请保密；无需单独复制 `tc.key` 或 `dh.pem`。不要将 `auth SHA512` 视为数据加密算法。
- OpenVPN 启动时按系统 IPv4 出口和源地址设置专用 SNAT，出口地址变更后请重启 OpenVPN。WireGuard 仍使用 MASQUERADE。

- 创建账号默认不勾选 **使用用户名和密码**。在「凭据」中下载 `.ovpn`，直接导入客户端。文件含该账号的私钥，请勿共用或公开；丢失时应立即停用或重置凭据。
- 勾选后需填写独立用户名（2–32 位，规则同账号名称）和密码（8–72 位可打印 ASCII，首尾不能有空格）。用户名在本协议内唯一。登录信息可在「凭据」中复制，不会写入配置文件。编辑同一用户名时，新密码留空表示保留原密码。
- 已有账号保留原用户名和密码。通过「更多操作」切换认证方式，保存后须重新下载并替换客户端配置。重置凭据会轮换证书或生成随机密码；仅修改备注不会更换凭据。
- 首次启用证书账号时，旧版服务会备份 `server.conf` 至 `server.conf.pre-certificate`，使用既有 CA 并在同步时重启 OpenVPN。证书模式校验受信任的客户端证书及其指纹，密码模式校验账号与密码；无凭据不能连接。升级后不要直接回退到旧版验证程序。

## 运维

```sh
# 服务器端，查看运行情况，不输出密码
systemctl status vgate-agent
journalctl -u vgate-agent -n 50
tail -n 50 /www/wwwlogs/go/vgate.log
```

忘记管理员密码时，先在宝塔停止 Go 项目，然后以运行用户执行以下命令（替换域名），再从宝塔启动项目并按首次登录流程操作：

```sh
runuser -u vgate -- env VGATE_DATA=/var/lib/vgate VGATE_HOST=panel.example.org /opt/vgate/web/vgate reset-password
```

升级前请在维护窗口暂停写入，备份 `/var/lib/vgate`、`/etc/vgate`、托管的 systemd 单元和站点扩展并加密离机保存。丢失 `key` 无法恢复已加密凭据。代码回滚可在兼容数据库的旧版本执行部署脚本；若涉及不兼容迁移，应先停服并恢复对应的整套备份。

## 账号连接与流量

- 可批量创建 1–50 个账号，批量名追加 `-01` 等后缀，冲突时整批回滚。面板中的 OpenVPN 逐个创建。账号管理指协议账号，管理后台仍为单管理员。
- 配额按上传与下载之和计，0 表示不限；可选累计或 UTC 每月 1 日重置。用尽时从服务配置和订阅移除，月初恢复仍有效且未手动停用的账号。升级前流量保留在累计值中，不回填日统计。
- **用量明细** 可从账号列表或编辑窗口打开。按 UTC 选择近 7 天、近 30 天、本月、上月、近一年或自定义日期，按日或月查看堆叠趋势、上传、下载、合计、单日峰值和有流量天数。配额按其实际周期计算，不随所选区间变化。CSV 以字节为单位，按当前范围与粒度导出，日期缺失表示无记录，不代表流量一定为零。
- 账号可组合搜索、协议和状态筛选。点击桌面表头或使用排序菜单与方向按钮，可按创建时间、名称、协议、账号状态、连接状态、最近活跃、本月或累计用量、累计上传或下载、配额使用率和到期时间排序。浏览器仅保存排序偏好；永久有效、不限流量、无活跃记录在相应排序中始终置后。
- WireGuard 可按账号设置上传、下载各 1–10000 Mbps，使用 `tc` 对托管接口按地址限速，超速丢包。公网 sing-box 服务可限制同时在线来源 IP 数（1–256），共享 NAT 算一个，保留较早的连接，每次采样最多关闭 64 个超额连接。两项均默认 0 不限。来源 IP 不等于物理设备数。面板或采集服务中断时无法及时执行配额或并发检查。
- IKEv2 按已建立的子会话计数；sing-box 只采样当前活跃连接，短连接可能未被统计。配额属于采样控制，不是严格的字节上限。
- **账号管理** 将启用权限和连接状态分开，显示当前连接时间或最近在线时间。上方汇总只统计当前筛选结果。流量从客户端视角计算，上传对应服务端接收字节，下载对应发送字节，按 1024 换算。
- 面板进程每 5 秒在后台采集，不必打开网页。SQLite 按账号保存累计值和会话计数快照；重启面板不重复累计，重置凭据保留累计值，删除账号一并删除统计。首次采样包含当时尚在运行的会话计数，不回填历史断开的连接。各协议开销口径不同，短会话、断开前最后几秒及采集中断期间的流量可能遗漏，不适用于精确计费。
- OpenVPN 使用受限的 `/run/vgate-openvpn.status`（status v3），分别匹配证书 CN 和登录用户名，忽略尚未分配地址的握手。WireGuard 用公钥关联收发计数，以最近 180 秒内有握手表示近期活跃。MTProxy 使用仅绑定 `127.0.0.1:18787` 的指标接口，不导出代理链接；不要将此端口公开或反向代理，主机本地进程可以看到用户名和计数。
- Xray 通过各服务私有的 `stats.sock` 读取每账号的上下行计数，最近 180 秒内观察到新增流量显示为「近期活跃」，不代表仍有连接。不要把此套接字转发到公网。
- 从 0.2.4 升级会预置统计配置，不强制断开隧道。已有 OpenVPN、MTProxy 在空闲时各重启一次即可，无需更换客户端配置。采集失败时显示「待采集」并保留历史累计值；检查服务状态、OpenVPN 状态文件、MTProxy 本机指标端口冲突。自定义 status 设置不会被覆盖。
- 协议中心按浏览器本地日期切换横幅：12 月 1–25 日显示圣诞主题，12 月 26–31 日迎接下一年，1 月 1–7 日显示新年祝福，其他日期使用常规主题。

## 本地开发与测试

```sh
npm ci
npm test                         # 先构建 dist，再编译并运行 Go 测试
go vet -tags nomsgpack ./...
# 可选：用本机 Xray 校验三种协议的空配置和多账号配置
XRAY_BIN=/path/to/xray go test -tags nomsgpack -run TestXrayProfiles
VGATE_DEMO=1 go run -tags nomsgpack .
# 在另一终端执行，需要本机 Chrome 且模拟环境无账号、未安装协议
npm run test:demo
```

模拟模式仅在 `127.0.0.1:8788`，使用 `.vgate-demo/` 和模拟服务，不校验登录也不执行系统操作，**禁止对外发布**。前端热更新可另开终端执行 `npm run dev`。自动测试覆盖模拟的协议生命周期、凭据格式、会话、来源校验和账号同步失败时的数据库回滚；不会在生产机安装 VPN。

隔离集成测试：在受保护的临时目录用 `VGATE_FIXTURES=/path/to/tmp go test -count=1 -tags nomsgpack -run 'TestSingConfigurations|TestIKEv2' .` 生成随机测试配置。仅在独立 Linux 测试环境运行：

- 在样本目录准备校验过的 `./sing-box`，执行 `unshare -n python3 /path/to/scripts/test-singbox.py`。
- 将 strongSwan Ubuntu 包解包到 `root/`，从 `deploy/driver.sh` 的 `SWAN` 文本段提取 `strongswan.conf`，复制 `deploy/network.sh`，执行 `unshare -mn bash /path/to/scripts/test-ikev2.sh`。
- 在有 `/etc/vgate` 目录的测试机复制 `deploy/rates.sh` 到工作目录，执行 `unshare -mn bash /path/to/scripts/test-rates.sh`。测试结束删除临时目录。

## 新增协议

在 `protocol.go` 注册 `Protocol` 并实现 `Driver` 的凭据签发、服务端条目、格式校验和客户端导出；在 `agent.go` 的 `render` 中实现固定格式输出，在 `deploy/driver.sh` 和 `deploy/network.sh` 中分别添加受限安装流程、服务生命周期与网络规则。前端根据目录生成卡片，图标可在 `src/main.tsx` 注册。补充测试后重新构建部署。不得允许网页传入可执行命令、任意路径或任意下载地址。

## 鸣谢

特别感谢 **[Nyr](https://github.com/Nyr)** 的 **[openvpn-install](https://github.com/Nyr/openvpn-install)**。在完善 vgate 的 OpenVPN 部署流程时，我们参考了该项目的 `tls-crypt`、`auth SHA512`、DH 参数配置和 IPv4 SNAT 规则。vgate 的账号管理与服务生命周期由面板自行实现。

感谢 [alexbers/mtprotoproxy](https://github.com/alexbers/mtprotoproxy) 提供 MTProxy 实现、[XTLS/Xray-core](https://github.com/XTLS/Xray-core) 提供 VLESS、VMess 与 Trojan 实现，以及 sing-box、strongSwan、WireGuard、OpenVPN 和其他开源项目的维护者。

## 许可证

vgate 采用 [MIT License](LICENSE)。使用、修改和分发时请保留原版权及许可声明。发布包内附前端和 Go 依赖的许可说明。
