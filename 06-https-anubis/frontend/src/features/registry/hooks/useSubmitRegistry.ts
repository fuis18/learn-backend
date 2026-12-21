import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useAlert } from "@/hooks/useAlert";
import { EMPTY_REGISTRY_ROW } from "../types/constants.ts";
import { submitRegistrySale } from "../service/registry.service";
import type { RegistryFocus } from "./useRegistryFocus";
import type { Registry } from "../types/registry.types";

interface Params {
  data: Registry[];
  total: number;
  setData: React.Dispatch<React.SetStateAction<Registry[]>>;
  focus: RegistryFocus;
}

export const useSubmitRegistry = ({ data, total, setData, focus }: Params) => {
  const queryClient = useQueryClient();
  const { alert, show, hide } = useAlert();
  const [successOpen, setSuccessOpen] = useState(false);
  const [lastTotal, setLastTotal] = useState(0);
  const [lastDate, setLastDate] = useState<Date | null>(null);
  // Bumped on every Send attempt: the Quantity cells reveal their red
  // border for the rows that fail validation, each one with its message.
  const [submitTick, setSubmitTick] = useState(0);

  const submit = async () => {
    setSubmitTick((tick) => tick + 1);
    const result = await submitRegistrySale(data, total);

    if (!result.success) {
      if (result.message) {
        show({
          variant: "error",
          title: "Sale rejected",
          description: result.message,
        });
      }
      return;
    }

    // The backend subtracted the sold units from products.stock: refresh the
    // cached products so the Products page shows the updated stock.
    void queryClient.invalidateQueries({ queryKey: ["products"] });

    setLastTotal(total);
    setLastDate(new Date());
    setSuccessOpen(true);
    setData([EMPTY_REGISTRY_ROW]);
  };

  const closeSuccess = () => {
    setSuccessOpen(false);
    focus.focusFirstRow();
  };

  return {
    submit,
    successOpen,
    lastTotal,
    lastDate,
    closeSuccess,
    submitTick,
    errorAlert: alert,
    closeError: hide,
  };
};
