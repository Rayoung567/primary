// Builds the Go CLI (cmd/primary) and places it where Tauri expects a sidecar:
// src-tauri/binaries/primary-<target-triple>[.exe].
//
// Usage: node scripts/prepare-sidecar.mjs [target-triple]
// Without an argument the host triple reported by rustc is used.
import { execFileSync } from "node:child_process";
import { mkdirSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const repoRoot = resolve(here, "..", "..", "..");
const outDir = resolve(here, "..", "src-tauri", "binaries");

function hostTriple() {
  const out = execFileSync("rustc", ["-vV"], { encoding: "utf8" });
  const m = /^host: (\S+)$/m.exec(out);
  if (!m) throw new Error("cannot determine the host target triple from rustc -vV");
  return m[1];
}

function goTarget(triple) {
  const arch = triple.startsWith("aarch64") ? "arm64" : triple.startsWith("x86_64") ? "amd64" : null;
  const os = triple.includes("windows") ? "windows" : triple.includes("apple") ? "darwin" : triple.includes("linux") ? "linux" : null;
  if (!arch || !os) throw new Error(`unsupported target triple: ${triple}`);
  return { GOOS: os, GOARCH: arch };
}

const triple = process.argv[2] || process.env.TAURI_TARGET_TRIPLE || hostTriple();
const { GOOS, GOARCH } = goTarget(triple);
const ext = GOOS === "windows" ? ".exe" : "";
const out = join(outDir, `primary-${triple}${ext}`);

mkdirSync(outDir, { recursive: true });
console.log(`building sidecar ${out} (${GOOS}/${GOARCH})`);
execFileSync(
  "go",
  ["build", "-trimpath", "-ldflags", "-s -w", "-o", out, "./cmd/primary"],
  { cwd: repoRoot, stdio: "inherit", env: { ...process.env, GOOS, GOARCH, CGO_ENABLED: "0" } },
);
