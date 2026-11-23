export type ProviderId = "cloudflare" | "localtunnel" | "serveo" | "localhost.run";
export type RunState = "STOPPED" | "STARTING" | "ONLINE" | "DEGRADED" | "STOPPING" | "ERROR" | "INTERRUPTED";
export type HealthState = "UNKNOWN" | "HEALTHY" | "USABLE" | "DEGRADED" | "STOPPED";
export type CoreMode = "BUILTIN" | "MANAGED" | "EXTERNAL";
export type TunnelSourceType = "LOCAL" | "STATIC";
export type ViewID = "tunnels" | "providers" | "logs" | "api" | "settings";

export interface Provider {
  id: ProviderId;
  name: string;
  description: string;
  coreMode: CoreMode;
  corePath: string;
  coreVersion: string;
  coreSha256?: string;
  endpoint: string;
  sshHost?: string;
  sshPort?: number;
  sshUser?: string;
  priority: number;
  status: HealthState;
  lastCheckedAt?: string;
  lastError?: string;
  updatedAt: string;
}

export interface TunnelRun {
  id: string;
  profileId: string;
  providerId: ProviderId;
  publicUrl?: string;
  state: RunState;
  healthScore: number;
  healthState: HealthState;
  latencyMs: number;
  localReachable: boolean;
  publicReachable: boolean;
  lastHealthAt?: string;
  lastError?: string;
  startedAt: string;
  endedAt?: string;
}

export interface TunnelProfile {
  id: string;
  name: string;
  sourceType: TunnelSourceType;
  localUrl: string;
  staticSiteId?: string;
  staticSite?: StaticSite;
  providerId: ProviderId;
  providerIds?: ProviderId[];
  isEnabled: boolean;
  autoStart: boolean;
  healthPath: string;
  healthIntervalSeconds: number;
  expectedStatusMin: number;
  expectedStatusMax: number;
  version: number;
  createdAt: string;
  updatedAt: string;
  currentRun?: TunnelRun;
  providerRuns?: TunnelRun[];
}

export interface StaticSiteFile {
  path: string;
  size: number;
}

export interface StaticSite {
  id: string;
  entryPath: string;
  fileCount: number;
  totalSize: number;
  files: StaticSiteFile[];
  createdAt: string;
  updatedAt: string;
}

export interface StaticSiteDraft {
  id: string;
  fileCount: number;
  totalSize: number;
  files: StaticSiteFile[];
}

export interface APISettings {
  enabled: boolean;
  listen: string;
  tokenMasked: string;
  state: string;
  lastError?: string;
  lastRotatedAt?: string;
}

export interface AppSnapshot {
  version: string;
  providers: Provider[];
  tunnels: TunnelProfile[];
  api: APISettings;
}

export interface CreateTunnelInput {
  name: string;
  sourceType: TunnelSourceType;
  localUrl: string;
  staticSiteId?: string;
  providerId: ProviderId;
  providerIds?: ProviderId[];
  autoStart: boolean;
  healthPath: string;
  healthIntervalSeconds: number;
  expectedStatusMin: number;
  expectedStatusMax: number;
}

export interface UpdateTunnelInput extends Partial<CreateTunnelInput> {
  isEnabled?: boolean;
  version: number;
}

export interface LogEntry {
  id: number;
  runId?: string;
  providerId?: ProviderId;
  level: string;
  message: string;
  fields?: Record<string, unknown>;
  createdAt: string;
}

export interface HealthSnapshot {
  score: number;
  state: HealthState;
  latencyMs: number;
  localReachable: boolean;
  publicReachable: boolean;
  checkedAt: string;
  localError?: string;
  publicError?: string;
}

export interface AsyncOperation {
  id: string;
  type: string;
  targetResourceId: string;
  state: string;
  progress: number;
  result?: unknown;
  error?: string;
}

export interface CoreStatus {
  providerId: ProviderId;
  mode: CoreMode;
  path?: string;
  version?: string;
  sha256?: string;
  available: boolean;
  message?: string;
  checkedAt: string;
}

export interface ToastMessage {
  id: number;
  tone: "success" | "error" | "info";
  title: string;
  detail?: string;
}
