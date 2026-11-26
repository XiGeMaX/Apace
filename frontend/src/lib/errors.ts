import { t } from "../i18n";

const errorKeys: Record<string, string> = {
  CONFLICT: "errors.conflict",
  FORBIDDEN: "errors.forbidden",
  HOST_KEY_MISMATCH: "errors.hostKeyMismatch",
  INVALID_REQUEST: "errors.validation",
  METHOD_NOT_FOUND: "errors.methodUnavailable",
  NETWORK_ERROR: "errors.network",
  NOT_FOUND: "errors.notFound",
  OPERATION_TIMEOUT: "errors.timeout",
  PERMISSION_DENIED: "errors.permissionDenied",
  UI_METHOD_FAILED: "errors.unexpected",
  VALIDATION_ERROR: "errors.validation",
  VERSION_CONFLICT: "errors.versionConflict",
};

export class BackendError extends Error {
  readonly code: string;

  constructor(code: string) {
    super(`Backend error: ${code}`);
    this.name = "BackendError";
    this.code = code;
  }
}

export class LocalizedError extends Error {
  readonly key: string;
  readonly params?: Record<string, unknown>;

  constructor(key: string, params?: Record<string, unknown>) {
    super(t(key, params ?? {}));
    this.name = "LocalizedError";
    this.key = key;
    this.params = params;
  }
}

export function localizedErrorMessage(
  error: unknown,
  fallbackKey = "errors.unexpected",
): string {
  if (error instanceof LocalizedError) {
    return t(error.key, error.params ?? {});
  }
  const code = error instanceof BackendError ? error.code : inferErrorCode(error);
  return t(errorKeys[code] ?? fallbackKey);
}

function inferErrorCode(error: unknown): string {
  const message = error instanceof Error ? error.message : String(error);
  if (/version conflict/i.test(message)) return "VERSION_CONFLICT";
  if (/not found/i.test(message)) return "NOT_FOUND";
  if (/permission denied/i.test(message)) return "PERMISSION_DENIED";
  if (/host key changed/i.test(message)) return "HOST_KEY_MISMATCH";
  if (/invalid input|must |invalid |required/i.test(message)) return "VALIDATION_ERROR";
  if (/timed out|deadline exceeded/i.test(message)) return "OPERATION_TIMEOUT";
  if (/conflict/i.test(message)) return "CONFLICT";
  return "UNKNOWN";
}
