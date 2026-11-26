import { describe, expect, it } from "vitest";
import {
  apiBaseURL,
  formatBackupSize,
  interfaceBaseURL,
  mcpEndpoint,
  mcpPermissionCopy,
  needsFullPermissionRisk,
} from "./settings";

describe("MCP settings", () => {
  it("requires risk acknowledgement only when entering full access", () => {
    expect(needsFullPermissionRisk("BASIC", "FULL")).toBe(true);
    expect(needsFullPermissionRisk("ADVANCED", "FULL")).toBe(true);
    expect(needsFullPermissionRisk("FULL", "FULL")).toBe(false);
    expect(needsFullPermissionRisk("FULL", "ADVANCED")).toBe(false);
  });

  it("describes the three permission levels without ambiguity", () => {
    expect(mcpPermissionCopy.BASIC.summary).toContain("最近一月");
    expect(mcpPermissionCopy.ADVANCED.summary).toContain("添加记录");
    expect(mcpPermissionCopy.FULL.summary).toContain("全部资源");
    expect(mcpPermissionCopy.FULL.detail).toContain("监听地址及 Token 轮换仍只能在应用设置中操作");
  });

  it("builds the MCP endpoint from the shared listen address", () => {
    expect(interfaceBaseURL(" 127.0.0.1:17890 ")).toBe("http://127.0.0.1:17890");
    expect(apiBaseURL("127.0.0.1:17890")).toBe("http://127.0.0.1:17890/api/v1");
    expect(mcpEndpoint("127.0.0.1:17890")).toBe("http://127.0.0.1:17890/mcp");
  });

  it("does not expose endpoints while listening is disabled", () => {
    expect(interfaceBaseURL("")).toBe("");
    expect(apiBaseURL("   ")).toBe("");
    expect(mcpEndpoint("")).toBe("");
  });

  it("formats backup sizes for compact display", () => {
    expect(formatBackupSize(512)).toBe("512 B");
    expect(formatBackupSize(1536)).toBe("1.5 KB");
    expect(formatBackupSize(2 * 1024 * 1024)).toBe("2.0 MB");
  });
});
