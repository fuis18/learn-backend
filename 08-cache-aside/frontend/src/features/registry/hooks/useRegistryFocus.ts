import { useCallback, useState } from "react";
import {
  createFocusTarget,
  FOCUS_CONFIG,
  type FocusColumn,
  type FocusTarget,
} from "@/features/registry/config/focus.config";
import { useFocusPreferenceStore } from "@/store/focusPreferenceStore";

export interface RegistryFocus {
  focus: FocusTarget | null;
  preference: FocusColumn;
  setPreference: (column: FocusColumn) => void;
  focusCell: (rowIndex: number, column?: FocusColumn) => void;
  focusFirstRow: (column?: FocusColumn) => void;
  clearFocus: () => void;
}

const useRegistryFocus = (): RegistryFocus => {
  const {
    preference,
    setPreference: setStoredPreference,
  } = useFocusPreferenceStore();
  const [focus, setFocus] = useState<FocusTarget | null>(() =>
    createFocusTarget(FOCUS_CONFIG.initialRowIndex, preference),
  );

  const focusCell = useCallback(
    (rowIndex: number, column: FocusColumn = preference) => {
      setFocus((current) =>
        createFocusTarget(rowIndex, column, (current?.requestId ?? 0) + 1),
      );
    },
    [preference],
  );

  const focusFirstRow = useCallback(
    (column: FocusColumn = preference) =>
      focusCell(FOCUS_CONFIG.initialRowIndex, column),
    [focusCell, preference],
  );

  const setPreference = useCallback(
    (column: FocusColumn) => {
      setStoredPreference(column);
      setFocus((current) =>
        current
          ? createFocusTarget(
              current.rowIndex,
              column,
              current.requestId + 1,
            )
          : createFocusTarget(FOCUS_CONFIG.initialRowIndex, column, 1),
      );
    },
    [setStoredPreference],
  );

  const clearFocus = useCallback(() => setFocus(null), []);

  return {
    focus,
    preference,
    setPreference,
    focusCell,
    focusFirstRow,
    clearFocus,
  };
};

export default useRegistryFocus;
