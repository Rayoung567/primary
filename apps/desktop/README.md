# apps/desktop

桌面应用:**Tauri v2**(Rust 外壳)+ **React / TypeScript / Vite** 前端。界面默认中文,可切换英文;支持浅色 / 深色 / 跟随系统。

应用本身不含订阅、配置或代理逻辑。它把 Go 的 `primary` 命令行程序作为 **sidecar** 一起打包,并只通过它的命令(`list --json`、`status --json`、`import`、`select`、`start`、`stop`、`logs` 等)工作,所以 GUI 与 CLI 行为一致,数据目录也共用(`~/.config/primary` 等,可用 `PRIMARY_HOME` 覆盖)。

## 功能(MVP)

- 通过 URL 导入订阅、更新、切换、删除
- 节点列表、搜索、选择(含“自动选择”);已连接时节点切换立即生效
- 连接 / 断开,显示连接状态、当前节点、本地代理地址、订阅流量与到期时间
- 查看 sing-box 日志
- 关闭窗口时会停止正在运行的 sing-box

暂不包含(后续阶段):系统代理设置、TUN、托盘、自动下载 sing-box。当前需要自行安装 sing-box ≥ 1.12(`PRIMARY_SINGBOX`、数据目录 `bin/` 或 `PATH`);找不到时界面会给出提示。

## 结构

```
src/                    React 前端
  api/                  Backend 接口;tauri.ts(invoke)与 mock.ts(测试 / 浏览器预览)
  pages/ components/    连接、节点、订阅、日志页面
  i18n/ theme.ts        中英文文案、主题
  useController.ts      状态与动作(轮询状态、导入、连接……)
src-tauri/              Rust 外壳
  src/cli.rs            定位并调用 sidecar、错误信息提取、参数校验
  src/lib.rs            Tauri 命令(每个命令对应一条固定的 CLI 调用)
scripts/prepare-sidecar.mjs   用 Go 构建 cmd/primary 并放到 src-tauri/binaries/
```

Rust 命令只暴露固定的几个操作,订阅名和 URL 在启动进程前校验,并用 `--` 传给 CLI,避免被当作参数。

## 开发

需要 Node 22+、Go、Rust(stable)。Linux 另需 WebKitGTK 等系统库,见 [Tauri 文档](https://v2.tauri.app/start/prerequisites/#linux)。

```bash
cd apps/desktop
npm ci
npm run tauri:dev        # 构建 sidecar 并启动应用(热更新前端)
npm test                 # 前端测试(vitest,使用内存中的 mock 后端)
npm run typecheck
npm run tauri:build      # 打包安装程序
cd src-tauri && cargo test
```

只看界面时可以 `npm run dev`,在普通浏览器打开;此时使用内存 mock 后端,不会连接任何真实服务。

`PRIMARY_BIN` 可指定要用的 `primary` 可执行文件;默认使用与应用同目录的 sidecar,其次 `PATH`。

---

**English:** a Tauri v2 + React/TypeScript desktop front end. It bundles the Go `primary` CLI as a sidecar and talks to it only through CLI commands (`--json` output), so it has no subscription or proxy logic of its own. See the Chinese text above for layout and development commands (`npm ci`, `npm run tauri:dev`, `npm test`).
