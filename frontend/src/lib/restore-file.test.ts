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
    expect(() => validateRestoreFileName("")).toThrow("Choose a backup file");
    expect(() => validateRestoreFileName("apace.zip")).toThrow("SQLite");
  });

  it("enforces the empty and size limits", () => {
    expect(() => validateRestoreFileSize(0)).toThrow("empty");
    expect(() => validateRestoreFileSize(RESTORE_MAX_BYTES + 1)).toThrow("40 MiB");
    expect(() => validateRestoreFileSize(RESTORE_MAX_BYTES)).not.toThrow();
  });
});
