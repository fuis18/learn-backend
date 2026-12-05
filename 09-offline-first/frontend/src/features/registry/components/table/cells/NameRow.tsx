import {
  Combobox,
  ComboboxContent,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
} from "@/components/ui/combobox";
import {
  getProductByLike,
  getProductByName,
} from "@/features/products/api/products.api";
import type { Product } from "@/features/products/types/products.types";
import type { Registry } from "@/features/registry/types/registry.types";
import { FOCUS_CONFIG } from "@/features/registry/config/focus.config";
import type { CellContext } from "@tanstack/react-table";
import { CURRENCY_FORMATTERS } from "@/config";
import { useEffect, useRef, useState } from "react";
import useFocusableCell from "../hooks/useFocusableCell";
import type { DataTableFeatures } from "../registry-features";

const priceFormatter = CURRENCY_FORMATTERS.USD;

export default function NameCell({
  row,
  table,
  getValue,
}: CellContext<DataTableFeatures, Registry, string>) {
  const meta = table.options.meta;
  const value = getValue() ?? "";
  const [items, setItems] = useState<Product[]>([]);

  // Keep the latest reporter without re-running the lookup effect when the
  // page re-renders (meta is recreated with every render).
  const reportErrorRef = useRef(meta?.reportError);
  reportErrorRef.current = meta?.reportError;

  const ref = useFocusableCell({
    rowIndex: row.index,
    column: FOCUS_CONFIG.columns.NAME,
    focus: meta?.focus?.focus ?? null,
  });

  const seqRef = useRef(0);
  const lastAppliedRef = useRef(0);

  useEffect(() => {
    if (value === "") {
      setItems([]);
      lastAppliedRef.current = 0;
      return;
    }

    const seq = ++seqRef.current;
    const timer = setTimeout(() => {
      getProductByLike(value)
        .then((next) => {
          if (seq >= lastAppliedRef.current) {
            lastAppliedRef.current = seq;
            setItems(next);
          }
        })
        .catch((err) => {
          if (seq >= lastAppliedRef.current) reportErrorRef.current?.(err);
        });
    }, 250);

    return () => {
      clearTimeout(timer);
    };
  }, [value]);

  const confirmProduct = (item: Product, createRow = true) => {
    meta?.upsertProduct?.(row.index, item, createRow);
  };

  return (
    <Combobox items={items} filter={null}>
      <ComboboxInput
        ref={ref}
        value={value}
        onChange={(e) => {
          meta?.updateCell?.(row.index, "name", e.target.value);
        }}
        onKeyDown={async (e) => {
          if (e.key !== "Enter") return;
          e.preventDefault();

          if (value === "") {
            const hasValidRows = table
              .getRowModel()
              .rows.some(
                (r) => r.original.product_id !== null && r.index !== row.index,
              );

            if (hasValidRows) {
              meta?.submit?.();
            }
            return;
          }

          if (items.length > 0) return;

          try {
            const product = await getProductByName(value);
            if (!product) return;
            confirmProduct(product);
          } catch (err) {
            meta?.reportError?.(err);
          }
        }}
      />
      <ComboboxContent>
        <ComboboxList>
          {(item) => (
            <ComboboxItem
              key={item.id}
              value={item.name}
              onClick={() => confirmProduct(item)}
            >
              <div className="flex justify-between w-full">
                <span>{item.name}</span>
                <span className="text-muted-foreground">
                  {priceFormatter.format(item.price)}
                </span>
              </div>
            </ComboboxItem>
          )}
        </ComboboxList>
      </ComboboxContent>
    </Combobox>
  );
}
