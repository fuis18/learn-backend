import { apiFetch } from "@/lib/api";
import type { Unit } from "../types/units.types";

const RESOURCE = "/units";

// GET /api/units
export const listUnits = () => apiFetch<Unit[]>(RESOURCE);
