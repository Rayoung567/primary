# primary

[English](README.en.md) | 简体中文

`primary` 是一个开源的代理/VPN 订阅管理工具:导入订阅、转换为 [sing-box](https://github.com/SagerNet/sing-box) 配置,并管理 sing-box 进程。`primary` 只是项目代号,正式产品名待定。

> 状态:**Phase 1(CLI MVP)**。桌面应用见 [apps/desktop](apps/desktop);TUN、系统代理设置、移动端在后续阶段推进,见 [docs/architecture.md](docs/architecture.md)。

## 功能(Phase 1)

- 订阅导入与更新:`http(s)` 链接或本地文件
  - base64 / 明文 URI 列表:`ss://`(SIP002 与旧格式)、`vmess://`、`vless://`(含 REALITY)、`trojan://`、`hysteria2://`(`hy2://`)
  - Clash / mihomo YAML(仅 `proxies`;`proxy-groups`、`rules` 会给出警告而不转换)
  - 解析 `Subscription-Userinfo`、`Profile-Update-Interval`、`Content-Disposition` 等响应头;支持 `ETag`;更新失败保留上一份可用订阅
- 编译为 sing-box 配置:本地 HTTP+SOCKS(`mixed`)入站、自动测速(`urltest`)+ 手动选择(`selector`)、私网直连
- 管理 sing-box:前台运行、后台启动/停止/重启、状态、日志、运行时切换节点
- 所有转换在本地完成,**无遥测**;日志与错误信息不会包含订阅 URL 中的 token

## 安装与使用

需要 Go 1.22+ 与 sing-box **1.12 或更新版本**(需单独安装;可用 `--core`、环境变量 `PRIMARY_SINGBOX`、`<数据目录>/bin/` 或 `PATH` 指定)。

```bash
go install github.com/Rayoung567/primary/cmd/primary@latest
# 或在源码目录:go build -o primary ./cmd/primary

primary import work "https://example.com/sub?token=..."   # 导入(自动识别格式)
primary list                    # 查看订阅;`primary list work` 查看节点
primary select 3                # 按编号/名称/子串选择节点,或 `auto`
primary start                   # 后台启动,本地代理默认 127.0.0.1:7890
primary status
primary update --via-proxy      # 经已运行的代理更新订阅
primary restart                 # 更新后应用
primary stop
```

其他命令:`run`(前台运行)、`export`(输出 sing-box 配置)、`use`、`remove`、`logs`、`version`。`list` 与 `status` 支持 `--json`。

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
