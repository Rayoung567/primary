# 架构说明

本文描述 Phase 1(CLI MVP)的结构,以及为后续阶段预留的扩展点。决策背景见项目的设计调研文档;这里只记录结论。

## 决策摘要

| 项目 | 结论 |
|---|---|
| 许可证 | GPL-3.0 |
| 核心 | 仅 sing-box(>= 1.12),作为**独立子进程**运行,不嵌入;通过 `runner.Core` 接口隔离 |
| 语言 | Go |
| 桌面 GUI(Phase 2) | Tauri v2 + React/TypeScript,Go 作为 sidecar,GUI 不含业务逻辑 |
| 首发平台 | CLI + 桌面(Windows / macOS / Linux);Android、iOS 之后 |
| 流量接管 | Phase 1:本地 `mixed`(HTTP+SOCKS)入站;TUN 与系统代理设置在 Phase 2 |
| 遥测 | 无;订阅转换仅在本地进行 |
| 品牌 | `primary` 为代号,正式名称待定,不含 "sing-box" |

## 数据流

```
订阅 URL / 文件
   │  fetch(UA、ETag、响应头元数据、大小限制、日志脱敏)
   ▼
adapters(格式嗅探:clash YAML → base64/URI 列表)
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
core/adapters/     订阅格式适配器注册表(Adapter: Name / Sniff / Parse)
core/compile/      IR → sing-box 配置,输出确定(golden 测试)
core/runner/       Core 接口、sing-box 子进程实现、pid 管理、Controller 客户端
core/storage/      本地 profile 与状态(原子写入,0600)
testdata/          合成订阅样本与 golden 文件
apps/desktop/      桌面应用(Tauri v2 + React/TS),以 sidecar 方式调用 `primary` CLI;见其 README
```

## 扩展点

- **新增订阅格式**(如自有订阅格式 `primary.subscription` v1、sing-box JSON、SIP008):在 `core/adapters` 实现 `Adapter` 并加入 `registry`;`Sniff` 要便宜且不误判。自有格式即 IR 的版本化序列化,另需 JSON Schema 与导出器。编译器与 CLI 无需改动。
- **新增协议**:在 `ir` 增加选项结构 → 各适配器解析 → `compile.outbound` 输出。
- **新增核心**(如 mihomo):实现 `runner.Core` 与对应的 `compile.*`。
- **GUI**:`apps/desktop`(Tauri)把 `primary` 作为 sidecar,只通过 CLI 命令与 `--json` 输出通信,复用 `core/service`,自身不含业务逻辑;特权操作(TUN、系统代理)将放入单独的 `cmd/primaryd`。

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
