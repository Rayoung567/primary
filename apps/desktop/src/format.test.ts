import { describe, expect, it } from "vitest";
import { formatBytes, isHttpUrl, logLevel, PROFILE_NAME_RE, stripAnsi, suggestName } from "./format";

describe("format helpers", () => {
  it("formats bytes", () => {
    expect(formatBytes(0)).toBe("0 B");
    expect(formatBytes(1536)).toBe("1.5 KiB");
    expect(formatBytes(5 * 1024 ** 3)).toBe("5.0 GiB");
  });

  it("derives valid, unique profile names from URLs", () => {
    const name = suggestName("https://www.sub.example.com/api?token=abc");
    expect(name).toBe("sub.example.com");
    expect(PROFILE_NAME_RE.test(name)).toBe(true);
    expect(suggestName("https://sub.example.com/x", ["sub.example.com"])).toBe("sub.example.com-2");
    expect(suggestName("not a url")).toBe("subscription");
    expect(PROFILE_NAME_RE.test(suggestName("https://[::1]:8080/x"))).toBe(true);
  });

  it("validates http(s) URLs only", () => {
    expect(isHttpUrl(" https://a.example/sub ")).toBe(true);
    expect(isHttpUrl("ftp://a.example")).toBe(false);
    expect(isHttpUrl("file:///etc/passwd")).toBe(false);
    expect(isHttpUrl("")).toBe(false);
  });

  it("classifies log lines and strips colors", () => {
    expect(logLevel("+0800 2026-01-01 00:00:00 ERROR dns: failed")).toBe("error");
    expect(logLevel("WARN something")).toBe("warn");
    expect(logLevel("INFO started")).toBe("info");
    expect(stripAnsi("\u001b[31mERROR\u001b[0m x")).toBe("ERROR x");
  });
});
