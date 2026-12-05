import SaleReportsTable from "./SaleReportsTable";
import { useReportedSales } from "../hooks/useReportedSales";

/**
 * SaleReportsPage is the admin review queue for reported sales: one
 * table with id, date/hour, total, status and the per-row action menu
 * (view reason, approve, cancel, delete). Data comes from
 * GET /api/admin/sale-reports.
 */
const SaleReportsPage = () => {
  const { data, isLoading, isFetching, error, refetch } = useReportedSales();

  return (
    <main className="space-y-4">
      <div className="overflow-hidden rounded-md border">
        <SaleReportsTable
          data={data ?? []}
          isLoading={isLoading}
          isFetching={isFetching}
          error={error instanceof Error ? error : null}
          onRetry={() => void refetch()}
        />
      </div>
    </main>
  );
};

export default SaleReportsPage;
