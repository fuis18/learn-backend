import { useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { EMPTY_REGISTRY_ROW } from "../types/constants.ts";
import { submitRegistrySale } from "../service/registry.service";
import type { RegistryFocus } from "./useRegistryFocus";
import type { Registry } from "../types/registry.types";

interface Params {
  data: Registry[];
  total: number;
  setData: React.Dispatch<React.SetStateAction<Registry[]>>;
  focus: RegistryFocus;
  /** Called with the failure so the page can show it in an AlertDialog. */
  onError: (error: unknown, fallback: string) => void;
}

export const useSubmitRegistry = ({
  data,
  total,
  setData,
  focus,
  onError,
}: Params) => {
  const queryClient = useQueryClient();
  const [successOpen, setSuccessOpen] = useState(false);
  const [lastTotal, setLastTotal] = useState(0);
  const [lastDate, setLastDate] = useState<Date | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);
  // Guards against a double click firing two sales before React re-renders.
  const submittingRef = useRef(false);
  // Bumped on every Send attempt: the Quantity cells reveal their red
  // border for the rows that fail validation, each one with its message.
  const [submitTick, setSubmitTick] = useState(0);

  const submit = async () => {
    if (submittingRef.current) return;

    submittingRef.current = true;
    setIsSubmitting(true);
    setSubmitTick((tick) => tick + 1);

    try {
      const result = await submitRegistrySale(data, total);

      if (!result.success) {
        // A registry with no sellable line has no message of its own: the
        // fallback tells the user why nothing went out.
        onError(
          null,
          result.message ?? "Add at least one valid product before sending.",
        );
        return;
      }

      // The backend subtracted the sold units from products.stock: refresh the
      // cached products so the Products page shows the updated stock.
      void queryClient.invalidateQueries({ queryKey: ["products"] });

      setLastTotal(total);
      setLastDate(new Date());
      setSuccessOpen(true);
      setData([EMPTY_REGISTRY_ROW]);
    } catch (err) {
      // The rows stay untouched so nothing typed is lost.
      onError(err, "The sale could not be sent.");
    } finally {
      submittingRef.current = false;
      setIsSubmitting(false);
    }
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
    isSubmitting,
    submitTick,
  };
};
