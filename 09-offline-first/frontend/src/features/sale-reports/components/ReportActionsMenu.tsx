import { useState } from "react";
import { Check, Eye, MoreVertical, Trash2, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import AlertDialog from "@/components/AlertDialog";
import { useAlert } from "@/hooks/useAlert";
import { getErrorMessage } from "@/lib/errors";
import {
  useApproveSaleReport,
  useCancelSaleReport,
  useDeleteSale,
} from "../hooks/useReportedSales";
import ReportDetailDialog from "./ReportDetailDialog";
import type { SaleReportItem } from "../types/sale-reports.types";

interface ReportActionsMenuProps {
  report: SaleReportItem;
}

const menuItemClass =
  "flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-left text-sm hover:bg-muted disabled:opacity-50";

/**
 * Per-row action menu of the review queue: view the reason, approve the
 * report, cancel it (un-flagging the sale) or delete the sale. The two
 * destructive actions ask for confirmation first; every outcome surfaces
 * as an alert.
 */
export const ReportActionsMenu = ({ report }: ReportActionsMenuProps) => {
  const [menuOpen, setMenuOpen] = useState(false);
  const [detailOpen, setDetailOpen] = useState(false);
  const [cancelOpen, setCancelOpen] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);

  const approve = useApproveSaleReport();
  const cancel = useCancelSaleReport();
  const remove = useDeleteSale();
  const { alert, show, hide } = useAlert();

  const approveReport = () => {
    approve.mutate(report.saleId, {
      onSuccess: () =>
        show({
          variant: "success",
          title: "Report approved",
          description: "The report was marked as approved.",
        }),
      onError: (error) =>
        show({
          variant: "error",
          title: "Error approving report",
          description: getErrorMessage(error, "Could not approve the report."),
        }),
    });
  };

  const handleCancel = () => {
    cancel.mutate(report.saleId, {
      onSuccess: () => {
        setCancelOpen(false);
        show({
          variant: "success",
          title: "Report cancelled",
          description: "The sale is no longer reported.",
        });
      },
      onError: (error) => {
        setCancelOpen(false);
        show({
          variant: "error",
          title: "Error cancelling report",
          description: getErrorMessage(error, "Could not cancel the report."),
        });
      },
    });
  };

  const handleDelete = () => {
    remove.mutate(report.saleId, {
      onSuccess: () => {
        setDeleteOpen(false);
        show({
          variant: "success",
          title: "Sale deleted",
          description: "The sale and its report were deleted.",
        });
      },
      onError: (error) => {
        setDeleteOpen(false);
        show({
          variant: "error",
          title: "Error deleting sale",
          description: getErrorMessage(error, "Could not delete the sale."),
        });
      },
    });
  };

  return (
    <>
      <Popover open={menuOpen} onOpenChange={setMenuOpen}>
        <PopoverTrigger
          render={
            <Button
              variant="ghost"
              size="sm"
              className="h-min"
              aria-label="Report actions"
            />
          }
        >
          <MoreVertical className="h-4 w-4" />
        </PopoverTrigger>
        <PopoverContent align="end" className="w-48 p-1">
          <button
            type="button"
            className={menuItemClass}
            onClick={() => {
              setMenuOpen(false);
              setDetailOpen(true);
            }}
          >
            <Eye className="h-4 w-4" />
            View reason
          </button>

          <button
            type="button"
            className={menuItemClass}
            onClick={approveReport}
            disabled={report.status === "approved" || approve.isPending}
          >
            <Check className="h-4 w-4" />
            Approve report
          </button>

          <button
            type="button"
            className={`${menuItemClass} text-destructive hover:text-destructive/80`}
            onClick={() => {
              setMenuOpen(false);
              setCancelOpen(true);
            }}
            disabled={cancel.isPending}
          >
            <X className="h-4 w-4" />
            Cancel report
          </button>

          <button
            type="button"
            className={`${menuItemClass} text-destructive hover:text-destructive/80`}
            onClick={() => {
              setMenuOpen(false);
              setDeleteOpen(true);
            }}
            disabled={remove.isPending}
          >
            <Trash2 className="h-4 w-4" />
            Delete sale
          </button>
        </PopoverContent>
      </Popover>

      <ReportDetailDialog
        open={detailOpen}
        onOpenChange={setDetailOpen}
        report={detailOpen ? report : null}
      />

      <AlertDialog
        open={cancelOpen}
        onOpenChange={(next) => {
          if (!cancel.isPending) setCancelOpen(next);
        }}
        variant="error"
        title="Cancel report"
        description={`Sale #${report.saleId} will no longer be reported and will count towards the totals again.`}
        confirmLabel="Cancel report"
        loading={cancel.isPending}
        onConfirm={handleCancel}
      />

      <AlertDialog
        open={deleteOpen}
        onOpenChange={(next) => {
          if (!remove.isPending) setDeleteOpen(next);
        }}
        variant="error"
        title="Delete sale"
        description={`Sale #${report.saleId} and its report will be permanently deleted.`}
        confirmLabel="Yes, delete"
        cancelLabel="Cancel"
        loading={remove.isPending}
        onConfirm={handleDelete}
      />

      <AlertDialog
        open={alert.open}
        onOpenChange={(next) => {
          if (!next) hide();
        }}
        variant={alert.variant}
        title={alert.title}
        description={alert.description}
      />
    </>
  );
};
