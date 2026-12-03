import { create } from "zustand";

import { checkServerHealth } from "@/lib/health";

export type ServerStatus = "unknown" | "up" | "down";

interface ConnectivityState {
  browserOnline: boolean;
  serverStatus: ServerStatus;
  checking: boolean;
  setBrowserOnline: (online: boolean) => void;
  /** Re-checks /api/health and returns the result. Concurrent calls share one request. */
  check: () => Promise<boolean>;
}

// Module-level so two components can await the same in-flight check instead of
// firing duplicated health requests.
let inFlight: Promise<boolean> | null = null;

export const useConnectivityStore = create<ConnectivityState>((set) => ({
  browserOnline: typeof navigator === "undefined" ? true : navigator.onLine,
  serverStatus: "unknown",
  checking: false,

  setBrowserOnline: (browserOnline) => {
    set({ browserOnline });
    if (!browserOnline) {
      set({ serverStatus: "down" });
    }
  },

  check: () => {
    if (inFlight) return inFlight;

    set({ checking: true });
    inFlight = checkServerHealth()
      .then((ok) => {
        set({ checking: false, serverStatus: ok ? "up" : "down" });
        return ok;
      })
      .finally(() => {
        inFlight = null;
      });

    return inFlight;
  },
}));
