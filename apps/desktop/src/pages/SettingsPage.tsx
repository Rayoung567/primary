import { Download, Loader2 } from "lucide-react";
import { Switch } from "../components/Switch";
import { useI18n, type Translate } from "../i18n";
import type { Controller } from "../useController";

const PRESETS = [0, 6, 12, 24, 72];

function intervalLabel(hours: number, t: Translate): string {
  if (hours === 0) return t("prefs.off");
  if (hours % 24 === 0) return t("prefs.everyDays", { n: hours / 24 });
  return t("prefs.everyHours", { n: hours });
}

export function SettingsPage({ c }: { c: Controller }) {
  const { t } = useI18n();
  const settings = c.settings;
  const hours = settings?.auto_update_hours ?? 12;
  const options = PRESETS.includes(hours) ? PRESETS : [...PRESETS, hours].sort((a, b) => a - b);
  const installing = c.coreState === "installing";
  const running = c.status?.running ?? false;

  return (
    <div className="page">
      <section className="card">
        <div className="card-title">{t("prefs.autoUpdate")}</div>
        <div className="switch-row">
          <div className="switch-text">
            <div className="muted small-text">{t("prefs.autoUpdateDesc")}</div>
          </div>
          <select
            className="select"
            aria-label={t("prefs.autoUpdate")}
            value={hours}
            disabled={!settings}
            onChange={(e) => void c.savePreferences({ autoUpdateHours: Number(e.target.value) })}
          >
            {options.map((h) => (
              <option key={h} value={h}>
                {intervalLabel(h, t)}
              </option>
            ))}
          </select>
        </div>
      </section>

      <section className="card">
        <div className="card-title">{t("core.title")}</div>
        <div className="switch-row">
          <div className="switch-text">
            {c.core?.installed ? (
              <>
                <div className="switch-label" data-testid="core-version">
                  {t("core.ready", { version: c.core.version ?? "" })}
                </div>
                <div className="muted small-text">
                  {t("core.path")}: <code>{c.core.path}</code>
                </div>
              </>
            ) : (
              <div className="switch-label">{t("core.notInstalled")}</div>
            )}
            <div className="muted small-text">{t("core.verified")}</div>
          </div>
          <button className="btn small" disabled={installing || running} onClick={() => void c.installCore(true)}>
            {installing ? <Loader2 size={15} className="spin" /> : <Download size={15} />}
            {installing ? t("core.updating") : t("core.update")}
          </button>
        </div>
      </section>

      <section className="card">
        <div className="card-title">{t("prefs.window")}</div>
        <Switch
          label={t("prefs.closeToTray")}
          description={t("prefs.closeToTrayDesc")}
          checked={settings?.close_to_tray ?? true}
          disabled={!settings}
          onChange={(next) => void c.savePreferences({ closeToTray: next })}
          testId="switch-close-to-tray"
        />
      </section>
    </div>
  );
}
