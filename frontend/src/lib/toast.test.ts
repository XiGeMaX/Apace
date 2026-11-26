import { describe, expect, it } from "vitest";
import type { ToastMessage } from "../types";
import { latestToasts, MAX_TOASTS } from "./toast";

function message(id: number): ToastMessage {
  return { id, tone: "info", title: `Notification ${id}` };
}

describe("toast queue", () => {
  it("keeps only the newest five messages", () => {
    const messages = Array.from({ length: 8 }, (_, index) => message(index + 1));

    expect(latestToasts(messages)).toHaveLength(MAX_TOASTS);
    expect(latestToasts(messages).map((item) => item.id)).toEqual([4, 5, 6, 7, 8]);
  });

  it("does not mutate the source queue", () => {
    const messages = Array.from({ length: 6 }, (_, index) => message(index + 1));

    latestToasts(messages);

    expect(messages).toHaveLength(6);
  });
});
