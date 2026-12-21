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

  it("explains TUN permission problems", () => {
    expect(describeError(new Error("administrator permission was not granted"), t).message).toMatch(/Administrator permission was not granted/);
    expect(describeError(new Error("cannot run pkexec: No such file or directory (os error 2) (install polkit / pkexec to use TUN mode)"), t).message).toMatch(/polkit/);
  });

  it("explains core download problems", () => {
    expect(describeError(new Error("fetching release information: Get \"https://api.github.com\": dial tcp: i/o timeout"), t).message).toMatch(/Could not download/);
    expect(describeError(new Error("downloading: unexpected EOF"), t).message).toMatch(/Could not download/);
    const sum = describeError(new Error("checksum mismatch for x.tar.gz: expected a, got b; refusing to install"), t);
    expect(sum.message).toMatch(/checksum did not match/);
  });

  it("passes other messages through", () => {
    expect(describeError(new Error("boom"), t)).toEqual({ message: "boom" });
    expect(describeError("plain string", t).message).toBe("plain string");
  });
});
