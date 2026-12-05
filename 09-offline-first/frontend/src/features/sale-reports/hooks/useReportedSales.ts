import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  approveSaleReport,
  cancelSaleReport,
  deleteSale,
  listReportedSales,
} from "../api/sale-reports.api";

// Centralised query key for the review queue so every mutation can
// invalidate exactly this data (and the main sales list, which shares
// reported ids and totals with it).
export const SALE_REPORTS_KEY = ["sale-reports"] as const;

/**
 * The admin review queue: every reported sale with its reason and
 * status, newest report first.
 */
export function useReportedSales() {
  return useQuery({
    queryKey: SALE_REPORTS_KEY,
    queryFn: listReportedSales,
    staleTime: 30_000,
  });
}

/**
 * Approving only changes the queue; cancelling un-flags the sale, so the
 * main sales list (reportedIds + total) must refresh too.
 */
export function useApproveSaleReport() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: approveSaleReport,
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: SALE_REPORTS_KEY }),
  });
}

/** Cancelling un-flags the sale: the queue and the main list change. */
export function useCancelSaleReport() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: cancelSaleReport,
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: SALE_REPORTS_KEY });
      void queryClient.invalidateQueries({ queryKey: ["sales"] });
    },
  });
}

/** Deleting removes the sale everywhere: the queue and the main list. */
export function useDeleteSale() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: deleteSale,
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: SALE_REPORTS_KEY });
      void queryClient.invalidateQueries({ queryKey: ["sales"] });
    },
  });
}
