import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { act } from "react";
import App from "./App";
import { createMockBackend } from "./api/mock";
import { I18nProvider } from "./i18n";

function setup(backend = createMockBackend(), lang: "zh" | "en" = "zh") {
  const user = userEvent.setup();
  render(
    <I18nProvider initial={lang}>
      <App backend={backend} pollMs={0} />
    </I18nProvider>,
  );
  return { user, backend };
}

async function importSample(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole("button", { name: "订阅" }));
  await user.type(await screen.findByLabelText("订阅链接"), "https://sub.example.com/api?token=secret");
  await user.click(screen.getByRole("button", { name: "导入" }));
  await screen.findByText(/已导入「/);
}

async function toggle(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: /^连接$/ }));
  await user.click(await screen.findByTestId("toggle-connection"));
}

describe("desktop app", () => {
  it("starts in Chinese with an empty state that points at subscriptions", async () => {
    setup();
    expect(await screen.findByText("未连接")).toBeInTheDocument();
    expect(screen.getAllByText("还没有订阅,先去添加一个吧")).toHaveLength(2);
    expect(screen.getByRole("button", { name: "添加订阅" })).toBeInTheDocument();
  });

  it("imports a subscription by URL, lists nodes, selects one, connects and disconnects", async () => {
    const { user } = setup();
    await importSample(user);
    expect(screen.getByText("sub.example.com", { selector: ".row-title" })).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "节点" }));
    const list = await screen.findByRole("listbox");
    expect(within(list).getAllByRole("option")).toHaveLength(6);
    await user.click(within(list).getByRole("option", { name: /Japan Tokyo/ }));
    await waitFor(() => expect(within(list).getByRole("option", { name: /Japan Tokyo/ })).toHaveAttribute("aria-selected", "true"));

    await toggle(user);
    await toggle(user);
    expect(await screen.findByTestId("status-text")).toHaveTextContent("未连接");
  });

  it("shows connected state and the proxy address after connecting", async () => {
    const { user } = setup();
    await importSample(user);
    await toggle(user);
    await waitFor(() => expect(screen.getByTestId("status-text")).toHaveTextContent("已连接"));
    expect(screen.getByTestId("proxy-addr")).toHaveTextContent("127.0.0.1:7890");
  });

  it("filters nodes by search", async () => {
    const { user } = setup();
    await importSample(user);
    await user.click(screen.getByRole("button", { name: "节点" }));
    await user.type(await screen.findByLabelText("搜索节点…"), "hong");
    const list = screen.getByRole("listbox");
    expect(within(list).getAllByRole("option")).toHaveLength(2);
  });

  it("shows a friendly error when import fails and keeps the form", async () => {
    const { user } = setup();
    await user.click(await screen.findByRole("button", { name: "订阅" }));
    await user.type(screen.getByLabelText("订阅链接"), "https://bad.example.com/sub");
    await user.click(screen.getByRole("button", { name: "导入" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("403");
    expect(screen.getByLabelText("订阅链接")).toHaveValue("https://bad.example.com/sub");
  });

  it("disables import for non-http URLs", async () => {
    const { user } = setup();
    await user.click(await screen.findByRole("button", { name: "订阅" }));
    await user.type(screen.getByLabelText("订阅链接"), "ftp://example.com/x");
    expect(screen.getByRole("button", { name: "导入" })).toBeDisabled();
  });

  it("explains a missing sing-box core when connecting", async () => {
    const backend = createMockBackend({ failStart: "sing-box not found: install it or set PRIMARY_SINGBOX" });
    const { user } = setup(backend);
    await importSample(user);
    await toggle(user);
    expect(await screen.findByRole("alert")).toHaveTextContent("找不到 sing-box 核心");
    expect(screen.getByTestId("status-text")).toHaveTextContent("未连接");
  });

  it("switches language and theme", async () => {
    const { user } = setup();
    await user.click(await screen.findByRole("button", { name: "English" }));
    expect(await screen.findByText("Disconnected")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Dark" }));
    expect(document.documentElement.dataset.theme).toBe("dark");
    await user.click(screen.getByRole("button", { name: "Light" }));
    expect(document.documentElement.dataset.theme).toBe("light");
  });

  it("shows core logs", async () => {
    const { user } = setup();
    await importSample(user);
    await toggle(user);
    await waitFor(() => expect(screen.getByTestId("status-text")).toHaveTextContent("已连接"));
    await user.click(screen.getByRole("button", { name: "日志" }));
    expect(await screen.findByText(/sing-box started/)).toBeInTheDocument();
  });

  it("deletes a subscription after confirmation", async () => {
    const { user } = setup();
    await importSample(user);
    await user.click(screen.getByRole("button", { name: "删除 sub.example.com" }));
    await user.click(screen.getByRole("button", { name: /确定删除订阅/ }));
    await waitFor(() => expect(screen.getByText(/还没有订阅。/)).toBeInTheDocument());
  });

  describe("traffic capture switches", () => {
    it("turns the system proxy on and off while connected, without restarting", async () => {
      const { user, backend } = setup();
      await importSample(user);
      await toggle(user);
      await waitFor(() => expect(screen.getByTestId("status-text")).toHaveTextContent("已连接"));
      const sw = screen.getByRole("switch", { name: "系统代理" });
      expect(sw).toHaveAttribute("aria-checked", "false");
      await user.click(sw);
      await waitFor(() => expect(screen.getByRole("switch", { name: "系统代理" })).toHaveAttribute("aria-checked", "true"));
      expect(backend.settings.mode).toBe("system");
      await user.click(screen.getByRole("switch", { name: "系统代理" }));
      await waitFor(() => expect(screen.getByRole("switch", { name: "系统代理" })).toHaveAttribute("aria-checked", "false"));
    });

    it("keeps the two modes exclusive", async () => {
      const { user } = setup();
      await user.click(await screen.findByRole("switch", { name: "系统代理" }));
      await waitFor(() => expect(screen.getByRole("switch", { name: "系统代理" })).toHaveAttribute("aria-checked", "true"));
      await user.click(screen.getByRole("switch", { name: "TUN 模式" }));
      await waitFor(() => expect(screen.getByRole("switch", { name: "TUN 模式" })).toHaveAttribute("aria-checked", "true"));
      expect(screen.getByRole("switch", { name: "系统代理" })).toHaveAttribute("aria-checked", "false");
    });

    it("explains a refused administrator prompt and leaves TUN off", async () => {
      const { user } = setup(createMockBackend({ failTun: "administrator permission was not granted" }));
      await user.click(await screen.findByRole("switch", { name: "TUN 模式" }));
      expect(await screen.findByRole("alert")).toHaveTextContent("没有获得管理员授权");
      expect(screen.getByRole("switch", { name: "TUN 模式" })).toHaveAttribute("aria-checked", "false");
    });

    it("connects with the saved mode and shows what the running core uses", async () => {
      const { user } = setup();
      await importSample(user);
      await user.click(screen.getByRole("button", { name: "连接" }));
      await user.click(await screen.findByRole("switch", { name: "TUN 模式" }));
      await waitFor(() => expect(screen.getByRole("switch", { name: "TUN 模式" })).toHaveAttribute("aria-checked", "true"));
      await user.click(screen.getByTestId("toggle-connection"));
      await waitFor(() => expect(screen.getByTestId("status-text")).toHaveTextContent("已连接"));
      expect(screen.getByRole("switch", { name: "TUN 模式" })).toHaveAttribute("aria-checked", "true");
    });
  });

  describe("first run core download", () => {
    it("downloads the core on its own and then allows connecting", async () => {
      const backend = createMockBackend({ coreMissing: true, delayMs: 20 });
      const { user } = setup(backend);
      await importSample(user);
      await user.click(screen.getByRole("button", { name: "连接" }));
      await waitFor(() => expect(backend.calls.installCore).toBe(1));
      await waitFor(() => expect(screen.queryByTestId("core-installing")).not.toBeInTheDocument());
      await waitFor(() => expect(screen.getByTestId("toggle-connection")).toBeEnabled());
      await user.click(screen.getByTestId("toggle-connection"));
      await waitFor(() => expect(screen.getByTestId("status-text")).toHaveTextContent("已连接"));
      expect(backend.calls.installCore).toBe(1);
    });

    it("does not download anything when a core is already there", async () => {
      const backend = createMockBackend();
      setup(backend);
      await screen.findByText("未连接");
      expect(backend.calls.installCore).toBe(0);
    });

    it("shows a failed download with a retry that succeeds", async () => {
      const backend = createMockBackend({ coreMissing: true, failInstall: "downloading: dial tcp: i/o timeout" });
      const { user } = setup(backend);
      const failed = await screen.findByTestId("core-failed");
      expect(failed).toHaveTextContent("下载 sing-box 核心失败");
      backend.options.failInstall = undefined;
      await user.click(within(failed).getByRole("button", { name: "重试下载" }));
      await waitFor(() => expect(screen.queryByTestId("core-failed")).not.toBeInTheDocument());
      expect(backend.calls.installCore).toBe(2);
    });

    it("reports a checksum mismatch as a refused install", async () => {
      const backend = createMockBackend({ coreMissing: true, failInstall: "checksum mismatch for sing-box.tar.gz: expected a, got b; refusing to install" });
      setup(backend);
      expect(await screen.findByTestId("core-failed")).toHaveTextContent("校验值不匹配");
    });
  });

  describe("settings", () => {
    it("saves the automatic update interval and the tray preference", async () => {
      const { user, backend } = setup();
      await user.click(await screen.findByRole("button", { name: "设置" }));
      const select = await screen.findByRole("combobox", { name: "订阅自动更新" });
      expect(select).toHaveValue("12");
      await user.selectOptions(select, "24");
      await waitFor(() => expect(backend.settings.auto_update_hours).toBe(24));
      await user.selectOptions(screen.getByRole("combobox", { name: "订阅自动更新" }), "0");
      await waitFor(() => expect(backend.settings.auto_update_hours).toBe(0));
      await user.click(screen.getByRole("switch", { name: "关闭窗口时留在托盘" }));
      await waitFor(() => expect(backend.settings.close_to_tray).toBe(false));
    });

    it("shows the installed core and can download it again", async () => {
      const { user, backend } = setup();
      await user.click(await screen.findByRole("button", { name: "设置" }));
      expect(await screen.findByTestId("core-version")).toHaveTextContent("sing-box 1.13.0");
      await user.click(screen.getByRole("button", { name: "重新下载最新版" }));
      await waitFor(() => expect(backend.calls.installCore).toBe(1));
      expect(await screen.findByText(/已安装 sing-box 1.13.0/)).toBeInTheDocument();
    });
  });

  describe("core that died", () => {
    async function connectWithSystemProxy(user: ReturnType<typeof userEvent.setup>) {
      await importSample(user);
      await user.click(screen.getByRole("button", { name: "连接" }));
      await user.click(await screen.findByRole("switch", { name: "系统代理" }));
      await waitFor(() => expect(screen.getByRole("switch", { name: "系统代理" })).toHaveAttribute("aria-checked", "true"));
      await user.click(screen.getByTestId("toggle-connection"));
      await waitFor(() => expect(screen.getByTestId("status-text")).toHaveTextContent("已连接"));
    }

    it("says so when the core died and the proxy was put back, and can be dismissed", async () => {
      const { user, backend } = setup();
      await connectWithSystemProxy(user);
      act(() => backend.killCore(true));
      const banner = await screen.findByTestId("core-exited");
      expect(banner).toHaveTextContent("核心意外退出了");
      expect(banner).toHaveTextContent("系统代理已自动恢复");
      expect(screen.getByTestId("status-text")).toHaveTextContent("未连接");
      await user.click(within(banner).getByRole("button", { name: "知道了" }));
      expect(screen.queryByTestId("core-exited")).not.toBeInTheDocument();
    });

    it("offers to restore the network when the proxy is still broken", async () => {
      const { user, backend } = setup();
      await connectWithSystemProxy(user);
      act(() => backend.killCore(false));
      expect(await screen.findByRole("alert")).toHaveTextContent("网络可能无法使用");
      await user.click(screen.getByTestId("restore-network"));
      await waitFor(() => expect(screen.queryByTestId("core-exited")).not.toBeInTheDocument());
    });

    it("shows the message in English too", async () => {
      const { user, backend } = setup(createMockBackend(), "en");
      await user.click(await screen.findByRole("button", { name: "Subscriptions" }));
      await user.type(await screen.findByLabelText("Subscription URL"), "https://sub.example.com/api?token=secret");
      await user.click(screen.getByRole("button", { name: "Import" }));
      await screen.findByText(/Imported “sub.example.com”/, { selector: "div" });
      await user.click(screen.getByRole("button", { name: "Connect" }));
      await user.click(await screen.findByTestId("toggle-connection"));
      await waitFor(() => expect(screen.getByTestId("status-text")).toHaveTextContent("Connected"));
      act(() => backend.killCore(true));
      expect(await screen.findByTestId("core-exited")).toHaveTextContent("stopped unexpectedly");
    });
  });

  describe("native events", () => {
    it("refreshes when the tray or the scheduler changed something", async () => {
      const { user, backend } = setup();
      await importSample(user);
      await user.click(screen.getByRole("button", { name: "连接" }));
      await backend.start();
      expect(screen.getByTestId("status-text")).toHaveTextContent("未连接");
      act(() => backend.emitChanged());
      await waitFor(() => expect(screen.getByTestId("status-text")).toHaveTextContent("已连接"));
    });

    it("shows errors from actions started in the tray", async () => {
      const { backend } = setup();
      await screen.findByText("未连接");
      act(() => backend.emitError("administrator permission was not granted"));
      expect(await screen.findByRole("alert")).toHaveTextContent("没有获得管理员授权");
    });

    it("tells the tray which language is shown", async () => {
      const { user, backend } = setup();
      await screen.findByText("未连接");
      expect(backend.calls.setLanguage.at(-1)).toBe("zh");
      await user.click(screen.getByRole("button", { name: "English" }));
      await waitFor(() => expect(backend.calls.setLanguage.at(-1)).toBe("en"));
    });
  });
});
