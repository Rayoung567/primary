import type { Translate } from "./i18n";

export interface UiError {
  message: string;
  detail?: string;
}

/** Maps the CLI's English error text to a friendly localized message. */
export function describeError(err: unknown, t: Translate): UiError {
  const raw = (err instanceof Error ? err.message : String(err)).trim();
  if (/sing-box (binary )?.*not found/i.test(raw)) return { message: t("error.coreMissing"), detail: raw };
  if (/unsupported|too old|requires sing-box|>= ?1\.12/i.test(raw) && /sing-box/i.test(raw)) {
    return { message: t("error.coreOld"), detail: raw };
  }
  if (/cannot run pkexec/i.test(raw)) return { message: t("error.noPolkit"), detail: raw };
  if (/administrator permission was not granted/i.test(raw)) return { message: t("error.permission") };
  if (/checksum mismatch|refusing to install|publishes no SHA-256/i.test(raw)) return { message: t("error.coreChecksum"), detail: raw };
  if (/fetching release information|downloading|sing-box release .* not found/i.test(raw)) return { message: t("error.coreDownload"), detail: raw };
  if (/no profile imported/i.test(raw)) return { message: t("error.noProfile"), detail: raw };
  return { message: raw || t("error.generic") };
}
