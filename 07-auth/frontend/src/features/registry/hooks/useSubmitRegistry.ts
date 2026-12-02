import { useRef, useState } from "react";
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
  const [successOpen, setSuccessOpen] = useState(false);
  const [lastTotal, setLastTotal] = useState(0);
  const [lastDate, setLastDate] = useState<Date | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);
  // Guards against a double click firing two sales before React re-renders.
  const submittingRef = useRef(false);

  const submit = async () => {
    if (submittingRef.current) return;

    submittingRef.current = true;
    setIsSubmitting(true);

    try {
      const success = await submitRegistrySale(data, total);

      if (!success) {
        onError(null, "Add at least one valid product before sending.");
        return;
      }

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
    focus.focusCell(0, focus.preference);
  };

  return {
    submit,
    successOpen,
    lastTotal,
    lastDate,
    closeSuccess,
    isSubmitting,
  };
};
