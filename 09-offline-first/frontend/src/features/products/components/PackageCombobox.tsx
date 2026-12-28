import {
  Combobox,
  ComboboxContent,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
} from "@/components/ui/combobox";
import { getIngredientByLike } from "@/features/ingredients";
import { getRecipeByLike } from "@/features/recipes/api/recipes.api";
import { CURRENCY_FORMATTERS } from "@/config";
import { useEffect, useRef, useState } from "react";
import type { PackageOption } from "../types/products.types";

const priceFormatter = CURRENCY_FORMATTERS.USD;

/**
 * Unified picker for a bundle line: as the user types, it searches recipes
 * (GET /api/recipes?like=) and ingredients (GET /api/ingredients?like=)
 * in parallel and shows the merged results, each tagged with its type.
 * Selecting one calls onSelect with a PackageOption the form turns into a
 * bundle line.
 *
 * This mirrors the registry NameRow pattern (server-side ?like= search) but
 * across two catalogs at once, since a product can mix plates and sellable
 * units (a soda: bought by quantity, sold by the unit).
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

  // Server-side search. Three deliberate rules, learned the hard way:
  //
  // 1. The lookups are debounced: a burst of keystrokes becomes one round of
  //    requests (recipes + inventory).
  // 2. Only the timer is cancelled on the next keystroke, never the response:
  //    discarding an in-flight answer is what made the dropdown go blank on
  //    the second letter (the fetch had not landed yet). A result for the
  //    previous query that arrives late is still better than an empty list:
  //    it is replaced the moment the newer answer lands.
  // 3. A response is skipped only when a NEWER response already landed
  //    (out-of-order network), so a slow answer cannot overwrite a fresh one.
  //
  // The combobox itself does not re-filter client-side (filter={null}): the
  // server already filtered by name, and Base UI's default filter matches
  // against the whole JSON of the object, which both hides real matches and
  // keeps non-matches (key names like "pricePerUnit" contain "rice").
  const seqRef = useRef(0);
  const lastAppliedRef = useRef(0);

  useEffect(() => {
    if (query.trim() === "") {
      setItems([]);
      lastAppliedRef.current = 0;
      return;
    }

    const seq = ++seqRef.current;
    const term = query.trim();

    const timer = setTimeout(() => {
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
            return null;
          }),
        getIngredientByLike(term)
          .then((rows) =>
            rows.map<PackageOption>((i) => ({
              type: "ingredient",
              id: i.id,
              name: i.name,
              price: i.unitCost,
              // The ingredient's own unit: the default (and the type filter)
              // of the line's unit selector.
              unitId: i.unitId,
              unitType: i.unit.unitType,
            })),
          )
          .catch((err) => {
            onErrorRef.current?.(err);
            return null;
          }),
      ]).then(([recipes, ingredients]) => {
        if (seq < lastAppliedRef.current) return; // a newer answer already landed
        lastAppliedRef.current = seq;
        // A failed side reported its error above; the other side's results
        // still show so a transient failure cannot blank the dropdown.
        setItems([...(recipes ?? []), ...(ingredients ?? [])]);
      });
    }, 250);

    return () => {
      clearTimeout(timer);
    };
  }, [query]);

  const pick = (option: PackageOption) => {
    onSelect(option);
    setQuery("");
    setItems([]);
  };

  return (
    <Combobox items={items} filter={null}>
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
                    {item.type === "recipe" ? "Plate" : "Unit"}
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
