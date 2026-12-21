import { AlertCircle, Check, Copy, Link2, Loader2, Power } from "lucide-react";
import { useState } from "react";
import { formatBytes } from "../format";
import { Switch } from "../components/Switch";
import { useI18n } from "../i18n";
import type { Controller } from "../useController";

export function ConnectPage({ c, onAddProfile }: { c: Controller; onAddProfile(): void }) {
  const { t, lang } = useI18n();
  const [copied, setCopied] = useState(false);
  const [dismissedExit, setDismissedExit] = useState("");
  const { status, active, busy } = c;
  const running = status?.running ?? false;
  const transitioning = busy === "connecting" || busy === "disconnecting";
  const coreBusy = c.coreState === "checking" || c.coreState === "installing";
  const modeBusy = busy === "mode";
  const state = busy === "connecting" ? "connecting" : busy === "disconnecting" ? "disconnecting" : running ? "connected" : "disconnected";
  const exit = !running && !transitioning ? status?.core_exited : undefined;
  const exitFixed = exit?.proxy_restored === true && !status?.stale_proxy;
  const proxy = status ? `${status.listen_addr}:${status.listen_port}` : "127.0.0.1:7890";

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(proxy);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      /* clipboard unavailable */
    }
  };

  const selected = status?.selected && status.selected !== "auto" ? status.selected : "";
  const live = running && status?.current && status.current !== "auto" ? status.current : "";
  const nodeLabel = live || selected || t("connect.nodeAuto");
  const meta = status?.meta;
  const used = (meta?.upload ?? 0) + (meta?.download ?? 0);
  const total = meta?.total ?? 0;
  const pct = total > 0 ? Math.min(100, (used / total) * 100) : 0;

  return (
    <div className="page">
      <section className={`hero ${state}`}>
        <div className="hero-orb" aria-hidden>
          <Power size={44} strokeWidth={2.2} />
        </div>
        <div className="hero-text">
          <h1 data-testid="status-text">{t(`status.${state}` as const)}</h1>
          <p className="muted">
            {active ? (
              <>
                {t("connect.node")}: <strong>{nodeLabel}</strong>
              </>
            ) : (
              t("connect.noProfile")
            )}
          </p>
        </div>
        {active ? (
          <button
            data-testid="toggle-connection"
            className={`btn big ${running ? "danger" : "primary"}`}
            disabled={transitioning || !status || (!running && coreBusy)}
            onClick={() => void (running ? c.disconnect() : c.connect())}
          >
            {transitioning && <Loader2 size={18} className="spin" />}
            {running ? t("connect.disconnect") : t("connect.button")}
          </button>
        ) : (
          <button className="btn big primary" onClick={onAddProfile}>
            {t("connect.addProfile")}
          </button>
        )}
      </section>

      {exit && (exitFixed ? dismissedExit !== exit.at : true) && (
        <div className={`banner ${exitFixed ? "" : "error"}`} role={exitFixed ? "status" : "alert"} data-testid="core-exited">
          <AlertCircle size={18} />
          <div className="banner-text">
            <strong>{t("connect.exited")}</strong>
            <div className="small-text">{exitFixed ? t("connect.exitedRestored") : t("connect.exitedBroken")}</div>
          </div>
          {exitFixed ? (
            <button className="btn small" onClick={() => setDismissedExit(exit.at)}>
              {t("connect.dismiss")}
            </button>
          ) : (
            <button className="btn small primary" data-testid="restore-network" onClick={() => void c.disconnect()}>
              {t("connect.restoreNetwork")}
            </button>
          )}
        </div>
      )}
      {c.coreState === "installing" && (
        <div className="banner" role="status" data-testid="core-installing">
          <Loader2 size={18} className="spin" />
          <div>
            <strong>{t("core.preparing")}</strong>
            <div className="muted small-text">{t("core.preparingDesc")}</div>
          </div>
        </div>
      )}
      {c.coreState === "failed" && (
        <div className="banner error" role="alert" data-testid="core-failed">
          <AlertCircle size={18} />
          <div className="banner-text">
            <strong>{t("core.failed")}</strong>
            <div className="small-text">{c.coreError}</div>
          </div>
          <button className="btn small" onClick={() => void c.installCore(true)}>
            {t("core.retry")}
          </button>
        </div>
      )}

      <section className="card">
        <div className="card-title">{t("mode.title")}</div>
        <Switch
          label={t("mode.systemProxy")}
          description={t("mode.systemProxyDesc")}
          checked={c.mode === "system"}
          busy={modeBusy}
          disabled={transitioning}
          onChange={(on) => void c.setMode(on ? "system" : "proxy")}
          testId="switch-system-proxy"
        />
        <Switch
          label={t("mode.tun")}
          description={t("mode.tunDesc")}
          checked={c.mode === "tun"}
          busy={modeBusy}
          disabled={transitioning}
          onChange={(on) => void c.setMode(on ? "tun" : "proxy")}
          testId="switch-tun"
        />
      </section>

      <div className="grid-2">
        <section className="card">
          <div className="card-title">{t("connect.proxy")}</div>
          <div className="proxy-row">
            <code className="mono-pill" data-testid="proxy-addr">
              {proxy}
            </code>
            <button className="btn small" onClick={() => void copy()}>
              {copied ? <Check size={15} /> : <Copy size={15} />}
              {copied ? t("connect.copied") : t("connect.copy")}
            </button>
          </div>
          <p className="muted small-text">{t("connect.proxyHint")}</p>
        </section>

        <section className="card">
          <div className="card-title">{t("connect.profile")}</div>
          {active ? (
            <>
              <div className="profile-line">
                <Link2 size={16} />
                <strong>{active.name}</strong>
                <span className="muted">· {t("connect.nodeCount", { n: active.nodes })}</span>
              </div>
              {total > 0 || used > 0 ? (
                <div className="usage">
                  <div className="bar" aria-hidden>
                    <div className="bar-fill" style={{ width: `${pct}%` }} />
                  </div>
                  <div className="muted small-text">
                    {total > 0
                      ? t("connect.usageUsed", { used: formatBytes(used), total: formatBytes(total) })
                      : t("connect.usageUsedOnly", { used: formatBytes(used) })}
                    {meta?.expire ? ` · ${t("connect.expire", { date: new Date(meta.expire * 1000).toLocaleDateString(lang === "zh" ? "zh-CN" : "en-US") })}` : ""}
                  </div>
                </div>
              ) : (
                <p className="muted small-text">{active.source ?? ""}</p>
              )}
            </>
          ) : (
            <p className="muted">{t("connect.noProfile")}</p>
          )}
        </section>
      </div>
    </div>
  );
}
