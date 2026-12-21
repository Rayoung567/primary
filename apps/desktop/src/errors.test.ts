import { describe, expect, it } from "vitest";
import { describeError } from "./errors";
import { format } from "./i18n";
import { messages } from "./i18n/messages";

const t = (k: keyof typeof messages.en, v?: Record<string, string | number>) => format(messages.en[k], v);

describe("describeError", () => {
  it("explains a missing core", () => {
    const e = describeError(new Error("sing-box not found: install it, put it in /x/bin, or set --core / PRIMARY_SINGBOX"), t);
    expect(e.message).toMatch(/sing-box was not found/);
    expect(e.detail).toMatch(/PRIMARY_SINGBOX/);
  });

  it("passes other messages through", () => {
    expect(describeError(new Error("boom"), t)).toEqual({ message: "boom" });
    expect(describeError("plain string", t).message).toBe("plain string");
  });
});
