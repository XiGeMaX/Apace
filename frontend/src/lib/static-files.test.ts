import { describe, expect, it } from "vitest";
import {
  hasHTMLEntry,
  mergePendingFiles,
  pendingFilesFromFileList,
} from "./static-files";

function fileAt(path: string, content = "fixture") {
  const file = new File([content], path.split("/").at(-1) ?? "file", {
    type: path.endsWith(".html") ? "text/html" : "application/octet-stream",
  });
  Object.defineProperty(file, "webkitRelativePath", { value: path });
  return file;
}

describe("static file normalization", () => {
  it("strips a shared folder root and preserves nested paths", () => {
    const files = pendingFilesFromFileList([
      fileAt("site/assets/app.js"),
      fileAt("site/index.html"),
      fileAt("site/.DS_Store"),
    ]);

    expect(files.map((file) => file.path)).toEqual([
      "assets/app.js",
      "index.html",
    ]);
  });

  it("rejects hidden files instead of publishing them", () => {
    expect(() => pendingFilesFromFileList([fileAt("site/.env")])).toThrow(
      "Unsupported static file path",
    );
  });

  it("replaces duplicate paths while merging a new selection", () => {
    const current = pendingFilesFromFileList([fileAt("index.html", "old")]);
    const incoming = pendingFilesFromFileList([
      fileAt("index.html", "new content"),
      fileAt("assets/app.css"),
    ]);

    const merged = mergePendingFiles(current, incoming);

    expect(merged.map((file) => file.path)).toEqual([
      "assets/app.css",
      "index.html",
    ]);
    expect(merged.find((file) => file.path === "index.html")?.size).toBe(11);
  });

  it("detects case-insensitive HTML entry files", () => {
    expect(hasHTMLEntry([{ path: "preview/index.HTML" }])).toBe(true);
    expect(hasHTMLEntry([{ path: "preview/readme.txt" }])).toBe(false);
  });
});
