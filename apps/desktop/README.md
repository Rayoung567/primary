# apps/desktop

桌面应用:**Tauri v2**(Rust 外壳)+ **React / TypeScript / Vite** 前端。界面默认中文,可切换英文;支持浅色 / 深色 / 跟随系统。

应用本身不含订阅、配置或代理逻辑。它把 Go 的 `primary` 命令行程序作为 **sidecar** 一起打包,并只通过它的命令(`list --json`、`status --json`、`import`、`select`、`start`、`stop`、`logs` 等)工作,所以 GUI 与 CLI 行为一致,数据目录也共用(`~/.config/primary` 等,可用 `PRIMARY_HOME` 覆盖)。

## 功能

- 通过 URL 导入订阅、更新、切换、删除;节点列表、搜索、选择(含“自动选择”);已连接时节点切换立即生效
- **首次运行自动下载 sing-box 核心**(调用 `primary core install`):下载后校验官方发布的 SHA-256,不匹配则拒绝安装;失败时界面给出重试按钮。已有可用核心(`PRIMARY_SINGBOX`、数据目录 `bin/`、`PATH`)时不会下载
- **系统代理开关**与 **TUN 开关**(互斥,对应 `--system-proxy` / `--tun`):连接前后都可切换。系统代理在已连接时即时生效,不中断连接;TUN 需要管理员权限,开启和关闭时由系统弹出授权窗口(Linux 用 `pkexec`,macOS 用系统授权对话框,Windows 用 UAC)。授权被拒绝时保持原状态
- **系统托盘**:菜单里有状态、连接、断开、系统代理 / TUN 开关、打开主窗口、退出;语言跟随窗口。关闭窗口默认留在托盘继续运行(可在「设置」里关闭);从托盘退出会断开连接并恢复系统代理
- **订阅自动更新**:后台按「设置」里的间隔(默认 12 小时,可选关闭 / 6 小时 / 24 小时 / 3 天)更新有链接的订阅;失败时保留旧数据并稍后再试;内容变化且正在连接时自动重连以使用新节点(TUN 下需要授权,所以等到下次连接再生效)
- 查看 sing-box 日志;中文界面,可切换英文;浅色 / 深色 / 跟随系统

偏好(接管方式、更新间隔、关闭窗口行为)保存在数据目录的 `settings.json`,也可用 `primary settings` 查看 / 修改。

已知限制:TUN 的特权助手(`primaryd`)尚未实现,当前每次开启 / 关闭 TUN 都会请求一次授权,且 sing-box 以管理员身份运行时执行的是数据目录里的文件;Linux 的系统代理仅支持 GNOME 系桌面;安装包暂未代码签名。

## 结构

```
src/                    React 前端
  api/                  Backend 接口;tauri.ts(invoke / 事件)与 mock.ts(测试 / 浏览器预览)
  pages/ components/    连接、节点、订阅、日志、设置页面
  i18n/ theme.ts        中英文文案、主题
  useController.ts      状态与动作(轮询状态、导入、连接……)
src-tauri/              Rust 外壳
  src/cli.rs            定位并调用 sidecar、错误信息提取、参数校验
  src/lib.rs            Tauri 命令、应用生命周期(托盘、关闭到托盘、单实例、后台线程)
  src/ops.rs            连接 / 断开 / 切换接管方式 / 定时更新(顺序化的 CLI 调用,决策为可测试的纯函数)
  src/elevate.rs        以管理员身份运行 CLI(pkexec / osascript / PowerShell RunAs)
  src/tray.rs           托盘图标与菜单
  src/settings.rs       偏好的解析与接管方式到 CLI 参数的映射
scripts/prepare-sidecar.mjs   用 Go 构建 cmd/primary 并放到 src-tauri/binaries/
```

Rust 命令只暴露固定的几个操作(`PRIMARY_ELEVATE` 可在开发 / 测试时替代系统授权,例如 `sudo -n`),订阅名和 URL 在启动进程前校验,并用 `--` 传给 CLI,避免被当作参数。

## 开发

需要 Node 22+、Go、Rust(stable)。Linux 另需 WebKitGTK 等系统库,见 [Tauri 文档](https://v2.tauri.app/start/prerequisites/#linux)。

```bash
cd apps/desktop
npm ci
npm run tauri:dev        # 构建 sidecar 并启动应用(热更新前端)
npm test                 # 前端测试(vitest,使用内存中的 mock 后端)
npm run typecheck
npm run tauri:build      # 打包安装程序(当前平台)
cd src-tauri && cargo test
```

只看界面时可以 `npm run dev`,在普通浏览器打开;此时使用内存 mock 后端,不会连接任何真实服务。

`PRIMARY_BIN` 可指定要用的 `primary` 可执行文件;默认使用与应用同目录的 sidecar,其次 `PATH`。


## 发布安装包

`.github/workflows/release.yml` 为 Linux(deb、rpm、AppImage)、macOS(arm64 / x64 的 dmg)、Windows(NSIS 安装程序、msi)构建安装包,并附 SHA-256 校验文件。在 Actions 页手动运行 `Release`(或推送 `v*` 标签)即可在运行结果的 Artifacts 里下载;推送标签时还会创建一个草稿 GitHub Release。标签必须与 `src-tauri/tauri.conf.json` 里的版本一致(例如 `v0.1.0`)。安装包暂未代码签名,首次打开时 macOS 与 Windows 会给出安全提示。

---

**English:** a Tauri v2 + React/TypeScript desktop front end that bundles the Go `primary` CLI as a sidecar and talks to it only through CLI commands (`--json` output). It downloads and checksum-verifies sing-box on first run, has system proxy and TUN switches (TUN asks the OS for administrator permission), a tray icon with connect / disconnect, scheduled subscription updates, and Chinese / English UI. The `Release` workflow builds installers for Linux, macOS and Windows as downloadable artifacts. See the Chinese text above for layout and development commands (`npm ci`, `npm run tauri:dev`, `npm test`).
