import { describe, expect, it } from "vitest";
import { detectLang, format } from ".";
import { messages } from "./messages";

describe("i18n", () => {
  it("has the same keys in both languages and no empty strings", () => {
    expect(Object.keys(messages.en).sort()).toEqual(Object.keys(messages.zh).sort());
    for (const lang of ["zh", "en"] as const) {
      for (const [k, v] of Object.entries(messages[lang])) expect(v, `${lang}:${k}`).not.toBe("");
    }
  });

  it("uses the same placeholders in both languages", () => {
    const vars = (s: string) => [...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort();
    for (const k of Object.keys(messages.zh) as (keyof typeof messages.zh)[]) {
      expect(vars(messages.en[k]), k).toEqual(vars(messages.zh[k]));
    }
  });

  it("defaults to Chinese regardless of the browser language, honouring a stored choice", () => {
    expect(detectLang(null)).toBe("zh");
    expect(detectLang("zh")).toBe("zh");
    expect(detectLang("en")).toBe("en");
    expect(detectLang("fr")).toBe("zh");
  });

  it("interpolates variables", () => {
    expect(format("hi {name}, {n}", { name: "x", n: 2 })).toBe("hi x, 2");
    expect(format("{missing}", {})).toBe("{missing}");
  });
});
