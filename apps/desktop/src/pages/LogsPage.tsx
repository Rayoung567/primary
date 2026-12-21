import { Copy } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import type { Backend } from "../api/types";
import { logLevel, stripAnsi } from "../format";
import { useI18n } from "../i18n";

const LINES = 300;

export function LogsPage({ backend, pollMs = 2000 }: { backend: Backend; pollMs?: number }) {
  const { t } = useI18n();
  const [text, setText] = useState("");
  const [follow, setFollow] = useState(true);
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let alive = true;
    const load = () =>
      backend.logs(LINES).then(
        (s) => alive && setText(stripAnsi(s)),
        () => undefined,
      );
    void load();
    if (!pollMs) return () => void (alive = false);
    const id = setInterval(load, pollMs);
    return () => {
      alive = false;
      clearInterval(id);
    };
  }, [backend, pollMs]);

  useEffect(() => {
    if (follow && box.current) box.current.scrollTop = box.current.scrollHeight;
  }, [text, follow]);

  const lines = text ? text.split("\n") : [];

  return (
    <div className="page logs-page">
      <div className="toolbar">
        <label className="check-label">
          <input type="checkbox" checked={follow} onChange={(e) => setFollow(e.target.checked)} />
          {t("logs.autoscroll")}
        </label>
        <button className="btn small" disabled={!text} onClick={() => void navigator.clipboard?.writeText(text)}>
          <Copy size={15} />
          {t("logs.copy")}
        </button>
      </div>
      <div className="log-box" ref={box} role="log" aria-label={t("logs.title")}>
        {lines.length === 0 ? (
          <div className="empty flat">{t("logs.empty")}</div>
        ) : (
          lines.map((l, i) => (
            <div key={i} className={`log-line ${logLevel(l)}`}>
              {l}
            </div>
          ))
        )}
      </div>
    </div>
  );
}
