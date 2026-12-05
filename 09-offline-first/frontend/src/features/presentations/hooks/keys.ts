// Centralised query key for the presentations list so cache invalidation
// can reference the same constant without leaking the literal array.
export const PRESENTATIONS_KEY = ["admin", "presentations"] as const;
