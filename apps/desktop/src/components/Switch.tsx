import { Loader2 } from "lucide-react";

interface Props {
  checked: boolean;
  onChange(next: boolean): void;
  label: string;
  description?: string;
  disabled?: boolean;
  busy?: boolean;
  testId?: string;
}

/** A labelled on/off switch row. */
export function Switch({ checked, onChange, label, description, disabled, busy, testId }: Props) {
  return (
    <div className="switch-row">
      <div className="switch-text">
        <div className="switch-label">{label}</div>
        {description && <div className="muted small-text">{description}</div>}
      </div>
      {busy && <Loader2 size={16} className="spin muted" aria-hidden />}
      <button
        type="button"
        role="switch"
        aria-checked={checked}
        aria-label={label}
        data-testid={testId}
        className={`switch ${checked ? "on" : ""}`}
        disabled={disabled || busy}
        onClick={() => onChange(!checked)}
      >
        <span className="switch-knob" />
      </button>
    </div>
  );
}
