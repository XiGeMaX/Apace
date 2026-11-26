import { describe, expect, it } from "vitest";
import { BackendError, LocalizedError, localizedErrorMessage } from "./errors";

describe("localized error messages", () => {
  it("maps backend error codes to user-facing copy", () => {
    expect(localizedErrorMessage(new BackendError("VERSION_CONFLICT"))).toBe(
      "This item was changed elsewhere. Refresh and try again.",
    );
    expect(localizedErrorMessage(new BackendError("NETWORK_ERROR"))).toBe(
      "The backend could not be reached.",
    );
  });

  it("does not expose backend error messages", () => {
    const message = localizedErrorMessage(
      new Error("raw backend failure with internal details"),
    );

    expect(message).toBe("Something went wrong. Try again.");
    expect(message).not.toContain("raw backend");
  });

  it("preserves parameterized local validation messages", () => {
    expect(
      localizedErrorMessage(
        new LocalizedError("errors.staticUnsupportedPath", { path: ".env" }),
      ),
    ).toBe("Unsupported static file path: .env");
  });
});
