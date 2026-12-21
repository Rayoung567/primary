export interface Profile {
  name: string;
  active: boolean;
  nodes: number;
  format: string;
  source?: string;
  updated_at: string;
  last_error?: string;
}

export interface NodeRow {
  index: number;
  name: string;
  protocol: string;
  server: string;
  port: number;
  selected: boolean;
}

export interface SubscriptionMeta {
  name?: string;
  web_page?: string;
  upload?: number;
  download?: number;
  total?: number;
  expire?: number;
}

export interface Status {
  running: boolean;
  pid?: number;
  profile?: string;
  listen_addr: string;
  listen_port: number;
  selected?: string;
  current?: string;
  meta?: SubscriptionMeta;
  nodes: number;
  log_path: string;
  /** How traffic is captured while running. */
  tun?: boolean;
  system_proxy?: boolean;
  /** The system proxy still points at a core that is gone (internet broken). */
  stale_proxy?: boolean;
  /** Set when the core went away without the user disconnecting. */
  core_exited?: CoreExit;
}

export interface CoreExit {
  /** ISO timestamp of when the exit was noticed. */
  at: string;
  /** The original system proxy settings are back. */
  proxy_restored: boolean;
}

/** proxy = local port only, system = OS proxy settings, tun = whole system. */
export type Mode = "proxy" | "system" | "tun";

export interface Settings {
  mode: Mode;
  /** 0 = scheduled subscription updates are off. */
  auto_update_hours: number;
  close_to_tray: boolean;
}

export interface CoreInfo {
  installed: boolean;
  path?: string;
  version?: string;
  /** False when the core is older than the minimum supported version. */
  supported?: boolean;
  error?: string;
}

export interface Preferences {
  autoUpdateHours?: number;
  closeToTray?: boolean;
}

/** Everything the UI needs from the Go side. Implemented over Tauri commands. */
export interface Backend {
  listProfiles(): Promise<Profile[]>;
  listNodes(profile: string): Promise<NodeRow[]>;
  status(): Promise<Status>;
  importProfile(name: string, url: string): Promise<void>;
  updateProfile(name: string): Promise<void>;
  useProfile(name: string): Promise<void>;
  removeProfile(name: string): Promise<void>;
  selectNode(profile: string, node: string): Promise<void>;
  start(): Promise<void>;
  stop(): Promise<void>;
  restart(): Promise<void>;
  logs(lines: number): Promise<string>;
  getSettings(): Promise<Settings>;
  /** Saves the traffic mode and applies it to a running core. */
  setMode(mode: Mode): Promise<void>;
  setPreferences(p: Preferences): Promise<void>;
  coreInfo(): Promise<CoreInfo>;
  /** Downloads sing-box and verifies its SHA-256 checksum. */
  installCore(): Promise<void>;
  /** Tells the native side (tray menu) which language the window uses. */
  setLanguage(lang: string): void;
  /** Called when the native side changed something (tray action, scheduled update). */
  onChanged(cb: () => void): () => void;
  /** Called with the error text of an action that was started from the tray. */
  onError(cb: (message: string) => void): () => void;
}
