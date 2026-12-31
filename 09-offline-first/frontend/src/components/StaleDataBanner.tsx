import { useEffect, useState } from "react";
import { History } from "lucide-react";

import { API_RESPONSE_EVENT, type ApiResponseDetail } from "@/lib/api";

/**
 * "Showing saved data" indicator.
 *
 * When the network fails, the Service Worker answers GET /api/* from
 * the Cache API and marks the answer (X-API-Source), which api.ts
 * reports in API_RESPONSE_EVENT. This banner appears on the first
 * cached answer and disappears on the first fresh network answer, so
 * saved data is never presented as if it were live.
 *
 * Connectivity itself stays ConnectionBanner's job: its /api/health
 * heartbeat is the source of truth for "is the server up", while this
 * banner only speaks about WHERE THE DATA CAME FROM. The two can show
 * at the same time (server down AND showing saved answers), and the
 * recovery flow of ConnectionBanner (invalidate everything → refetch)
 * is what clears this one.
 *
 * It is deliberately sticky: while offline, every read keeps coming
 * from the cache and re-marks it; only a real network answer ends it.
 */
const StaleDataBanner = () => {
  const [stale, setStale] = useState(false);

  useEffect(() => {
    const handleResponse = (event: Event) => {
      const detail = (event as CustomEvent<ApiResponseDetail>).detail;
      if (!detail) return;
      setStale(detail.source === "cache");
    };
    window.addEventListener(API_RESPONSE_EVENT, handleResponse);
    return () => window.removeEventListener(API_RESPONSE_EVENT, handleResponse);
  }, []);

  if (!stale) return null;

  return (
    <div
      role="status"
      aria-live="polite"
      className="flex items-center gap-2 border-b border-border bg-muted px-4 py-2 text-sm text-muted-foreground"
    >
      <History className="size-4 shrink-0" aria-hidden="true" />
      <span>Showing saved data. Some information may be out of date.</span>
    </div>
  );
};

export default StaleDataBanner;
