import { describe, expect, it } from "vitest";

import { ApiError } from "./api";
import {
  ERROR_MESSAGES,
  getErrorMessage,
  isNetworkError,
  isServerUnavailable,
} from "./errors";

describe("getErrorMessage", () => {
  it("maps network failures to a connection message", () => {
    expect(getErrorMessage(ApiError.network())).toBe(ERROR_MESSAGES.network);
  });

  it("maps an offline fast-fail to the offline message", () => {
    const offline = new ApiError("You're offline.", 0, "offline");
    expect(getErrorMessage(offline)).toBe(ERROR_MESSAGES.offline);
    // It is not a network attempt: the request never left the page.
    expect(isNetworkError(offline)).toBe(false);
  });

  it("maps 5xx to a server message", () => {
    expect(getErrorMessage(new ApiError("internal server error", 500))).toBe(
      ERROR_MESSAGES.server,
    );
  });

  it("maps gateway errors to an unavailable message", () => {
    expect(getErrorMessage(new ApiError("bad gateway", 502))).toBe(
      ERROR_MESSAGES.unavailable,
    );
    expect(getErrorMessage(new ApiError("unavailable", 503))).toBe(
      ERROR_MESSAGES.unavailable,
    );
    expect(getErrorMessage(new ApiError("timeout", 504))).toBe(
      ERROR_MESSAGES.unavailable,
    );
  });

  it("maps a 401 to an expired session by default", () => {
    expect(getErrorMessage(new ApiError("no session", 401))).toBe(
      ERROR_MESSAGES.sessionExpired,
    );
  });

  it("keeps the server message for a login 401", () => {
    expect(
      getErrorMessage(new ApiError("invalid email or password", 401), undefined, {
        keepUnauthorizedMessage: true,
      }),
    ).toBe("invalid email or password");
  });

  it("keeps the backend phrasing for business errors", () => {
    expect(getErrorMessage(new ApiError("email already registered", 409))).toBe(
      "email already registered",
    );
  });

  it("falls back for unknown values", () => {
    expect(getErrorMessage(new Error("boom"))).toBe(ERROR_MESSAGES.fallback);
    expect(getErrorMessage("boom", "custom fallback")).toBe("custom fallback");
  });
});

describe("error predicates", () => {
  it("detects network failures", () => {
    expect(isNetworkError(ApiError.network())).toBe(true);
    expect(isNetworkError(new ApiError("boom", 500))).toBe(false);
    expect(isNetworkError(new Error("boom"))).toBe(false);
  });

  it("detects an unavailable server", () => {
    expect(isServerUnavailable(ApiError.network())).toBe(true);
    expect(isServerUnavailable(new ApiError("down", 503))).toBe(true);
    expect(isServerUnavailable(new ApiError("boom", 500))).toBe(false);
    expect(isServerUnavailable(new ApiError("bad", 400))).toBe(false);
  });
});
