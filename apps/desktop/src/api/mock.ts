import type { Backend, NodeRow, Profile, Status } from "./types";

interface MockProfile {
  name: string;
  source: string;
  nodes: Omit<NodeRow, "index" | "selected">[];
  selected: string;
}

const SAMPLE_NODES: MockProfile["nodes"] = [
  { name: "Hong Kong 01", protocol: "vless", server: "hk1.example.com", port: 443 },
  { name: "Hong Kong 02", protocol: "trojan", server: "hk2.example.com", port: 443 },
  { name: "Japan Tokyo", protocol: "hysteria2", server: "jp1.example.com", port: 8443 },
  { name: "Singapore", protocol: "vmess", server: "sg1.example.com", port: 443 },
  { name: "United States", protocol: "shadowsocks", server: "us1.example.com", port: 8388 },
];

/**
 * In-memory backend used for tests and for previewing the UI in a plain
 * browser (no Tauri). It mimics the behaviour of the real CLI closely enough
 * for the UI flows; it never touches the network.
 */
export function createMockBackend(options: { delayMs?: number; failStart?: string } = {}): Backend & {
  appendLog(line: string): void;
} {
  const delay = options.delayMs ?? 0;
  const profiles: MockProfile[] = [];
  let active = "";
  let running = false;
  const log: string[] = [];

  const wait = () => (delay ? new Promise((r) => setTimeout(r, delay)) : Promise.resolve());
  const find = (name: string) => {
    const p = profiles.find((x) => x.name === name);
    if (!p) throw new Error(`profile ${name} not found`);
    return p;
  };
  const stamp = () => new Date().toISOString().replace("T", " ").slice(0, 19);

  return {
    appendLog(line) {
      log.push(line);
    },
    async listProfiles(): Promise<Profile[]> {
      await wait();
      return profiles.map((p) => ({
        name: p.name,
        active: p.name === active,
        nodes: p.nodes.length,
        format: "base64uri",
        source: p.source,
        updated_at: new Date().toISOString(),
      }));
    },
    async listNodes(profile) {
      await wait();
      const p = find(profile);
      return p.nodes.map((n, i) => ({ ...n, index: i + 1, selected: n.name === p.selected }));
    },
    async status(): Promise<Status> {
      await wait();
      const p = profiles.find((x) => x.name === active);
      return {
        running,
        pid: running ? 4242 : undefined,
        profile: active || undefined,
        listen_addr: "127.0.0.1",
        listen_port: 7890,
        selected: p?.selected,
        current: running ? (p?.selected && p.selected !== "auto" ? p.selected : p?.nodes[0]?.name) : undefined,
        meta: p ? { name: p.name, upload: 1.2e9, download: 8.4e9, total: 5e11, expire: Math.floor(Date.now() / 1000) + 86400 * 30 } : undefined,
        nodes: p?.nodes.length ?? 0,
        log_path: "/tmp/primary/sing-box.log",
      };
    },
    async importProfile(name, url) {
      await wait();
      if (!/^https?:\/\//.test(url)) throw new Error("subscription URL must start with http:// or https://");
      if (url.includes("bad")) throw new Error("fetching https://" + new URL(url).host + "/...: unexpected status 403");
      const existing = profiles.findIndex((p) => p.name === name);
      const entry: MockProfile = { name, source: new URL(url).origin + "/...", nodes: SAMPLE_NODES, selected: "" };
      if (existing >= 0) profiles[existing] = entry;
      else profiles.push(entry);
      if (!active) active = name;
    },
    async updateProfile(name) {
      await wait();
      find(name);
    },
    async useProfile(name) {
      await wait();
      find(name);
      active = name;
    },
    async removeProfile(name) {
      await wait();
      find(name);
      profiles.splice(profiles.findIndex((p) => p.name === name), 1);
      if (active === name) active = profiles[0]?.name ?? "";
    },
    async selectNode(profile, node) {
      await wait();
      const p = find(profile);
      if (node !== "auto" && !p.nodes.some((n) => n.name === node)) throw new Error(`no node matches "${node}"`);
      p.selected = node;
      if (running) log.push(`${stamp()} INFO selector: switched to ${node}`);
    },
    async start() {
      await wait();
      if (options.failStart) throw new Error(options.failStart);
      if (running) throw new Error("core is already running");
      if (!active) throw new Error("no profile imported yet");
      running = true;
      log.push(`${stamp()} INFO sing-box started`, `${stamp()} INFO inbound/mixed[mixed-in]: tcp server started at 127.0.0.1:7890`);
    },
    async stop() {
      await wait();
      if (running) log.push(`${stamp()} INFO sing-box stopped`);
      running = false;
    },
    async restart() {
      await wait();
      running = true;
    },
    async logs(lines) {
      await wait();
      return log.slice(-lines).join("\n");
    },
  };
}
