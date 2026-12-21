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
}
