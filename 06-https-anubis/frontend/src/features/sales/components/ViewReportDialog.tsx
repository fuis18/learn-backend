import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import DetailsDialog, { useDetailsDialog } from "@/components/DetailsDialog";
import AlertDialog from "@/components/AlertDialog";
import type { SaleReport } from "@/features/sales/types/sales.types";
import { ApiError } from "@/lib/api";
import {
  getSaleReport,
  cancelSaleReport,
  deleteSale,
} from "@/features/sales/api/sales.api";

interface ViewReportDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  saleId: number | null;
  onSalesUpdated?: () => Promise<void> | void;
  /** Closes the parent dialog (sale details) after a successful action. */
  onCloseParent?: () => void;
}

const ViewReportDialog = ({
  open,
  onOpenChange,
  saleId,
  onSalesUpdated,
  onCloseParent,
}: ViewReportDialogProps) => (
  <DetailsDialog
    open={open}
    onOpenChange={onOpenChange}
    title="Sale Report"
    className="max-w-sm"
    alertActionLabel="Close"
  >
    <ReportContent
      saleId={saleId}
      onSalesUpdated={onSalesUpdated}
      onCloseParent={onCloseParent}
    />
  </DetailsDialog>
);

interface ReportContentProps {
  saleId: number | null;
  onSalesUpdated?: () => Promise<void> | void;
  onCloseParent?: () => void;
}

const ReportContent = ({
  saleId,
  onSalesUpdated,
  onCloseParent,
}: ReportContentProps) => {
  const { close, show } = useDetailsDialog();
  const [report, setReport] = useState<SaleReport | null>(null);
  const [loading, setLoading] = useState(true);
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false);
  const [actionLoading, setActionLoading] = useState<
    "cancelReport" | "deleteSale" | null
  >(null);

  useEffect(() => {
    if (saleId === null) {
      setReport(null);
      setLoading(false);
      return;
    }

    let cancelled = false;
    setLoading(true);
    getSaleReport(saleId)
      .then((r) => {
        if (!cancelled) setReport(r);
      })
      .catch((err: unknown) => {
        // 404 (sale without report) means "no report", not an error.
        if (err instanceof ApiError && err.status === 404) {
          if (!cancelled) setReport(null);
          return;
        }
        console.error("Error loading sale report:", err);
        if (!cancelled) setReport(null);
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });

    return () => {
      cancelled = true;
    };
  }, [saleId]);

  const handleCancelReport = async () => {
    if (saleId === null) return;
    setActionLoading("cancelReport");
    try {
      await cancelSaleReport(saleId);
      show({
        variant: "success",
        title: "Report cancelled",
        description: "The sale report was cancelled.",
      });
      close();
      onCloseParent?.();
      await onSalesUpdated?.();
    } catch (err) {
      show({
        variant: "error",
        title: "Error cancelling report",
        description:
          err instanceof ApiError
            ? err.message
            : "Could not cancel the report.",
      });
    } finally {
      setActionLoading(null);
    }
  };

  const handleDeleteSale = async () => {
    if (saleId === null) return;
    setActionLoading("deleteSale");
    try {
      await deleteSale(saleId);
      setConfirmDeleteOpen(false);
      show({
        variant: "success",
        title: "Sale deleted",
        description: "The sale and its reports were deleted.",
      });
      close();
      onCloseParent?.();
      await onSalesUpdated?.();
    } catch (err) {
      // Closes the confirm dialog so the error alert stays visible.
      setConfirmDeleteOpen(false);
      show({
        variant: "error",
        title: "Error deleting sale",
        description:
          err instanceof ApiError ? err.message : "Could not delete the sale.",
      });
    } finally {
      setActionLoading(null);
    }
  };

  return (
    <>
      {loading ? (
        <p className="text-muted-foreground">Loading...</p>
      ) : !report ? (
        <p className="text-muted-foreground">No report available.</p>
      ) : (
        <div className="space-y-4">
          <p>
            <span className="font-semibold">Reason: </span>
            {report.reason}
          </p>
          <p>
            <span className="font-semibold">Time: </span>
            {new Date(report.reported_at + "Z").toLocaleString("en-US", {
              timeZone: "America/Lima",
              dateStyle: "short",
              timeStyle: "short",
            })}
          </p>
          <div className="flex gap-2 pt-2 border-t">
            <Button
              variant="outline"
              onClick={handleCancelReport}
              disabled={actionLoading !== null}
            >
              Cancel report
            </Button>
            <Button
              variant="destructive"
              onClick={() => setConfirmDeleteOpen(true)}
              disabled={actionLoading !== null}
            >
              Delete sale
            </Button>
          </div>
        </div>
      )}

      <AlertDialog
        open={confirmDeleteOpen}
        onOpenChange={(next) => {
          if (actionLoading === "deleteSale") return;
          setConfirmDeleteOpen(next);
        }}
        variant="error"
        title="Confirm deletion"
        description="Delete this sale? This action cannot be undone."
        confirmLabel="Yes, delete"
        cancelLabel="Cancel"
        loading={actionLoading === "deleteSale"}
        onConfirm={handleDeleteSale}
      />
    </>
  );
};

export default ViewReportDialog;
