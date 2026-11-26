import { describe, expect, it } from "vitest";
import {
  defaultHostTunnelName,
  hostTargetFromAddress,
  hostTunnelName,
  localUrlForHost,
  localUrlPort,
  parsePortList,
} from "./tunnel-host";

describe("tunnel host addresses", () => {
  it("adds HTTP by default and separates an optional port", () => {
    const target = hostTargetFromAddress("localhost:5173");

    expect(target?.key).toBe("http://localhost");
    expect(target?.baseUrl).toBe("http://localhost");
    expect(target?.port).toBe(5173);
    expect(localUrlForHost(target!, 8080)).toBe("http://localhost:8080");
  });

  it("groups different ports under the same HTTPS host while preserving the path", () => {
    const target = hostTargetFromAddress("https://example.test:8443/api");

    expect(target?.key).toBe("https://example.test/api");
    expect(target?.port).toBe(8443);
    expect(localUrlForHost(target!, 9000)).toBe("https://example.test:9000/api");
  });

  it("keeps different paths on the same host separate", () => {
    const api = hostTargetFromAddress("https://example.test/api");
    const admin = hostTargetFromAddress("https://example.test/admin");

    expect(api?.key).not.toBe(admin?.key);
  });

  it("merges ports only when protocol, host, and path match", () => {
    const first = hostTargetFromAddress("https://example.test:8443/api");
    const second = hostTargetFromAddress("https://example.test:9443/api/");

    expect(first?.key).toBe(second?.key);
  });

  it("rejects unsupported or unsafe address shapes", () => {
    expect(hostTargetFromAddress("ftp://example.test")).toBeUndefined();
    expect(hostTargetFromAddress("https://user:secret@example.test")).toBeUndefined();
    expect(hostTargetFromAddress("http://example.test?token=secret")).toBeUndefined();
  });

  it("reports effective default ports", () => {
    expect(localUrlPort("http://127.0.0.1")).toBe(80);
    expect(localUrlPort("https://example.test")).toBe(443);
    expect(localUrlPort("http://127.0.0.1:8080")).toBe(8080);
  });
});

describe("tunnel port input", () => {
  it("accepts comma and space separated ports and removes duplicates", () => {
    expect(parsePortList("3000, 5173 3000，8080")).toEqual({
      ports: [3000, 5173, 8080],
      invalid: [],
    });
  });

  it("reports invalid port values without discarding valid ones", () => {
    expect(parsePortList("3000, nope, 65536, 0, 443")).toEqual({
      ports: [3000, 443],
      invalid: ["nope", "65536", "0"],
    });
  });

  it("creates concise tunnel names", () => {
    const target = hostTargetFromAddress("http://192.168.1.20")!;

    expect(hostTunnelName("Development", 8080)).toBe("Development · 8080");
    expect(defaultHostTunnelName(target, 8080)).toBe("192.168.1.20:8080");
  });
});
