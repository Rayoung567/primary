import { AlertCircle, CheckCircle2, X } from "lucide-react";
import { useEffect } from "react";
import { useI18n } from "../i18n";
import type { Notice as NoticeData } from "../useController";

export function NoticeBar({ notice, onClose }: { notice: NoticeData | null; onClose(): void }) {
  const { t } = useI18n();
  useEffect(() => {
    if (!notice || notice.kind !== "success") return;
    const id = setTimeout(onClose, 3500);
    return () => clearTimeout(id);
  }, [notice, onClose]);
  if (!notice) return null;
  const isError = notice.kind === "error";
  return (
    <div className={`notice ${notice.kind}`} role={isError ? "alert" : "status"}>
      {isError ? <AlertCircle size={18} /> : <CheckCircle2 size={18} />}
      <div className="notice-body">
        <div>{notice.message}</div>
        {notice.detail && (
          <details>
            <summary>{t("error.details")}</summary>
            <code>{notice.detail}</code>
          </details>
        )}
      </div>
      <button className="icon-btn" onClick={onClose} aria-label={t("common.close")}>
        <X size={16} />
      </button>
    </div>
  );
}
