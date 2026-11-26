const MAX_NAME_LENGTH = 80;
const MAX_PORT = 65_535;

export interface HostTarget {
  key: string;
  baseUrl: string;
  hostname: string;
  protocol: "http:" | "https:";
  port?: number;
}

export interface PortParseResult {
  ports: number[];
  invalid: string[];
}

export function hostTargetFromAddress(value: string): HostTarget | undefined {
  const trimmed = value.trim();
  if (!trimmed) return undefined;
  const candidate = /^[a-z][a-z\d+.-]*:\/\//i.test(trimmed)
    ? trimmed
    : `http://${trimmed}`;

  let url: URL;
  try {
    url = new URL(candidate);
  } catch {
    return undefined;
  }
  if (
    (url.protocol !== "http:" && url.protocol !== "https:") ||
    !url.hostname ||
    url.username ||
    url.password ||
    url.search ||
    url.hash
  ) {
    return undefined;
  }

  const port = parsePort(url.port);
  const protocol = url.protocol;
  const hostname = url.hostname;
  const path = url.pathname === "/" ? "" : url.pathname.replace(/\/+$/, "");
  url.port = "";
  let baseUrl = url.toString();
  if (url.pathname === "/") baseUrl = baseUrl.slice(0, -1);

  return {
    key: `${protocol}//${hostname.toLowerCase()}${path}`,
    baseUrl,
    hostname,
    protocol,
    port,
  };
}

export function hostTargetFromUrl(value: string): HostTarget | undefined {
  return hostTargetFromAddress(value);
}

export function localUrlForHost(target: HostTarget, port?: number): string {
  const url = new URL(target.baseUrl);
  if (port !== undefined) url.port = String(port);
  const result = url.toString();
  return url.pathname === "/" && !url.search && !url.hash ? result.slice(0, -1) : result;
}

export function localUrlPort(value: string): number | undefined {
  const target = hostTargetFromUrl(value);
  return target?.port ?? defaultPort(target?.protocol);
}

export function parsePortList(value: string): PortParseResult {
  const ports: number[] = [];
  const invalid: string[] = [];
  for (const token of value.split(/[\s,，;；、]+/).filter(Boolean)) {
    const port = parsePort(token);
    if (port === undefined) {
      invalid.push(token);
      continue;
    }
    if (!ports.includes(port)) ports.push(port);
  }
  return { ports, invalid };
}

export function hostTunnelName(baseName: string, port?: number): string {
  const suffix = port === undefined ? "" : ` · ${port}`;
  return truncateName(`${baseName.trim()}${suffix}`);
}

export function defaultHostTunnelName(target: HostTarget, port?: number): string {
  const hostname = target.hostname.replace(/^\[|\]$/g, "") || target.hostname;
  return truncateName(port === undefined ? hostname : `${hostname}:${port}`);
}

function parsePort(value: string | undefined): number | undefined {
  if (!value || !/^\d+$/.test(value)) return undefined;
  const port = Number(value);
  return port >= 1 && port <= MAX_PORT ? port : undefined;
}

function defaultPort(protocol?: HostTarget["protocol"]): number | undefined {
  if (protocol === "http:") return 80;
  if (protocol === "https:") return 443;
  return undefined;
}

function truncateName(value: string): string {
  return Array.from(value).slice(0, MAX_NAME_LENGTH).join("");
}
