import {
  FOCUS_CONFIG,
  isFocusColumn,
  type FocusColumn,
} from "@/features/registry/config/focus.config";
import { create } from "zustand";
import { persist } from "zustand/middleware";

export interface FocusPreferenceStore {
  preference: FocusColumn;
  setPreference: (column: FocusColumn) => void;
}

export const useFocusPreferenceStore = create<FocusPreferenceStore>()(
  persist(
    (set) => ({
      preference: FOCUS_CONFIG.defaultColumn,
      setPreference: (preference) => set({ preference }),
    }),
    {
      name: FOCUS_CONFIG.storageKey,
      merge: (persisted, current) => {
        const preference = (
          persisted as Partial<FocusPreferenceStore> | undefined
        )?.preference;

        return {
          ...current,
          preference: isFocusColumn(preference)
            ? preference
            : current.preference,
        };
      },
    },
  ),
);
