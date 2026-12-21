# primary

[English](README.en.md) | 简体中文

`primary` 是一个开源的代理/VPN 订阅管理工具:导入订阅、转换为 [sing-box](https://github.com/SagerNet/sing-box) 配置,并管理 sing-box 进程。`primary` 只是项目代号,正式产品名待定。

> 状态:**CLI 阶段**(订阅格式、核心下载、系统代理、TUN 已具备)。桌面应用见 [apps/desktop](apps/desktop);移动端在后续阶段推进,见 [docs/architecture.md](docs/architecture.md)。

## 功能

- 订阅导入与更新:`http(s)` 链接或本地文件
  - base64 / 明文 URI 列表:`ss://`(SIP002 与旧格式)、`vmess://`、`vless://`(含 REALITY)、`trojan://`、`hysteria2://`(`hy2://`)
  - Clash / mihomo YAML(仅 `proxies`;`proxy-groups`、`rules` 会给出警告而不转换)
  - sing-box JSON(提取代理出站)、SIP008(Shadowsocks)
  - 本项目自有格式 `primary.subscription` v1([格式说明](docs/subscription-format.md)、[JSON Schema](spec/subscription.v1.schema.json));任意订阅可用 `primary export --format primary` 转换为该格式
  - 解析 `Subscription-Userinfo`、`Profile-Update-Interval`、`Content-Disposition` 等响应头;支持 `ETag`;更新失败保留上一份可用订阅
- 编译为 sing-box 配置:本地 HTTP+SOCKS(`mixed`)入站、自动测速(`urltest`)+ 手动选择(`selector`)、私网直连
- 管理 sing-box:前台运行、后台启动/停止/重启、状态、日志、运行时切换节点
- 桌面应用(`apps/desktop`):首次运行自动下载并校验核心、系统代理 / TUN 开关、系统托盘(连接 / 断开)、订阅定时自动更新;安装包见 [Releases](../../releases) 或 Actions 的 `Release` 工作流产物(暂未代码签名)
- `primary settings`:查看 / 修改流量接管方式与订阅自动更新间隔(CLI 与桌面应用共用)
- `primary core install`:从官方 Release 下载 sing-box,**校验 SHA-256** 后安装到数据目录(校验失败或无校验值时拒绝安装)
- 流量接管方式三选一:仅本地代理(默认)、`--system-proxy`(设置系统代理,停止时恢复原设置;GNOME 系 Linux / macOS / Windows)、`--tun`(TUN 全局接管,需管理员权限)
- 所有转换在本地完成,**无遥测**;日志与错误信息不会包含订阅 URL 中的 token

## 安装与使用

需要 Go 1.22+ 与 sing-box **1.12 或更新版本**:运行 `primary core install` 即可下载并校验;也可用 `--core`、环境变量 `PRIMARY_SINGBOX`、`<数据目录>/bin/` 或 `PATH` 指定自己的。

```bash
go install github.com/Rayoung567/primary/cmd/primary@latest
# 或在源码目录:go build -o primary ./cmd/primary

primary core install            # 下载并校验 sing-box
primary import work "https://example.com/sub?token=..."   # 导入(自动识别格式)
primary list                    # 查看订阅;`primary list work` 查看节点
primary select 3                # 按编号/名称/子串选择节点,或 `auto`
primary start                   # 后台启动,本地代理默认 127.0.0.1:7890
primary start --system-proxy    # 同时设置系统代理(stop 时自动恢复)
sudo primary --home ~/.config/primary start --tun   # TUN 全局模式
primary status
primary update --via-proxy      # 经已运行的代理更新订阅
primary restart                 # 更新后应用
primary stop
```

核心意外退出(被杀、崩溃)时系统代理会被自动恢复;`status` 会提示“核心已意外退出”,若代理仍残留可用 `status --repair` 或 `stop` 恢复。

其他命令:`run`(前台运行)、`export`(输出 sing-box 配置,或 `--format primary`)、`sysproxy on|off`、`core info`、`use`、`remove`、`logs`、`version`。`list` 与 `status` 支持 `--json`。

数据目录:用户配置目录下的 `primary/`(Linux:`~/.config/primary`),可用 `--home` 或 `PRIMARY_HOME` 覆盖。订阅文件以 `0600` 权限保存,因为其中含有访问令牌与节点凭据。

## 开发

```bash
go vet ./... && go test ./...
# 用真实 sing-box 校验生成的配置:
PRIMARY_SINGBOX=/path/to/sing-box go test -tags integration ./core/compile
# 更新 golden 文件:
go test ./core/compile -update
```

测试样本全部是合成数据(`example.com` / 虚构 UUID),不含任何真实节点。

## 许可证与合规

本项目以 [GPL-3.0](LICENSE) 发布。`primary` 以独立子进程方式调用 sing-box(同样为 GPL-3.0,另有名称使用附加条款),不嵌入其代码;产品名称不会包含 "sing-box"。第三方依赖见 [THIRD_PARTY.md](THIRD_PARTY.md)。

此类工具在部分司法辖区的分发或使用可能受到法律限制,请自行确认并遵守当地法律法规。
