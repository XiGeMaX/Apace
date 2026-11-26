import { describe, expect, it } from "vitest";
import {
  RESTORE_MAX_BYTES,
  validateRestoreFileName,
  validateRestoreFileSize,
} from "./restore-file";

describe("restore file validation", () => {
  it("accepts SQLite backup names", () => {
    expect(() => validateRestoreFileName("apace-2026.db")).not.toThrow();
    expect(() => validateRestoreFileName("APACE.SQLITE3")).not.toThrow();
  });

  it("rejects unsupported names", () => {
    expect(() => validateRestoreFileName("")).toThrow("请选择一个备份文件");
    expect(() => validateRestoreFileName("apace.zip")).toThrow("SQLite");
  });

  it("enforces the empty and size limits", () => {
    expect(() => validateRestoreFileSize(0)).toThrow("空");
    expect(() => validateRestoreFileSize(RESTORE_MAX_BYTES + 1)).toThrow("40 MiB");
    expect(() => validateRestoreFileSize(RESTORE_MAX_BYTES)).not.toThrow();
  });
});
