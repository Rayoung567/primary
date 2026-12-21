import { invoke } from "@tauri-apps/api/core";
import type { Backend, NodeRow, Profile, Status } from "./types";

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
  };
}

export function isTauri(): boolean {
  return typeof window !== "undefined" && "__TAURI_INTERNALS__" in window;
}
