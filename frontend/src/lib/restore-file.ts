import { LocalizedError } from "./errors";

export const RESTORE_MAX_BYTES = 40 * 1024 * 1024;
export const RESTORE_ACCEPT =
  ".db,.sqlite,.sqlite3,.backup,.bak,application/vnd.sqlite3,application/x-sqlite3";

const SQLITE_HEADER = "SQLite format 3\u0000";
const allowedExtensions = [".db", ".sqlite", ".sqlite3", ".backup", ".bak"];

export function validateRestoreFileName(name: string): void {
  const normalized = name.trim().toLowerCase();
  if (!normalized) throw new LocalizedError("errors.restoreFileRequired");
  if (!allowedExtensions.some((extension) => normalized.endsWith(extension))) {
    throw new LocalizedError("errors.restoreFileType");
  }
}

export function validateRestoreFileSize(size: number): void {
  if (size <= 0) throw new LocalizedError("errors.restoreFileEmpty");
  if (size > RESTORE_MAX_BYTES) throw new LocalizedError("errors.restoreFileTooLarge");
}

export async function validateRestoreFile(file: File): Promise<void> {
  validateRestoreFileName(file.name);
  validateRestoreFileSize(file.size);

  const header = new Uint8Array(await file.slice(0, 16).arrayBuffer());
  if (new TextDecoder().decode(header) !== SQLITE_HEADER) {
    throw new LocalizedError("errors.restoreFileInvalid");
  }
}
