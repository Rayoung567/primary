import { useCallback, useEffect, useRef, useState } from "react";
import type { Backend, NodeRow, Profile, Status } from "./api/types";
import { describeError, type UiError } from "./errors";
import type { Translate } from "./i18n";

export type Busy = "connecting" | "disconnecting" | "importing" | null;

export interface Notice {
  id: number;
  kind: "error" | "success";
  message: string;
  detail?: string;
}

export interface Controller {
  loaded: boolean;
  profiles: Profile[];
  active: Profile | undefined;
  nodes: NodeRow[];
  status: Status | null;
  busy: Busy;
  working: string | null;
  notice: Notice | null;
  dismissNotice(): void;
  refresh(): Promise<void>;
  connect(): Promise<void>;
  disconnect(): Promise<void>;
  importUrl(name: string, url: string): Promise<boolean>;
  update(name: string): Promise<void>;
  use(name: string): Promise<void>;
  remove(name: string): Promise<void>;
  selectNode(node: string): Promise<void>;
}

export function useController(backend: Backend, t: Translate, pollMs = 2000): Controller {
  const [loaded, setLoaded] = useState(false);
  const [profiles, setProfiles] = useState<Profile[]>([]);
  const [nodes, setNodes] = useState<NodeRow[]>([]);
  const [status, setStatus] = useState<Status | null>(null);
  const [busy, setBusy] = useState<Busy>(null);
  const [working, setWorking] = useState<string | null>(null);
  const [notice, setNotice] = useState<Notice | null>(null);
  const seq = useRef(0);
  const tRef = useRef(t);
  tRef.current = t;
  const busyRef = useRef<Busy>(null);
  busyRef.current = busy;

  const dismissNotice = useCallback(() => setNotice(null), []);

  const fail = useCallback((err: unknown) => {
    const e: UiError = describeError(err, tRef.current);
    setNotice({ id: ++seq.current, kind: "error", ...e });
  }, []);
  const ok = useCallback((message: string) => {
    setNotice({ id: ++seq.current, kind: "success", message });
  }, []);

  const loadAll = useCallback(async () => {
    const [ps, st] = await Promise.all([backend.listProfiles(), backend.status()]);
    setProfiles(ps);
    setStatus(st);
    const act = ps.find((p) => p.active);
    setNodes(act ? await backend.listNodes(act.name) : []);
  }, [backend]);

  const refresh = useCallback(async () => {
    try {
      await loadAll();
    } catch (e) {
      fail(e);
    } finally {
      setLoaded(true);
    }
  }, [loadAll, fail]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  useEffect(() => {
    if (!pollMs) return;
    const id = setInterval(() => {
      if (busyRef.current) return;
      backend.status().then(setStatus, () => undefined);
    }, pollMs);
    return () => clearInterval(id);
  }, [backend, pollMs]);

  const guarded = useCallback(
    async (kind: Exclude<Busy, null>, fn: () => Promise<void>): Promise<boolean> => {
      setBusy(kind);
      try {
        await fn();
        return true;
      } catch (e) {
        fail(e);
        return false;
      } finally {
        setBusy(null);
      }
    },
    [fail],
  );

  const active = profiles.find((p) => p.active);

  const connect = useCallback(async () => {
    await guarded("connecting", async () => {
      await backend.start();
      await loadAll();
    });
  }, [backend, guarded, loadAll]);

  const disconnect = useCallback(async () => {
    await guarded("disconnecting", async () => {
      await backend.stop();
      await loadAll();
    });
  }, [backend, guarded, loadAll]);

  const importUrl = useCallback(
    (name: string, url: string) =>
      guarded("importing", async () => {
        await backend.importProfile(name, url);
        await loadAll();
        const imported = (await backend.listProfiles()).find((p) => p.name === name);
        ok(tRef.current("subs.imported", { name, n: imported?.nodes ?? 0 }));
      }),
    [backend, guarded, loadAll, ok],
  );

  const withWork = useCallback(
    async (key: string, fn: () => Promise<void>) => {
      setWorking(key);
      try {
        await fn();
      } catch (e) {
        fail(e);
      } finally {
        setWorking(null);
      }
    },
    [fail],
  );

  const restartIfRunning = useCallback(async () => {
    if ((await backend.status()).running) await backend.restart();
  }, [backend]);

  const update = useCallback(
    (name: string) =>
      withWork(`update:${name}`, async () => {
        await backend.updateProfile(name);
        if (active?.name === name) await restartIfRunning();
        await loadAll();
        ok(tRef.current("subs.updated", { name }));
      }),
    [backend, withWork, active, restartIfRunning, loadAll, ok],
  );

  const use = useCallback(
    (name: string) =>
      withWork(`use:${name}`, async () => {
        await backend.useProfile(name);
        await restartIfRunning();
        await loadAll();
        ok(tRef.current("subs.switched", { name }));
      }),
    [backend, withWork, restartIfRunning, loadAll, ok],
  );

  const remove = useCallback(
    (name: string) =>
      withWork(`remove:${name}`, async () => {
        const wasActive = active?.name === name;
        if (wasActive && status?.running) await backend.stop();
        await backend.removeProfile(name);
        await loadAll();
        ok(tRef.current("subs.removed", { name }));
      }),
    [backend, withWork, active, status, loadAll, ok],
  );

  const selectNode = useCallback(
    (node: string) =>
      withWork(`node:${node}`, async () => {
        if (!active) return;
        await backend.selectNode(active.name, node);
        await loadAll();
        const live = (await backend.status()).running;
        ok(tRef.current(live ? "nodes.appliedLive" : "nodes.appliedNext", { name: node === "auto" ? tRef.current("nodes.auto") : node }));
      }),
    [backend, withWork, active, loadAll, ok],
  );

  return {
    loaded,
    profiles,
    active,
    nodes,
    status,
    busy,
    working,
    notice,
    dismissNotice,
    refresh,
    connect,
    disconnect,
    importUrl,
    update,
    use,
    remove,
    selectNode,
  };
}
