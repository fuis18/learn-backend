import { useMutation, useQuery } from "@tanstack/react-query";
import { queryError } from "@/lib/queries";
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
  const { data, isLoading, isFetching, error, refetch } = useQuery({
    queryKey: SALE_REPORTS_KEY,
    queryFn: listReportedSales,
    staleTime: 30_000,
  });

  return {
    data,
    isLoading,
    isFetching,
    // A failed refetch keeps `data`: show the rows, not "Couldn't load".
    error: queryError(data, error),
    refetch,
  };
}

/**
 * Approving only changes the queue; cancelling un-flags the sale, so the
 * main sales list (reportedIds + total) must refresh too.
 */
export function useApproveSaleReport() {
  return useMutation({ mutationFn: approveSaleReport });
}

/** Cancelling un-flags the sale: the queue and the main list change. */
export function useCancelSaleReport() {
  return useMutation({ mutationFn: cancelSaleReport });
}

/** Deleting removes the sale everywhere: the queue and the main list. */
export function useDeleteSale() {
  return useMutation({ mutationFn: deleteSale });
}
