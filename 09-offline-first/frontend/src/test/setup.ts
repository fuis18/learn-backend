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

// jsdom has no ResizeObserver and Base UI measures its popups with it.
if (!("ResizeObserver" in window)) {
  class ResizeObserverStub {
    observe() {}
    unobserve() {}
    disconnect() {}
  }
  Object.defineProperty(window, "ResizeObserver", {
    writable: true,
    value: ResizeObserverStub,
  });
}

// Same story for matchMedia (theme store reads the OS preference).
if (typeof window.matchMedia !== "function") {
  Object.defineProperty(window, "matchMedia", {
    writable: true,
    value: (query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addListener: () => {},
      removeListener: () => {},
      addEventListener: () => {},
      removeEventListener: () => {},
      dispatchEvent: () => false,
    }),
  });
}

afterEach(() => {
  cleanup();
  // The registry focus preference is persisted by zustand in localStorage
  // ("focus-preference"): drop it so one test's choice does not leak into
  // the next test's initial focus.
  localStorage.clear();
  document.cookie = `${SESSION_HINT_COOKIE}=; path=/; max-age=0`;
});
