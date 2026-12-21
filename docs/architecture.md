# 架构说明

本文描述 CLI 阶段的结构,以及为后续阶段预留的扩展点。决策背景见项目的设计调研文档;这里只记录结论。

## 决策摘要

| 项目 | 结论 |
|---|---|
| 许可证 | GPL-3.0 |
| 核心 | 仅 sing-box(>= 1.12),作为**独立子进程**运行,不嵌入;通过 `runner.Core` 接口隔离 |
| 语言 | Go |
| 桌面 GUI(Phase 2) | Tauri v2 + React/TypeScript,Go 作为 sidecar,GUI 不含业务逻辑 |
| 首发平台 | CLI + 桌面(Windows / macOS / Linux);Android、iOS 之后 |
| 流量接管 | 三选一:本地 `mixed`(HTTP+SOCKS)入站(默认)、系统代理(`--system-proxy`,停止时恢复)、TUN(`--tun`,需管理员权限)。TUN 的特权助手(`primaryd`,让 GUI 无需整体提权)留给桌面阶段 |
| 遥测 | 无;订阅转换仅在本地进行 |
| 品牌 | `primary` 为代号,正式名称待定,不含 "sing-box" |

## 数据流

```
订阅 URL / 文件
   │  fetch(UA、ETag、响应头元数据、大小限制、日志脱敏)
   ▼
adapters(格式嗅探:primary / sing-box JSON / SIP008 → clash YAML → base64/URI 列表)
   ▼
ir.Subscription(协议无关节点 + 元数据 + 警告)  ← 缓存于 storage.Profile
   ▼
compile.SingBox(IR → sing-box JSON:mixed 入站、urltest + selector、私网直连)
   ▼
runner.SingBox(check / run / 后台 start / stop)  +  Controller(经本地 API 切换节点)
```

## 包结构

```
cmd/primary/       CLI(cobra),只做参数解析与输出
core/service/      应用层门面:import/update/select/prepare/start/stop/status(CLI 与未来 GUI 共用)
core/ir/           中间表示,可 JSON 序列化;含 Group/Rule 预留字段与 Extra 保留字段
core/fetch/        HTTP 拉取与响应头元数据
core/adapters/     订阅格式适配器注册表(Adapter: Name / Sniff / Parse):primary、singbox、sip008、clash、base64uri
core/compile/      IR → sing-box 配置,输出确定(golden 测试)
core/runner/       Core 接口、sing-box 子进程实现、pid 管理、Controller 客户端
core/coreinstall/  下载 sing-box 官方 Release,SHA-256 校验后安装
core/sysproxy/     系统代理(GNOME gsettings / macOS networksetup / Windows 注册表),保存并恢复原设置
core/storage/      本地 profile 与状态(原子写入,0600)
spec/              自有订阅格式的 JSON Schema
testdata/          合成订阅样本与 golden 文件
apps/desktop/      桌面应用(Tauri v2 + React/TS),以 sidecar 方式调用 `primary` CLI;见其 README
```

## 扩展点

- **新增订阅格式**:在 `core/adapters` 实现 `Adapter` 并加入 `registry`;`Sniff` 要便宜且不误判。编译器与 CLI 无需改动。自有格式 `primary.subscription` 即 IR 的版本化序列化,见 [subscription-format.md](subscription-format.md)。
- **新增协议**:在 `ir` 增加选项结构 → 各适配器解析 → `compile.outbound` 输出。
- **新增核心**(如 mihomo):实现 `runner.Core` 与对应的 `compile.*`。
- **GUI**:`apps/desktop`(Tauri)把 `primary` 作为 sidecar,只通过 CLI 命令与 `--json` 输出通信,复用 `core/service`,自身不含业务逻辑;特权操作(TUN)后续放入单独的 `cmd/primaryd`,UI 不提权。

## 配置生成约定

- 目标 sing-box >= 1.12:DNS 使用带 `type` 的新格式,`route.default_domain_resolver`,`route.rules` 使用 `action: sniff`。`primary` 启动前检查版本并用 `sing-box check` 校验。
- 出站 tag 即节点名;重名加 ` (2)` 后缀,与保留 tag(`proxy`、`auto`、`direct`)冲突时同样处理。
- 控制器 API 仅监听 `127.0.0.1` 并使用随机密钥,防止本机网页跨站访问。
- 规则分流目前固定为"私网直连,其余走 `proxy` 选择器";Clash 的 `proxy-groups` / `rules` 不转换,会产生警告。

## 安全要点

- 订阅内容是不可信输入:解析器对畸形输入只跳过并告警,有 fuzz 测试;不执行任何脚本。
- 订阅 URL 含 token:错误与日志中只显示 `scheme://host/...`;profile 文件权限 `0600`(系统钥匙串集成留待后续)。
- 拉取只接受 `http`/`https`,并限制响应大小(16 MiB)与超时。
- 更新失败不会覆盖上一份可用订阅。

## 流量接管与清理

- **系统代理**:启用前保存原设置到 `run/sysproxy.json`;`stop`、前台 `run` 退出时恢复。若上次异常退出(核心已不在运行),下次 `start`/`run` 会先自动恢复残留设置;也可手动 `primary sysproxy off`。
- **TUN**:`--tun` 在 `mixed` 入站之外增加 `tun` 入站(`auto_route` + `strict_route`),应用 DNS 通过代理(DoH),代理服务器自身域名用本地解析器,避免回环。需要管理员权限:Unix 上提前检测 root 并给出 `sudo` 提示;以 sudo 运行时请带上同一个 `--home`。TUN 与 `--system-proxy` 互斥。
- 平台说明:系统代理在 Linux 仅支持 GNOME 系桌面(gsettings),其他桌面请手动指向本地端口;macOS 对所有启用的网络服务生效;Windows 修改当前用户的 Internet 设置。
- 核心下载只接受 HTTPS,校验 Release 随附的 SHA-256(或 `--sha256` 指定值),只读取压缩包内的 `sing-box` 可执行文件,不按压缩包路径写文件。
