import type { CreateTunnelInput, Provider, TunnelProfile } from "../types";
import { configuredProviderIDs } from "./format";

export function defaultTunnelInput(
  defaultLocalUrl: string,
  providers: Provider[],
): CreateTunnelInput {
  const usableProviders = providers.filter((provider) => provider.isEnabled !== false);
  const cloudflare = usableProviders.find((provider) => provider.id === "cloudflare");
  const providerId = cloudflare?.id ?? usableProviders[0]?.id ?? "cloudflare";
  return {
    name: "",
    sourceType: "LOCAL",
    localUrl: defaultLocalUrl || "http://127.0.0.1:8080",
    providerId,
    providerIds: [providerId],
    autoStart: false,
    healthPath: "/",
    healthIntervalSeconds: 30,
    expectedStatusMin: 200,
    expectedStatusMax: 399,
  };
}

export function tunnelInputFromProfile(tunnel: TunnelProfile): CreateTunnelInput {
  const providerIds = configuredProviderIDs(tunnel);
  return {
    name: tunnel.name,
    sourceType: tunnel.sourceType,
    localUrl: tunnel.localUrl,
    staticSiteId: tunnel.staticSiteId,
    providerId: providerIds[0] ?? tunnel.providerId,
    providerIds,
    autoStart: tunnel.autoStart,
    healthPath: tunnel.healthPath,
    healthIntervalSeconds: tunnel.healthIntervalSeconds,
    expectedStatusMin: tunnel.expectedStatusMin,
    expectedStatusMax: tunnel.expectedStatusMax,
  };
}
