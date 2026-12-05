export type UnitType = "MASA" | "VOLUMEN" | "UNIDADES" | "OTRO";

export interface Unit {
  id: number;
  name: string;
  abbreviation: string;
  baseMultiplier: number;
  unitType: UnitType;
  /** Primary units (g, ml, u...) are the base unit of their type; they are
   * the only units an ingredient can be defined in. */
  isPrimary: boolean;
}
