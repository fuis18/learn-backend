import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { queryError } from "@/lib/queries";
import {
  createSupplier,
  deleteSupplier,
  getSupplier,
  listSuppliers,
  updateSupplier,
} from "../api/suppliers.api";
import { SUPPLIERS_KEY } from "./keys";
import type { Supplier, SupplierInput } from "../types/suppliers.types";

export function useSuppliers() {
  const { data, isLoading, isFetching, error, refetch } = useQuery({
    queryKey: SUPPLIERS_KEY,
    queryFn: listSuppliers,
    staleTime: 30_000,
  });

  return {
    data,
    isLoading,
    isFetching,
    // A failed refetch keeps `data`: show the rows, not "Couldn't load".
    error: queryError(data, error),
    refetch,
  };
}

/** One supplier with its inventory item count (used by the details view).
 * `enabled` defers the fetch until the dialog opens. */
export function useSupplier(id: number, enabled = true) {
  return useQuery({
    queryKey: [...SUPPLIERS_KEY, id] as const,
    queryFn: () => getSupplier(id),
    staleTime: 30_000,
    enabled,
  });
}

export function useCreateSupplier() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: SupplierInput) => createSupplier(input),
    onSuccess: (created) => {
      queryClient.setQueryData<Supplier[]>(SUPPLIERS_KEY, (prev) =>
        prev ? [...prev, created] : [created],
      );
    },
  });
}

/** Full edit; the list and the detail entry are refreshed together. The
 * inventory rows are invalidated too because they embed the supplier name. */
export function useUpdateSupplier() {
  return useMutation({
    mutationFn: ({ id, input }: { id: number; input: SupplierInput }) =>
      updateSupplier(id, input),
  });
}

/** Delete; linked inventory rows lose the link on the server. */
export function useDeleteSupplier() {
  return useMutation({
    mutationFn: (id: number) => deleteSupplier(id),
  });
}
