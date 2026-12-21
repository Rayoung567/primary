import { useCallback, useEffect, useState } from "react";

export type ThemeMode = "system" | "light" | "dark";
const STORAGE_KEY = "primary.theme";

export function isThemeMode(v: unknown): v is ThemeMode {
  return v === "system" || v === "light" || v === "dark";
}

export function applyTheme(mode: ThemeMode, prefersDark: boolean, root: HTMLElement = document.documentElement) {
  const resolved = mode === "system" ? (prefersDark ? "dark" : "light") : mode;
  root.dataset.theme = resolved;
  root.style.colorScheme = resolved;
}

function stored(): ThemeMode {
  try {
    const v = localStorage.getItem(STORAGE_KEY);
    if (isThemeMode(v)) return v;
  } catch {
    /* storage unavailable */
  }
  return "system";
}

export function useTheme(): [ThemeMode, (m: ThemeMode) => void] {
  const [mode, setModeState] = useState<ThemeMode>(stored);

  useEffect(() => {
    const mq = typeof window.matchMedia === "function" ? window.matchMedia("(prefers-color-scheme: dark)") : null;
    const apply = () => applyTheme(mode, mq?.matches ?? false);
    apply();
    mq?.addEventListener("change", apply);
    return () => mq?.removeEventListener("change", apply);
  }, [mode]);

  const setMode = useCallback((m: ThemeMode) => {
    setModeState(m);
    try {
      localStorage.setItem(STORAGE_KEY, m);
    } catch {
      /* storage unavailable */
    }
  }, []);
  return [mode, setMode];
}
