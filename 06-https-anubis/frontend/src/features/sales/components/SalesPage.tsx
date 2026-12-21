import SalesOptions from "@/features/sales/components/SalesOptions";
import { useSales } from "../hooks/useSales";
import SalesTable from "@/features/sales/components/SalesTable";
import SaleDialog from "@/features/sales/components/SaleDialog";
import ReportSaleDialog from "@/features/sales/components/ReportSaleDialog";
import PagTable from "@/components/PaginationTable";
import { CURRENCY_FORMATTERS } from "@/config";

export const SalesPage = () => {
  const {
    sales,
    page,
    setPage,
    totalPages,
    totalAmount,
    isLoading,
    isFetching,
    error,
    detailLoading,
    detailError,
    dialogOpen,
    closeDialog,
    openSaleDetail,
    selectedSaleId,
    selectedSaleItems,
    selectedDate,
    setSelectedDate,
    reportedSaleIds,
    reportDialogOpen,
    openReportDialog,
    closeReportDialog,
    submitReport,
    refreshSales,
    refetch,
  } = useSales();

  return (
    <main className="px-1 gap-1 flex flex-col">
      <SalesOptions
        setPage={setPage}
        selectedDate={selectedDate}
        setSelectedDate={setSelectedDate}
      />

      <SalesTable
        data={sales}
        isLoading={isLoading}
        isFetching={isFetching}
        error={error}
        onRetry={() => void refetch()}
        onRowClick={openSaleDetail}
        onReport={openReportDialog}
        reportedSaleIds={reportedSaleIds}
      />

      <div className="flex justify-end items-center">
        <span className="mr-4 font-bold">
          Total: {CURRENCY_FORMATTERS.USD.format(totalAmount)}
        </span>
      </div>

      <SaleDialog
        open={dialogOpen}
        onOpenChange={closeDialog}
        saleItems={selectedSaleItems}
        saleId={selectedSaleId}
        isLoading={detailLoading}
        error={detailError}
        onRetry={() => {
          if (selectedSaleId !== null) {
            void openSaleDetail(selectedSaleId);
          }
        }}
        isReported={
          selectedSaleId !== null && reportedSaleIds.has(selectedSaleId)
        }
        onSalesUpdated={refreshSales}
      />

      <ReportSaleDialog
        open={reportDialogOpen}
        onOpenChange={closeReportDialog}
        onSubmit={submitReport}
      />

      <PagTable page={page} setPage={setPage} totalPages={totalPages} />
    </main>
  );
};
