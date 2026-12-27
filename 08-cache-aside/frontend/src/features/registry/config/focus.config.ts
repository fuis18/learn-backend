const FOCUS_COLUMNS = {
  CODE: "code",
  NAME: "name",
  QUANTITY: "quantity",
} as const;

export const FOCUS_CONFIG = {
  columns: FOCUS_COLUMNS,
  defaultColumn: FOCUS_COLUMNS.NAME,
  initialRowIndex: 0,
  storageKey: "focus-preference",
} as const;

export type FocusColumn =
  (typeof FOCUS_CONFIG.columns)[keyof typeof FOCUS_CONFIG.columns];

export interface FocusTarget {
  rowIndex: number;
  column: FocusColumn;
  requestId: number;
}

export const createFocusTarget = (
  rowIndex: number,
  column: FocusColumn = FOCUS_CONFIG.defaultColumn,
  requestId = 0,
): FocusTarget => ({ rowIndex, column, requestId });

export const isFocusColumn = (value: unknown): value is FocusColumn =>
  typeof value === "string" &&
  Object.values(FOCUS_CONFIG.columns).some((column) => column === value);
