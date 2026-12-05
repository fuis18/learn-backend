import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterEach, beforeEach } from "vitest";

import { SESSION_HINT_COOKIE } from "@/lib/session";

beforeEach(() => {
  // Default state: the server says a session hint exists, i.e. a
  // returning user with a live cookie. Tests that exercise the
  // logged-out path drop the cookie explicitly.
  document.cookie = `${SESSION_HINT_COOKIE}=1; path=/`;
});

afterEach(() => {
  cleanup();
  // Both the "session verdict" flag and the hint cookie persist for
  // real users (that is the whole point): drop them between tests so
  // one test's logout/expiry does not silence the next test's bootstrap.
  localStorage.removeItem("auth.session");
  document.cookie = `${SESSION_HINT_COOKIE}=; path=/; max-age=0`;
});
