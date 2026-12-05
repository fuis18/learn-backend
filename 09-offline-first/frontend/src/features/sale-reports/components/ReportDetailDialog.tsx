import DetailsDialog from "@/components/DetailsDialog";
import { ReportStatusPill } from "./ReportStatusPill";
import type { SaleReportItem } from "../types/sale-reports.types";

interface ReportDetailDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The row to inspect; null while the dialog is closed. */
  report: SaleReportItem | null;
}

/** Read-only view of a report: reason, when it was reported and its
 * review status. Approve / cancel / delete live in the row's action
 * menu, not here. */
const ReportDetailDialog = ({
  open,
  onOpenChange,
  report,
}: ReportDetailDialogProps) => (
  <DetailsDialog
    open={open}
    onOpenChange={onOpenChange}
    title="Sale report"
    className="max-w-sm"
    alertActionLabel="Close"
  >
    {report && (
      <div className="space-y-4">
        <p>
          <span className="font-semibold">Reason: </span>
          {report.reason}
        </p>
        <p>
          <span className="font-semibold">Reported: </span>
          {new Date(report.reportedAt + "Z").toLocaleString("en-US", {
            timeZone: "America/Lima",
            dateStyle: "short",
            timeStyle: "short",
          })}
        </p>
        <p className="flex items-center gap-2">
          <span className="font-semibold">Status: </span>
          <ReportStatusPill status={report.status} />
        </p>
      </div>
    )}
  </DetailsDialog>
);

export default ReportDetailDialog;
