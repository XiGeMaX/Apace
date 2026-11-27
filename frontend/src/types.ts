export type ProviderId = "cloudflare" | "localtunnel" | "serveo" | "localhost.run";
export type RunState = "STOPPED" | "STARTING" | "ONLINE" | "DEGRADED" | "STOPPING" | "ERROR" | "INTERRUPTED";
export type HealthState = "UNKNOWN" | "HEALTHY" | "USABLE" | "DEGRADED" | "STOPPED";
export type CoreMode = "BUILTIN" | "MANAGED" | "EXTERNAL";
export type TunnelSourceType = "LOCAL" | "STATIC";
export type MCPPermission = "BASIC" | "ADVANCED" | "FULL";
export type WebhookState = "ACTIVE" | "PAUSED" | "DISABLED";
export type WebhookDeliveryState = "PENDING" | "SUCCEEDED" | "RETRYING" | "FAILED";
export type ViewID = "tunnels" | "providers" | "logs" | "settings";

export interface Provider {
  id: ProviderId;
  name: string;
  description: string;
  isEnabled: boolean;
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
  webhooks?: Webhook[];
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

export interface StaticSitePage {
  sites: StaticSite[];
  hasMore: boolean;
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

export interface MCPSettings {
  enabled: boolean;
  permission: MCPPermission;
  tokenMasked: string;
  state: string;
  lastError?: string;
  lastRotatedAt?: string;
  riskAcknowledgedAt?: string;
}

export interface LocalInterfaceSettings {
  api: APISettings;
  mcp: MCPSettings;
}

export interface VariableCatalogEntry {
  key: string;
  token: string;
  type: string;
  unit?: string;
  description: string;
  category: string;
  namespace: string;
  cachePolicy: string;
  sensitivity: string;
}

export interface VariablePreviewInput {
  tunnelId?: string;
  template: string;
  destination: string;
}

export interface VariableTrace {
  key: string;
  token: string;
  start: number;
  end: number;
  type: string;
  unit?: string;
  source: string;
  cacheState: string;
  resolvedAt: string;
  sensitive: boolean;
  valueMasked: boolean;
}

export interface VariablePreviewResult {
  output: string;
  destination: string;
  traces: VariableTrace[];
}

export interface WebhookEventTypeEntry {
  type: string;
  description: string;
}

export interface WebhookSettings {
  enabled: boolean;
  timeoutSeconds: number;
  maxAttempts: number;
  retryBaseSeconds: number;
  failureThreshold: number;
  maxConcurrency: number;
  userAgent: string;
}

export interface UpdateWebhookSettingsInput {
  enabled?: boolean;
  timeoutSeconds?: number;
  maxAttempts?: number;
  retryBaseSeconds?: number;
  failureThreshold?: number;
  maxConcurrency?: number;
  userAgent?: string;
}

export interface Webhook {
  id: string;
  tunnelId: string;
  name: string;
  state: WebhookState;
  urlTemplate: string;
  bodyTemplate?: string;
  headers?: Record<string, string>;
  eventTypes: string[];
  allowPrivateTargets: boolean;
  signingSecretMasked: string;
  signingSecret?: string;
  version: number;
  consecutiveFailures: number;
  lastDeliveryAt?: string;
  lastError?: string;
  createdAt: string;
  updatedAt: string;
}

export interface CreateWebhookInput {
  name: string;
  urlTemplate: string;
  bodyTemplate?: string;
  headers?: Record<string, string>;
  eventTypes: string[];
  allowPrivateTargets: boolean;
}

export interface UpdateWebhookInput {
  name?: string;
  state?: WebhookState;
  urlTemplate?: string;
  bodyTemplate?: string;
  headers?: Record<string, string>;
  eventTypes?: string[];
  allowPrivateTargets?: boolean;
  signingSecret?: string;
  version: number;
}

export interface WebhookEvent {
  id: string;
  type: string;
  schemaVersion: string;
  occurredAt: string;
  tunnelId: string;
  providerId?: ProviderId;
  runId?: string;
  data: unknown;
}

export interface WebhookDelivery {
  id: string;
  webhookId: string;
  tunnelId: string;
  eventId: string;
  eventType: string;
  event: WebhookEvent;
  requestUrl: string;
  requestHeaders: Record<string, string>;
  requestBody: string;
  state: WebhookDeliveryState;
  attemptCount: number;
  nextAttemptAt: string;
  lastAttemptAt?: string;
  responseStatus?: number;
  responseBody?: string;
  lastError?: string;
  createdAt: string;
  updatedAt: string;
}

export interface BackupInfo {
  path: string;
  createdAt: string;
  size: number;
}

export interface RestoreInfo {
  restoredAt: string;
  sourceSize: number;
  schemaVersion: number;
  safetyBackup: BackupInfo;
  warnings?: string[];
}

export interface AppSnapshot {
  version: string;
  providers: Provider[];
  tunnels: TunnelProfile[];
  api: APISettings;
  mcp: MCPSettings;
  webhooks: WebhookSettings;
  webhookEvents: WebhookEventTypeEntry[];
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
