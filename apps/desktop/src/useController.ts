import { useCallback, useEffect, useRef, useState } from "react";
import type { Backend, CoreInfo, Mode, NodeRow, Preferences, Profile, Settings, Status } from "./api/types";
import { describeError, type UiError } from "./errors";
import type { Translate } from "./i18n";

export type Busy = "connecting" | "disconnecting" | "importing" | "mode" | null;

/** checking: asking the backend; installing: downloading; failed: see coreError. */
export type CoreState = "checking" | "ready" | "installing" | "failed";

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
  settings: Settings | null;
  /** How traffic is captured: from the running core, else the saved choice. */
  mode: Mode;
  core: CoreInfo | null;
  coreState: CoreState;
  coreError: string | null;
  dismissNotice(): void;
  refresh(): Promise<void>;
  connect(): Promise<void>;
  disconnect(): Promise<void>;
  importUrl(name: string, url: string): Promise<boolean>;
  update(name: string): Promise<void>;
  use(name: string): Promise<void>;
  remove(name: string): Promise<void>;
  selectNode(node: string): Promise<void>;
  setMode(mode: Mode): Promise<void>;
  savePreferences(p: Preferences): Promise<void>;
  installCore(announce?: boolean): Promise<boolean>;
}

export function useController(backend: Backend, t: Translate, pollMs = 2000): Controller {
  const [loaded, setLoaded] = useState(false);
  const [profiles, setProfiles] = useState<Profile[]>([]);
  const [nodes, setNodes] = useState<NodeRow[]>([]);
  const [status, setStatus] = useState<Status | null>(null);
  const [busy, setBusy] = useState<Busy>(null);
  const [working, setWorking] = useState<string | null>(null);
  const [notice, setNotice] = useState<Notice | null>(null);
  const [settings, setSettings] = useState<Settings | null>(null);
  const [core, setCore] = useState<CoreInfo | null>(null);
  const [coreState, setCoreState] = useState<CoreState>("checking");
  const [coreError, setCoreError] = useState<string | null>(null);
  const coreReady = useRef(false);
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
    const [ps, st, cfg] = await Promise.all([backend.listProfiles(), backend.status(), backend.getSettings()]);
    setProfiles(ps);
    setStatus(st);
    setSettings(cfg);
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

  const installCore = useCallback(async (announce = false): Promise<boolean> => {
    setCoreState("installing");
    setCoreError(null);
    try {
      await backend.installCore();
      const info = await backend.coreInfo();
      setCore(info);
      if (!info.installed || info.supported === false) throw new Error(info.error ?? "sing-box is too old");
      setCoreState("ready");
      if (announce) ok(tRef.current("core.updated", { version: info.version ?? "" }));
      return true;
    } catch (e) {
      const ui = describeError(e, tRef.current);
      setCoreError(ui.message);
      setCoreState(coreReady.current ? "ready" : "failed");
      if (announce) fail(e);
      return false;
    }
  }, [backend, ok, fail]);

  coreReady.current = core?.installed === true && core.supported !== false;

  const checkCore = useCallback(async () => {
    try {
      const info = await backend.coreInfo();
      setCore(info);
      if (info.installed && info.supported !== false) {
        setCoreState("ready");
        return;
      }
    } catch {
      /* fall through to a download attempt */
    }
    await installCore();
  }, [backend, installCore]);

  useEffect(() => {
    void refresh();
    void checkCore();
  }, [refresh, checkCore]);

  useEffect(() => {
    const quiet = () => void loadAll().catch(() => undefined);
    const offChanged = backend.onChanged(quiet);
    const offError = backend.onError((message) => {
      fail(new Error(message));
      quiet();
    });
    return () => {
      offChanged();
      offError();
    };
  }, [backend, loadAll, fail]);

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
      if (coreState !== "ready" && !(await installCore())) throw new Error(tRef.current("core.failed"));
      await backend.start();
      await loadAll();
    });
  }, [backend, guarded, loadAll, coreState, installCore]);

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

  const setMode = useCallback(
    async (next: Mode) => {
      await guarded("mode", async () => {
        await backend.setMode(next);
      });
      await loadAll().catch(() => undefined);
    },
    [backend, guarded, loadAll],
  );

  const savePreferences = useCallback(
    async (p: Preferences) => {
      try {
        await backend.setPreferences(p);
        setSettings(await backend.getSettings());
        ok(tRef.current("prefs.saved"));
      } catch (e) {
        fail(e);
      }
    },
    [backend, fail, ok],
  );

  const mode: Mode = status?.running ? (status.tun ? "tun" : status.system_proxy ? "system" : "proxy") : (settings?.mode ?? "proxy");

  return {
    loaded,
    settings,
    mode,
    core,
    coreState,
    coreError,
    setMode,
    savePreferences,
    installCore,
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
