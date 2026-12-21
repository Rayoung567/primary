import { Loader2, Plus, RefreshCw, Trash2 } from "lucide-react";
import { useState, type FormEvent } from "react";
import { isHttpUrl, PROFILE_NAME_RE, suggestName } from "../format";
import { useI18n } from "../i18n";
import type { Controller } from "../useController";

export function SubscriptionsPage({ c }: { c: Controller }) {
  const { t, lang } = useI18n();
  const [url, setUrl] = useState("");
  const [name, setName] = useState("");
  const [confirming, setConfirming] = useState<string | null>(null);
  const importing = c.busy === "importing";

  const trimmedName = name.trim();
  const nameInvalid = trimmedName !== "" && !PROFILE_NAME_RE.test(trimmedName);
  const canImport = isHttpUrl(url) && !nameInvalid && !importing;

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!canImport) return;
    const finalName = trimmedName || suggestName(url, c.profiles.map((p) => p.name));
    if (await c.importUrl(finalName, url.trim())) {
      setUrl("");
      setName("");
    }
  };

  return (
    <div className="page">
      <form className="card form" onSubmit={(e) => void submit(e)}>
        <div className="card-title">{t("subs.add")}</div>
        <label className="field">
          <span>{t("subs.url")}</span>
          <input type="url" value={url} onChange={(e) => setUrl(e.target.value)} placeholder={t("subs.urlPlaceholder")} spellCheck={false} autoComplete="off" />
        </label>
        <div className="form-row">
          <label className="field grow">
            <span>{t("subs.name")}</span>
            <input value={name} onChange={(e) => setName(e.target.value)} placeholder={t("subs.namePlaceholder")} aria-invalid={nameInvalid} spellCheck={false} />
          </label>
          <button className="btn primary" type="submit" disabled={!canImport}>
            {importing ? <Loader2 size={16} className="spin" /> : <Plus size={16} />}
            {importing ? t("subs.importing") : t("subs.import")}
          </button>
        </div>
      </form>

      <div className="section-title">{t("subs.list")}</div>
      {c.profiles.length === 0 ? (
        <div className="empty">{t("subs.empty")}</div>
      ) : (
        <ul className="list">
          {c.profiles.map((p) => (
            <li key={p.name} className={`row static ${p.active ? "selected" : ""}`}>
              <span className="row-main">
                <span className="row-title">
                  {p.name} {p.active && <span className="badge ok">{t("subs.active")}</span>}
                </span>
                <span className="muted small-text">
                  {t("connect.nodeCount", { n: p.nodes })} · {p.format}
                  {p.source ? ` · ${p.source}` : ""} · {t("subs.updatedAt", { time: new Date(p.updated_at).toLocaleString(lang === "zh" ? "zh-CN" : "en-US") })}
                </span>
                {p.last_error && <span className="warn-text small-text">{t("subs.updateFailed")}</span>}
              </span>
              <div className="row-actions">
                {!p.active && (
                  <button className="btn small" disabled={c.working !== null} onClick={() => void c.use(p.name)}>
                    {t("subs.use")}
                  </button>
                )}
                {p.source && (
                  <button className="btn small" disabled={c.working !== null} onClick={() => void c.update(p.name)} aria-label={`${t("subs.update")} ${p.name}`}>
                    {c.working === `update:${p.name}` ? <Loader2 size={15} className="spin" /> : <RefreshCw size={15} />}
                    {t("subs.update")}
                  </button>
                )}
                {confirming === p.name ? (
                  <>
                    <button
                      className="btn small danger"
                      onClick={() => {
                        setConfirming(null);
                        void c.remove(p.name);
                      }}
                      aria-label={t("subs.removeConfirm", { name: p.name })}
                    >
                      {t("common.confirm")}
                    </button>
                    <button className="btn small" onClick={() => setConfirming(null)}>
                      {t("common.cancel")}
                    </button>
                  </>
                ) : (
                  <button className="icon-btn" disabled={c.working !== null} onClick={() => setConfirming(p.name)} aria-label={`${t("subs.remove")} ${p.name}`} title={t("subs.remove")}>
                    <Trash2 size={16} />
                  </button>
                )}
              </div>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
