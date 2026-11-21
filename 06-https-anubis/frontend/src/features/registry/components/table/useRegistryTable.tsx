import { useTable, type RowSelectionState } from "@tanstack/react-table";
import { useEffect, useRef, useState } from "react";
import { registryColumns } from "./registry-columns";
import type { RegistryTableProps } from "@/features/registry/types/registry.types";
import { features } from "./registry-features";

const useRegistryTable = ({
  data,
  meta,
  onSelectionChange,
}: RegistryTableProps) => {
  const [rowSelection, setRowSelection] = useState<RowSelectionState>({});

  const onSelectionChangeRef = useRef(onSelectionChange);
  useEffect(() => {
    onSelectionChangeRef.current = onSelectionChange;
  }, [onSelectionChange]);

  const table = useTable({
    features,
    data,
    columns: registryColumns,
    meta,
    state: { rowSelection },
    onRowSelectionChange: setRowSelection,
    getRowId: (row) => String(row.id),
    enableRowSelection: (row) => row.original.id !== data.length - 1,
  });

  useEffect(() => {
    setRowSelection((prev) => (Object.keys(prev).length ? {} : prev));
  }, [data]);

  useEffect(() => {
    const selected = data.filter((row) => rowSelection[String(row.id)]);
    onSelectionChangeRef.current?.(selected);
  }, [rowSelection, data]);

  return table;
};

export default useRegistryTable;
