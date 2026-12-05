import { useQuery } from "@tanstack/react-query";
import { listUnits } from "../api/units.api";
import type { Unit } from "../types/units.types";

const EMPTY_UNITS: Unit[] = [];

const useUnits = () => {
  const { data, isLoading, error } = useQuery({
    queryKey: ["units"],
    queryFn: listUnits,
  });

  return {
    units: data ?? EMPTY_UNITS,
    isLoading,
    error,
  };
};

export default useUnits;
