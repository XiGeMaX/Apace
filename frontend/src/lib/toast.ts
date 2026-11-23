import type { ToastMessage } from "../types";

export const MAX_TOASTS = 5;

export function latestToasts(messages: ToastMessage[]): ToastMessage[] {
  return messages.slice(-MAX_TOASTS);
}
