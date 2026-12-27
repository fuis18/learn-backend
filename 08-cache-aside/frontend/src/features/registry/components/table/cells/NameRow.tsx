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
import { useEffect, useMemo, useRef, useState } from "react";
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
  // Item currently highlighted in the dropdown (arrow keys / hover).
  const [highlighted, setHighlighted] = useState<Product | null>(null);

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

  // Base UI reads an `items` array on the first entry as a *group* marker
  // (`isGroup` → `Array.isArray(item.items)`). Bundle products carry
  // `items: []`, so handing them over as-is would classify every product as
  // an empty group and swallow the whole dropdown: strip the bundle lines,
  // which this list never shows anyway.
  const comboItems = useMemo(
    () =>
      items.map(({ items: _bundleLines, ...product }) => product as Product),
    [items],
  );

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

  const hasProduct = row.original.product_id != null;
  const carriesProductData =
    row.original.code !== "" ||
    row.original.price > 0 ||
    row.original.stock > 0;
  const nameInvalid = !hasProduct && carriesProductData;

  // The dropdown check reflects the row's actual binding: the selected
  // value is controlled with the bound product's name while the row keeps
  // it, and null once the name is edited (the check disappears) — Base
  // UI keeps its own selection state otherwise. The value matches the
  // `value` prop the items render with (the product name).
  const boundValue = hasProduct ? row.original.name : null;

  const confirmProduct = (item: Product, createRow = true) => {
    meta?.upsertProduct?.(row.index, item, createRow);
  };

  // Tab on a highlighted dropdown item accepts it without creating a new
  // row and moves the focus to the quantity of the row that ends up
  // holding the product.
  const acceptHighlightedWithTab = () => {
    if (!highlighted) return false;

    const rows = table.getRowModel().rows;
    const existing = rows.find(
      (r) => r.index !== row.index && r.original.product_id === highlighted.id,
    );

    confirmProduct(highlighted, false);
    // The quantity lands on the row holding the product after the upsert:
    // the current row (filled in place) or the existing one (bumped +1).
    meta?.focus?.focusCell(
      existing ? existing.index : row.index,
      FOCUS_CONFIG.columns.QUANTITY,
    );

    return true;
  };

  return (
    <Combobox
      items={comboItems}
      filter={null}
      value={boundValue}
      onValueChange={() => {}}
      onItemHighlighted={(item) => {
        setHighlighted((item as Product | null | undefined) ?? null);
      }}
    >
      <ComboboxInput
        ref={ref}
        value={value}
        aria-invalid={nameInvalid || undefined}
        onChange={(e) => {
          const next = e.target.value;

          // Editing the name of a row that already holds a product breaks
          // the exact match with it: deselect right away (the check
          // disappears and the row is left out of the sale) so a stale
          // name can never be submitted, e.g. 'Insufficient stock for ""'.
          if (row.original.product_id != null && next !== value) {
            meta?.updateRow?.(row.index, { product_id: undefined });
          }

          meta?.updateCell?.(row.index, "name", next);
        }}
        onKeyDown={async (e) => {
          if (e.key === "Tab" && !e.shiftKey && acceptHighlightedWithTab()) {
            e.preventDefault();
            return;
          }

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
