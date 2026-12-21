import { Globe, Link2, Monitor, Moon, ScrollText, Settings, Shield, Sun, type LucideIcon } from "lucide-react";
import { useI18n, type MessageKey } from "../i18n";
import type { ThemeMode } from "../theme";

export type Page = "connect" | "nodes" | "subscriptions" | "logs" | "settings";

const items: { page: Page; icon: LucideIcon; label: MessageKey }[] = [
  { page: "connect", icon: Shield, label: "nav.connect" },
  { page: "nodes", icon: Globe, label: "nav.nodes" },
  { page: "subscriptions", icon: Link2, label: "nav.subscriptions" },
  { page: "logs", icon: ScrollText, label: "nav.logs" },
  { page: "settings", icon: Settings, label: "nav.settings" },
];

const themes: { mode: ThemeMode; icon: LucideIcon; label: MessageKey }[] = [
  { mode: "system", icon: Monitor, label: "settings.theme.system" },
  { mode: "light", icon: Sun, label: "settings.theme.light" },
  { mode: "dark", icon: Moon, label: "settings.theme.dark" },
];

interface Props {
  page: Page;
  onPage(p: Page): void;
  running: boolean;
  theme: ThemeMode;
  onTheme(m: ThemeMode): void;
}

export function Sidebar({ page, onPage, running, theme, onTheme }: Props) {
  const { t, lang, setLang } = useI18n();
  return (
    <aside className="sidebar">
      <div className="brand">
        <span className="brand-mark" aria-hidden />
        <span className="brand-name">{t("app.name")}</span>
        <span className={`dot ${running ? "on" : ""}`} title={running ? t("status.connected") : t("status.disconnected")} />
      </div>
      <nav className="nav" aria-label="main">
        {items.map(({ page: p, icon: Icon, label }) => (
          <button key={p} className={`nav-item ${page === p ? "active" : ""}`} onClick={() => onPage(p)} aria-current={page === p ? "page" : undefined}>
            <Icon size={18} />
            <span>{t(label)}</span>
          </button>
        ))}
      </nav>
      <div className="sidebar-foot">
        <div className="field-label">{t("settings.theme")}</div>
        <div className="segmented" role="group" aria-label={t("settings.theme")}>
          {themes.map(({ mode, icon: Icon, label }) => (
            <button key={mode} className={theme === mode ? "active" : ""} onClick={() => onTheme(mode)} aria-pressed={theme === mode} title={t(label)} aria-label={t(label)}>
              <Icon size={15} />
            </button>
          ))}
        </div>
        <div className="field-label">{t("settings.language")}</div>
        <div className="segmented" role="group" aria-label={t("settings.language")}>
          <button className={lang === "zh" ? "active" : ""} onClick={() => setLang("zh")} aria-pressed={lang === "zh"}>
            中文
          </button>
          <button className={lang === "en" ? "active" : ""} onClick={() => setLang("en")} aria-pressed={lang === "en"}>
            English
          </button>
        </div>
      </div>
    </aside>
  );
}
