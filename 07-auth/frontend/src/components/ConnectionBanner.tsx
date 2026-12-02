import { useCallback, useEffect, useRef } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { RefreshCw, ServerOff, WifiOff } from "lucide-react";
import { cn } from "cn";

import { Button } from "@/components/ui/button";
import { CONFIG } from "@/config";
import { API_REACHABLE_EVENT, API_UNREACHABLE_EVENT } from "@/lib/api";
import { useConnectivityStore } from "@/store/connectivityStore";

/**
 * Global connectivity monitor + banner.
 *
 * It watches the browser (online/offline), the API events emitted by
 * `apiFetch`, and a `/api/health` heartbeat. When the backend goes down it
 * shows a dismissible-free banner and keeps retrying with backoff; on
 * recovery it refreshes every failed query automatically.
 */
const ConnectionBanner = () => {
  const queryClient = useQueryClient();
  const browserOnline = useConnectivityStore((state) => state.browserOnline);
  const serverStatus = useConnectivityStore((state) => state.serverStatus);
  const checking = useConnectivityStore((state) => state.checking);
  const setBrowserOnline = useConnectivityStore(
    (state) => state.setBrowserOnline,
  );
  const check = useConnectivityStore((state) => state.check);

  // Mirrors the latest status so event handlers can tell "was down" without
  // being re-registered on every render.
  const statusRef = useRef(serverStatus);
  statusRef.current = serverStatus;

  const runCheck = useCallback(async () => {
    const wasDown = statusRef.current === "down";
    const ok = await check();

    if (ok && wasDown) {
      // The API is back: refetch whatever failed while it was unreachable.
      await queryClient.invalidateQueries();
    }

    return ok;
  }, [check, queryClient]);

  // Browser online/offline events.
  useEffect(() => {
    const handleOnline = () => {
      setBrowserOnline(true);
      void runCheck();
    };
    const handleOffline = () => setBrowserOnline(false);

    window.addEventListener("online", handleOnline);
    window.addEventListener("offline", handleOffline);
    return () => {
      window.removeEventListener("online", handleOnline);
      window.removeEventListener("offline", handleOffline);
    };
  }, [runCheck, setBrowserOnline]);

  // API events. When requests start failing (or the server answers again while
  // the banner is up) confirm with /api/health before changing the UI.
  useEffect(() => {
    let timeout: number | undefined;

    const scheduleCheck = () => {
      window.clearTimeout(timeout);
      // Many requests fail together when the backend drops: debounce them.
      timeout = window.setTimeout(() => void runCheck(), 500);
    };

    const handleReachable = () => {
      if (statusRef.current === "down") {
        scheduleCheck();
      }
    };

    window.addEventListener(API_UNREACHABLE_EVENT, scheduleCheck);
    window.addEventListener(API_REACHABLE_EVENT, handleReachable);
    return () => {
      window.clearTimeout(timeout);
      window.removeEventListener(API_UNREACHABLE_EVENT, scheduleCheck);
      window.removeEventListener(API_REACHABLE_EVENT, handleReachable);
    };
  }, [runCheck]);

  // Check immediately when the tab becomes visible again.
  useEffect(() => {
    const handleVisibility = () => {
      if (document.visibilityState === "visible") {
        void runCheck();
      }
    };

    document.addEventListener("visibilitychange", handleVisibility);
    return () =>
      document.removeEventListener("visibilitychange", handleVisibility);
  }, [runCheck]);

  // Heartbeat while healthy, exponential retry while down.
  useEffect(() => {
    if (!browserOnline) return;

    let cancelled = false;
    let timer: number | undefined;
    let delay = CONFIG.HEALTH_RETRY_INTERVAL_MS;

    const schedule = (nextDelay: number) => {
      if (cancelled) return;
      timer = window.setTimeout(tick, nextDelay);
    };

    const tick = async () => {
      if (cancelled) return;

      // Hidden tabs do not need heartbeats; visibilitychange catches up.
      if (document.visibilityState !== "visible") {
        schedule(delay);
        return;
      }

      const ok = await runCheck();
      if (cancelled) return;

      if (ok) {
        delay = CONFIG.HEALTH_CHECK_INTERVAL_MS;
      } else {
        delay = Math.min(
          Math.max(delay, CONFIG.HEALTH_RETRY_INTERVAL_MS) * 2,
          CONFIG.HEALTH_MAX_RETRY_INTERVAL_MS,
        );
      }

      schedule(delay);
    };

    void tick();

    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [browserOnline, runCheck]);

  const isOffline = !browserOnline;
  const isServerDown = browserOnline && serverStatus === "down";

  if (!isOffline && !isServerDown) {
    return null;
  }

  return (
    <div
      role="status"
      aria-live="polite"
      className="flex flex-wrap items-center justify-between gap-2 border-b border-destructive/30 bg-destructive/10 px-4 py-2 text-sm text-destructive"
    >
      <div className="flex items-center gap-2">
        {isOffline ? (
          <WifiOff className="size-4 shrink-0" aria-hidden="true" />
        ) : (
          <ServerOff className="size-4 shrink-0" aria-hidden="true" />
        )}
        <span>
          {isOffline
            ? "You're offline. Check your internet connection."
            : "The server is unavailable. Trying to reconnect..."}
        </span>
      </div>

      <Button
        type="button"
        size="sm"
        variant="outline"
        onClick={() => void runCheck()}
        disabled={checking || isOffline}
      >
        <RefreshCw className={cn("size-4", checking && "animate-spin")} />
        {checking ? "Retrying..." : "Retry"}
      </Button>
    </div>
  );
};

export default ConnectionBanner;
