import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  createPresentation,
  deletePresentation,
  listPresentations,
  updatePresentation,
} from "../api/presentations.api";
import { PRESENTATIONS_KEY } from "./keys";
import type {
  CreatePresentation,
  Presentation,
} from "../types/presentations.types";

export function usePresentations() {
  return useQuery({
    queryKey: PRESENTATIONS_KEY,
    queryFn: listPresentations,
    staleTime: 30_000,
  });
}

/** Create; the list gets the new row appended and the catalogs whose
 * prices are derived from presentations are refreshed — the backend
 * recalculates the recipes in the same transaction. */
export function useCreatePresentation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: CreatePresentation) => createPresentation(input),
    onSuccess: async (created) => {
      queryClient.setQueryData<Presentation[]>(PRESENTATIONS_KEY, (prev) =>
        prev ? [...prev, created] : [created],
      );
      await queryClient.invalidateQueries({ queryKey: ["recipes"] });
      await queryClient.invalidateQueries({ queryKey: ["products"] });
      await queryClient.invalidateQueries({ queryKey: ["ingredients"] });
    },
  });
}

/** Full edit; the list is refreshed together with the recipes and
 * products, whose prices are derived from the presentations. */
export function useUpdatePresentation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({
      id,
      input,
    }: {
      id: number;
      input: Partial<CreatePresentation>;
    }) => updatePresentation(id, input),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: PRESENTATIONS_KEY });
      // The backend recalculated the recipes in the same transaction and
      // the products read those totals: both catalogs are stale now.
      await queryClient.invalidateQueries({ queryKey: ["recipes"] });
      await queryClient.invalidateQueries({ queryKey: ["products"] });
      await queryClient.invalidateQueries({ queryKey: ["ingredients"] });
    },
  });
}

/** Delete; same invalidations as the update. */
export function useDeletePresentation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => deletePresentation(id),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: PRESENTATIONS_KEY });
      await queryClient.invalidateQueries({ queryKey: ["recipes"] });
      await queryClient.invalidateQueries({ queryKey: ["products"] });
      await queryClient.invalidateQueries({ queryKey: ["ingredients"] });
    },
  });
}
