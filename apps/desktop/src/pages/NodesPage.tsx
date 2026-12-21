import { Check, Loader2, Search, Zap } from "lucide-react";
import { useMemo, useState } from "react";
import { useI18n } from "../i18n";
import type { Controller } from "../useController";

export function NodesPage({ c }: { c: Controller }) {
  const { t } = useI18n();
  const [query, setQuery] = useState("");
  const { nodes, active, status } = c;

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return nodes;
    return nodes.filter((n) => `${n.name} ${n.protocol} ${n.server}`.toLowerCase().includes(q));
  }, [nodes, query]);

  if (!active) {
    return (
      <div className="page">
        <div className="empty">{t("nodes.noProfile")}</div>
      </div>
    );
  }

  const autoSelected = !nodes.some((n) => n.selected);
  const current = status?.running ? status.current : undefined;

  return (
    <div className="page">
      <div className="toolbar">
        <div className="search">
          <Search size={16} />
          <input value={query} onChange={(e) => setQuery(e.target.value)} placeholder={t("nodes.search")} aria-label={t("nodes.search")} />
        </div>
        <span className="muted">{t("connect.nodeCount", { n: nodes.length })}</span>
      </div>

      <ul className="list" role="listbox" aria-label={t("nodes.title")}>
        {!query && (
          <li>
            <button className={`row ${autoSelected ? "selected" : ""}`} role="option" aria-selected={autoSelected} onClick={() => void c.selectNode("auto")}>
              <span className="row-icon accent">
                <Zap size={16} />
              </span>
              <span className="row-main">
                <span className="row-title">{t("nodes.auto")}</span>
                <span className="muted small-text">{t("nodes.autoDesc")}</span>
              </span>
              {c.working === "node:auto" ? <Loader2 size={16} className="spin" /> : autoSelected && <Check size={18} className="check" />}
            </button>
          </li>
        )}
        {filtered.map((n) => (
          <li key={n.name}>
            <button className={`row ${n.selected ? "selected" : ""}`} role="option" aria-selected={n.selected} onClick={() => void c.selectNode(n.name)}>
              <span className="row-icon">{n.index}</span>
              <span className="row-main">
                <span className="row-title">{n.name}</span>
                <span className="muted small-text">
                  {n.server}:{n.port}
                </span>
              </span>
              {current === n.name && <span className="badge ok">{t("nodes.inUse")}</span>}
              <span className="badge">{n.protocol}</span>
              {c.working === `node:${n.name}` ? <Loader2 size={16} className="spin" /> : n.selected && <Check size={18} className="check" />}
            </button>
          </li>
        ))}
      </ul>
      {nodes.length === 0 && <div className="empty">{t("nodes.empty")}</div>}
      {nodes.length > 0 && filtered.length === 0 && <div className="empty">{t("nodes.noMatch")}</div>}
    </div>
  );
}
