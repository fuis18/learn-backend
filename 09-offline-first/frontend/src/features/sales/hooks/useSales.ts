import { useCallback, useMemo, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { queryError } from "@/lib/queries";
import { CONFIG } from "@/config";
import {
  listSales,
  getSaleItems,
  createSaleReport,
} from "../api/sales.api";
import type { SalesDateFilter } from "../api/sales.api";
import type { Sale, SaleItem } from "../types/sales.types";

const EMPTY_SALES: Sale[] = [];
const EMPTY_REPORTED_IDS: number[] = [];

export const useSales = () => {
  const queryClient = useQueryClient();

  const [page, setPage] = useState(1);
  const [selectedDate, setSelectedDate] = useState<
    SalesDateFilter | undefined
  >(undefined);

  const [dialogOpen, setDialogOpen] = useState(false);
  const [selectedSaleId, setSelectedSaleId] = useState<number | null>(null);
  const [selectedSaleItems, setSelectedSaleItems] = useState<SaleItem[] | null>(
    null,
  );
  const [detailLoading, setDetailLoading] = useState(false);
  const [detailError, setDetailError] = useState<Error | null>(null);

  const [reportDialogOpen, setReportDialogOpen] = useState(false);
  const [reportSaleId, setReportSaleId] = useState<number | null>(null);

  // Single request: page + count + total + reportedIds share one filter.
  const { data, isLoading, isFetching, error, refetch } = useQuery({
    queryKey: ["sales", "list", page, selectedDate],
    queryFn: () =>
      listSales(CONFIG.LIMIT, (page - 1) * CONFIG.LIMIT, selectedDate),
  });

  const sales = data?.items ?? EMPTY_SALES;
  const count = data?.count ?? 0;
  const totalAmount = data?.total ?? 0;
  // Memoized so the Set identity is stable across renders (columns useMemo).
  const reportedSaleIds = useMemo(
    () => new Set(data?.reportedIds ?? EMPTY_REPORTED_IDS),
    [data],
  );

  const totalPages = Math.max(1, Math.ceil(count / CONFIG.LIMIT));

  const refreshSales = useCallback(
    () => queryClient.invalidateQueries({ queryKey: ["sales"] }),
    [queryClient],
  );

  const openSaleDetail = useCallback(async (saleId: number) => {
    setSelectedSaleId(saleId);
    setDialogOpen(true);
    setSelectedSaleItems(null);
    setDetailError(null);
    setDetailLoading(true);

    try {
      setSelectedSaleItems(await getSaleItems(saleId));
    } catch (err) {
      // The dialog stays open and shows the failure with a retry action
      // instead of an empty table that looks like a sale without items.
      setSelectedSaleItems(null);
      setDetailError(
        err instanceof Error ? err : new Error("Could not load the sale."),
      );
    } finally {
      setDetailLoading(false);
    }
  }, []);

  const closeDialog = useCallback(() => {
    setDialogOpen(false);
    setSelectedSaleId(null);
    setSelectedSaleItems(null);
    setDetailLoading(false);
    setDetailError(null);
  }, []);

  const openReportDialog = useCallback((saleId: number) => {
    setReportSaleId(saleId);
    setReportDialogOpen(true);
  }, []);

  const closeReportDialog = useCallback(() => setReportDialogOpen(false), []);

  const submitReport = useCallback(
    async (reason: string) => {
      if (reportSaleId === null) return;

      await createSaleReport(reportSaleId, reason);
      setReportDialogOpen(false);
      setReportSaleId(null);
    },
    [reportSaleId],
  );

  return {
    // data
    sales,
    totalPages,
    totalAmount,
    reportedSaleIds,
    isLoading,
    isFetching,
    // A failed refetch keeps `data`: show the rows, not "Couldn't load".
    error: queryError(data, error instanceof Error ? error : null),
    // pagination
    page,
    setPage,
    // date filter
    selectedDate,
    setSelectedDate,
    // sale detail dialog
    dialogOpen,
    closeDialog,
    openSaleDetail,
    selectedSaleId,
    selectedSaleItems,
    detailLoading,
    detailError,
    // report dialog
    reportDialogOpen,
    openReportDialog,
    closeReportDialog,
    submitReport,
    // actions
    refreshSales,
    refetch,
  };
};
