// Centralised query key for the suppliers list so cache invalidation can
// reference the same constant without leaking the literal array.
export const SUPPLIERS_KEY = ["admin", "suppliers"] as const;
