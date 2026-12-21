import { useEffect, useMemo, useState } from "react";
import { createMockBackend } from "./api/mock";
import { createTauriBackend, isTauri } from "./api/tauri";
import type { Backend } from "./api/types";
import { NoticeBar } from "./components/Notice";
import { Sidebar, type Page } from "./components/Sidebar";
import { useI18n } from "./i18n";
import { ConnectPage } from "./pages/ConnectPage";
import { LogsPage } from "./pages/LogsPage";
import { NodesPage } from "./pages/NodesPage";
import { SettingsPage } from "./pages/SettingsPage";
import { SubscriptionsPage } from "./pages/SubscriptionsPage";
import { useTheme } from "./theme";
import { useController } from "./useController";

const titles = {
  connect: "nav.connect",
  nodes: "nav.nodes",
  subscriptions: "nav.subscriptions",
  logs: "nav.logs",
  settings: "nav.settings",
} as const;

export interface AppProps {
  backend?: Backend;
  pollMs?: number;
}

export default function App({ backend: provided, pollMs }: AppProps) {
  const { t, lang } = useI18n();
  const backend = useMemo(() => provided ?? (isTauri() ? createTauriBackend() : createMockBackend()), [provided]);
  const [theme, setTheme] = useTheme();
  const [page, setPage] = useState<Page>("connect");
  const c = useController(backend, t, pollMs);

  useEffect(() => {
    backend.setLanguage(lang);
  }, [backend, lang]);

  return (
    <div className="app">
      <Sidebar
        page={page}
        onPage={(p) => {
          c.dismissNotice();
          setPage(p);
        }} running={c.status?.running ?? false}
        theme={theme}
        onTheme={setTheme}
      />
      <main className="main">
        <header className="page-head">
          <h2>{t(titles[page])}</h2>
        </header>
        <NoticeBar notice={c.notice} onClose={c.dismissNotice} />
        {!c.loaded ? (
          <div className="empty flat">{t("common.loading")}</div>
        ) : page === "connect" ? (
          <ConnectPage c={c} onAddProfile={() => setPage("subscriptions")} />
        ) : page === "nodes" ? (
          <NodesPage c={c} />
        ) : page === "subscriptions" ? (
          <SubscriptionsPage c={c} />
        ) : page === "settings" ? (
          <SettingsPage c={c} />
        ) : (
          <LogsPage backend={backend} pollMs={pollMs} />
        )}
      </main>
    </div>
  );
}
