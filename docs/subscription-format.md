# primary 订阅格式 v1

自有订阅格式 `primary.subscription`,是中间表示(IR)的版本化 JSON 序列化。JSON Schema:[`spec/subscription.v1.schema.json`](../spec/subscription.v1.schema.json)。示例:[`testdata/subscriptions/primary.json`](../testdata/subscriptions/primary.json)(合成数据)。

## 结构

```json
{
  "format": "primary.subscription",
  "version": 1,
  "meta": { "name": "…", "update_interval_hours": 12, "upload": 0, "download": 0, "total": 0, "expire": 0, "web_page": "…" },
  "nodes": [
    { "name": "…", "protocol": "trojan", "server": "example.com", "port": 443,
      "trojan": { "password": "…" },
      "tls": { "server_name": "…", "alpn": ["h2"], "fingerprint": "chrome" },
      "transport": { "type": "ws", "path": "/ws", "host": "…" } }
  ]
}
```

- `protocol`:`shadowsocks` / `vmess` / `vless` / `trojan` / `hysteria2`;协议专属字段放在同名对象里(如 `vless`),传输层与 TLS(含 REALITY)为通用的 `transport`、`tls`。
- `meta` 与 HTTP 响应头 `Subscription-Userinfo`、`Profile-Update-Interval` 等价;`total`/`expire` 为 0 表示不限/未知。服务端同时发出这些响应头时,以响应头为准。
- `groups`、`rules` 为保留字段(selector/urltest 分组与路由规则),当前客户端读取但不使用。

## 兼容性规则

- 解析方**必须忽略未知字段**;`version` 只在不兼容变更时递增。客户端遇到更高的 `version` 会提示升级而不是猜测。
- 无法识别或不合法的节点被跳过并记录警告,不影响其他节点。
- 签名(Ed25519)与 `min_client_version` 留待后续版本,不影响 v1 文档的有效性。

## 转换

```bash
primary import work <url|file>           # 自动识别,自有格式也可直接导入
primary export --format primary -p work  # 任意来源的订阅 → 自有格式
```
