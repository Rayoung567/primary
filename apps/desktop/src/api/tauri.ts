import { invoke } from "@tauri-apps/api/core";
import { listen } from "@tauri-apps/api/event";
import type { Backend, CoreInfo, NodeRow, Profile, Settings, Status } from "./types";

function subscribe<T>(event: string, cb: (payload: T) => void): () => void {
  let stop: (() => void) | undefined;
  let cancelled = false;
  void listen<T>(event, (e) => cb(e.payload)).then((un) => {
    if (cancelled) un();
    else stop = un;
  });
  return () => {
    cancelled = true;
    stop?.();
  };
}

async function call(cmd: string, args?: Record<string, unknown>): Promise<string> {
  try {
    return await invoke<string>(cmd, args);
  } catch (e) {
    throw new Error(typeof e === "string" ? e : e instanceof Error ? e.message : String(e));
  }
}

function parse<T>(text: string): T {
  return JSON.parse(text) as T;
}

export function createTauriBackend(): Backend {
  return {
    async listProfiles() {
      return parse<Profile[] | null>(await call("list_profiles")) ?? [];
    },
    async listNodes(profile) {
      return parse<NodeRow[] | null>(await call("list_nodes", { profile })) ?? [];
    },
    async status() {
      return parse<Status>(await call("status"));
    },
    async importProfile(name, url) {
      await call("import_profile", { name, url });
    },
    async updateProfile(name) {
      await call("update_profile", { name });
    },
    async useProfile(name) {
      await call("use_profile", { name });
    },
    async removeProfile(name) {
      await call("remove_profile", { name });
    },
    async selectNode(profile, node) {
      await call("select_node", { profile, node });
    },
    async start() {
      await call("start_core");
    },
    async stop() {
      await call("stop_core");
    },
    async restart() {
      await call("restart_core");
    },
    logs(lines) {
      return call("logs", { lines });
    },
    async getSettings() {
      return parse<Settings>(await call("get_settings"));
    },
    async setMode(mode) {
      await call("set_mode", { mode });
    },
    async setPreferences(p) {
      await call("set_preferences", { autoUpdateHours: p.autoUpdateHours, closeToTray: p.closeToTray });
    },
    async coreInfo() {
      return parse<CoreInfo>(await call("core_info"));
    },
    async installCore() {
      await call("core_install");
    },
    setLanguage(lang) {
      void invoke("set_language", { lang }).catch(() => undefined);
    },
    onChanged(cb) {
      return subscribe<null>("primary://changed", () => cb());
    },
    onError(cb) {
      return subscribe<string>("primary://error", cb);
    },
  };
}

export function isTauri(): boolean {
  return typeof window !== "undefined" && "__TAURI_INTERNALS__" in window;
}
