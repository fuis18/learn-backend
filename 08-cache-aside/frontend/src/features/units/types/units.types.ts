export type UnitType = "MASA" | "VOLUMEN" | "UNIDADES" | "OTRO";

export interface Unit {
  id: number;
  name: string;
  abbreviation: string;
  baseMultiplier: number;
  unitType: UnitType;
}
