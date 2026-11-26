import { LocalizedError } from "./errors";

export const STATIC_MAX_FILES = 500;
export const STATIC_MAX_FILE_BYTES = 20 * 1024 * 1024;
export const STATIC_MAX_TOTAL_BYTES = 100 * 1024 * 1024;
export const STATIC_MAX_PATH_BYTES = 1024;

export interface PendingStaticFile {
  path: string;
  size: number;
  file: File;
}

interface RawStaticFile {
  path: string;
  size: number;
  file: File;
}

interface FileSystemEntryLike {
  isFile: boolean;
  isDirectory: boolean;
  name: string;
  fullPath: string;
  file?: (success: (file: File) => void, failure: (error: DOMException) => void) => void;
  createReader?: () => FileSystemDirectoryReaderLike;
}

interface FileSystemDirectoryReaderLike {
  readEntries: (
    success: (entries: FileSystemEntryLike[]) => void,
    failure: (error: DOMException) => void,
  ) => void;
}

export function pendingFilesFromFileList(files: File[]): PendingStaticFile[] {
  return normalizeCandidates(
    files.map((file) => ({
      path: file.webkitRelativePath || file.name,
      size: file.size,
      file,
    })),
  );
}

export async function pendingFilesFromDrop(dataTransfer: DataTransfer): Promise<PendingStaticFile[]> {
  const items = Array.from(dataTransfer.items ?? []);
  const entries = items
    .filter((item) => item.kind === "file")
    .map(entryFromDataTransferItem)
    .filter((entry): entry is FileSystemEntryLike => entry !== null);
  if (entries.length) {
    const raw = (await Promise.all(entries.map(readEntry))).flat();
    if (raw.length) return normalizeCandidates(raw);
  }
  return pendingFilesFromFileList(Array.from(dataTransfer.files));
}

function entryFromDataTransferItem(item: DataTransferItem): FileSystemEntryLike | null {
  const legacyItem = item as unknown as {
    webkitGetAsEntry?: () => unknown;
  };
  const entry = legacyItem.webkitGetAsEntry?.();
  if (!entry || typeof entry !== "object") return null;
  const candidate = entry as Partial<FileSystemEntryLike>;
  if (
    typeof candidate.name !== "string" ||
    typeof candidate.fullPath !== "string" ||
    typeof candidate.isFile !== "boolean" ||
    typeof candidate.isDirectory !== "boolean"
  ) {
    return null;
  }
  return candidate as FileSystemEntryLike;
}

export function mergePendingFiles(
  current: PendingStaticFile[],
  incoming: PendingStaticFile[],
): PendingStaticFile[] {
  const merged = new Map(current.map((file) => [file.path, file]));
  for (const file of incoming) merged.set(file.path, file);
  return validateFiles([...merged.values()]);
}

export function validateFiles(files: PendingStaticFile[]): PendingStaticFile[] {
  if (files.length > STATIC_MAX_FILES) {
    throw new LocalizedError("errors.staticTooManyFiles", {
      count: STATIC_MAX_FILES,
    });
  }
  let total = 0;
  const seen = new Set<string>();
  for (const file of files) {
    if (seen.has(file.path)) {
      throw new LocalizedError("errors.staticDuplicatePath", { path: file.path });
    }
    seen.add(file.path);
    if (file.size > STATIC_MAX_FILE_BYTES) {
      throw new LocalizedError("errors.staticFileTooLarge", { path: file.path });
    }
    total += file.size;
    if (total > STATIC_MAX_TOTAL_BYTES) {
      throw new LocalizedError("errors.staticTotalTooLarge");
    }
  }
  return [...files].sort((left, right) => left.path.localeCompare(right.path));
}

export function formatFileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KiB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MiB`;
}

export function hasHTMLEntry(files: Array<Pick<PendingStaticFile, "path">>): boolean {
  return files.some((file) => /\.html?$/i.test(file.path));
}

export async function fileToBase64(file: File): Promise<string> {
  const bytes = new Uint8Array(await file.arrayBuffer());
  let binary = "";
  const chunkSize = 0x8000;
  for (let index = 0; index < bytes.length; index += chunkSize) {
    binary += String.fromCharCode(...bytes.subarray(index, index + chunkSize));
  }
  return btoa(binary);
}

function normalizeCandidates(raw: RawStaticFile[]): PendingStaticFile[] {
  const cleaned = raw
    .map((item) => ({
      ...item,
      path: cleanRelativePath(item.path),
    }))
    .filter((item) => !isIgnoredPath(item.path));
  if (!cleaned.length) return [];

  const parts = cleaned.map((item) => item.path.split("/"));
  const first = parts[0]?.[0];
  const stripRoot =
    Boolean(first) &&
    parts.every((segments) => segments.length > 1 && segments[0] === first);
  const normalized = cleaned.map((item, index) => {
    const path = (stripRoot ? parts[index].slice(1) : parts[index]).join("/");
    if (!path) throw new LocalizedError("errors.staticNoFiles");
    return { ...item, path: safePath(path) };
  });
  return validateFiles(normalized);
}

async function readEntry(entry: FileSystemEntryLike): Promise<RawStaticFile[]> {
  if (entry.isFile) {
    const file = await readFileEntry(entry);
    return [{ path: file.webkitRelativePath || entry.fullPath || file.name, size: file.size, file }];
  }
  if (!entry.isDirectory || !entry.createReader) return [];
  const reader = entry.createReader();
  const children: FileSystemEntryLike[] = [];
  while (true) {
    const batch = await readDirectoryBatch(reader);
    if (!batch.length) break;
    children.push(...batch);
  }
  return (await Promise.all(children.map(readEntry))).flat();
}

function readFileEntry(entry: FileSystemEntryLike): Promise<File> {
  return new Promise((resolve, reject) => {
    if (!entry.file) {
      reject(new LocalizedError("errors.staticFileUnreadable", { name: entry.name }));
      return;
    }
    entry.file(resolve, reject);
  });
}

function readDirectoryBatch(
  reader: FileSystemDirectoryReaderLike,
): Promise<FileSystemEntryLike[]> {
  return new Promise((resolve, reject) => reader.readEntries(resolve, reject));
}

function cleanRelativePath(value: string): string {
  return value
    .replaceAll("\\", "/")
    .replace(/^\/+/, "")
    .split("/")
    .filter((segment) => segment && segment !== ".")
    .join("/");
}

function safePath(value: string): string {
  if (new TextEncoder().encode(value).length > STATIC_MAX_PATH_BYTES) {
    throw new LocalizedError("errors.staticPathTooLong");
  }
  const segments = value.split("/");
  if (
    !value ||
    segments.some(
      (segment) =>
        !segment ||
        segment === "." ||
        segment === ".." ||
        segment.startsWith(".") ||
        segment.includes("\0"),
    )
  ) {
    throw new LocalizedError("errors.staticUnsupportedPath", { path: value });
  }
  return segments.join("/");
}

function isIgnoredPath(path: string): boolean {
  const segments = path.split("/");
  return segments.some(
    (segment) => segment === ".DS_Store" || segment === "Thumbs.db" || segment === "desktop.ini",
  );
}
