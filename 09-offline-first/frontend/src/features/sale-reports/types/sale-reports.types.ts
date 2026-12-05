import { z } from "zod";

/* ---------- Entity (GET /api/admin/sale-reports) ---------- */

/** Review state of a reported sale: pending until an admin approves it. */
export type ReportStatus = "pending" | "approved";

/** One row of the admin review queue: the reported sale, why it was
 * reported and its review status. `date` and `reportedAt` are UTC
 * "YYYY-MM-DDTHH:MM:SS" without a timezone suffix — append "Z" to parse
 * them (same convention as the sales list). */
export interface SaleReportItem {
  saleId: number;
  date: string;
  total: number;
  reason: string;
  status: ReportStatus;
  reportedAt: string;
}

export interface SaleReportsTableProps {
  data: SaleReportItem[];
  isLoading?: boolean;
  isFetching?: boolean;
  error?: Error | null;
  onRetry?: () => void;
}

/* ---------- Validation ---------- */

export const saleReportItemSchema = z.object({
  saleId: z.number().int().positive(),
  date: z.string(),
  total: z.number(),
  reason: z.string(),
  status: z.enum(["pending", "approved"]),
  reportedAt: z.string(),
});

export const reportedSalesSchema = z.array(saleReportItemSchema);
