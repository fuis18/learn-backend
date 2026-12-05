import {
  Combobox,
  ComboboxContent,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
} from "@/components/ui/combobox";
import { getInventoryByLike } from "@/features/inventory/api/inventory.api";
import { getRecipeByLike } from "@/features/recipes/api/recipes.api";
import { CURRENCY_FORMATTERS } from "@/config";
import { useEffect, useRef, useState } from "react";
import type { PackageOption } from "../types/products.types";

const priceFormatter = CURRENCY_FORMATTERS.USD;

/**
 * Unified picker for a bundle line: as the user types, it searches recipes
 * (GET /api/recipes?like=) and inventory (GET /api/inventory?like=) in
 * parallel and shows the merged results, each tagged with its type. Selecting
 * one calls onSelect with a PackageOption the form turns into a bundle line.
 *
 * This mirrors the registry NameRow pattern (server-side ?like= search) but
 * across two catalogs at once, since a product can mix plates and packs.
 */
export interface PackageComboboxProps {
  disabled?: boolean;
  placeholder?: string;
  ariaLabel?: string;
  ariaInvalid?: boolean;
  onSelect: (option: PackageOption) => void;
  onError?: (err: unknown) => void;
}

const PackageCombobox = ({
  disabled = false,
  placeholder = "Search a recipe or inventory item",
  ariaLabel,
  ariaInvalid = false,
  onSelect,
  onError,
}: PackageComboboxProps) => {
  const [items, setItems] = useState<PackageOption[]>([]);
  const [query, setQuery] = useState("");

  const onErrorRef = useRef(onError);
  onErrorRef.current = onError;

  useEffect(() => {
    if (query.trim() === "") {
      setItems([]);
      return;
    }

    let cancelled = false;
    const term = query.trim();

    Promise.all([
      getRecipeByLike(term)
        .then((recipes) =>
          recipes.map<PackageOption>((r) => ({
            type: "recipe",
            id: r.id,
            name: r.name,
            price: r.totalPrice,
          })),
        )
        .catch((err) => {
          onErrorRef.current?.(err);
          return [] as PackageOption[];
        }),
      getInventoryByLike(term)
        .then((rows) =>
          rows.map<PackageOption>((i) => ({
            type: "inventory",
            id: i.id,
            name: i.name,
            price: i.price,
          })),
        )
        .catch((err) => {
          onErrorRef.current?.(err);
          return [] as PackageOption[];
        }),
    ]).then(([recipes, inventory]) => {
      if (cancelled) return;
      setItems([...recipes, ...inventory]);
    });

    return () => {
      cancelled = true;
    };
  }, [query]);

  const pick = (option: PackageOption) => {
    onSelect(option);
    setQuery("");
    setItems([]);
  };

  return (
    <Combobox items={items}>
      <ComboboxInput
        value={query}
        disabled={disabled}
        aria-label={ariaLabel}
        aria-invalid={ariaInvalid}
        placeholder={placeholder}
        onChange={(e) => setQuery(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Escape") {
            setQuery("");
          }
        }}
      />
      <ComboboxContent>
        <ComboboxList>
          {(item: PackageOption) => (
            <ComboboxItem
              key={`${item.type}-${item.id}`}
              value={item.name}
              onClick={() => pick(item)}
            >
              <div className="flex justify-between w-full">
                <span>
                  <span className="text-xs text-muted-foreground mr-1">
                    {item.type === "recipe" ? "Plate" : "Pack"}
                  </span>
                  {item.name}
                </span>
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
};

export default PackageCombobox;
