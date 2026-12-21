import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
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
  await user.type(screen.getByLabelText("订阅链接"), "https://sub.example.com/api?token=secret");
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
});
