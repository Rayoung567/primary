import { describe, expect, it } from "vitest";
import { applyTheme, isThemeMode } from "./theme";

describe("theme", () => {
  it("resolves system mode from the OS preference", () => {
    const root = document.createElement("html");
    applyTheme("system", true, root);
    expect(root.dataset.theme).toBe("dark");
    applyTheme("system", false, root);
    expect(root.dataset.theme).toBe("light");
    applyTheme("dark", false, root);
    expect(root.dataset.theme).toBe("dark");
  });

  it("validates stored values", () => {
    expect(isThemeMode("dark")).toBe(true);
    expect(isThemeMode("blue")).toBe(false);
  });
});
