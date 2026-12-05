import type { ReportStatus } from "../types/sale-reports.types";

// Status pill: pending is amber, approved is green. The design system has
// no Badge component yet, so it is a styled span.
const statusStyles: Record<ReportStatus, string> = {
  pending:
    "border-amber-500/40 bg-amber-500/10 text-amber-600 dark:text-amber-400",
  approved:
    "border-emerald-500/40 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400",
};

/** Small pill showing the review status of a reported sale. */
export function ReportStatusPill({ status }: { status: ReportStatus }) {
  return (
    <span
      className={`inline-block rounded-full border px-2 py-0.5 text-xs font-medium capitalize ${statusStyles[status]}`}
    >
      {status}
    </span>
  );
}
