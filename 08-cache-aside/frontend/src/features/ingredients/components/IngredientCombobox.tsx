import {
  Combobox,
  ComboboxContent,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
} from "@/components/ui/combobox";
import {
  getIngredientByLike,
  getIngredientByName,
} from "../api/ingredients.api";
import type { Ingredient } from "../types/ingredients.types";
import { useEffect, useRef, useState } from "react";

/**
 * Form-friendly ingredient picker built on the same lookup pattern as the
 * registry's NameRow: the user types a name, the dropdown shows live matches
 * fetched from GET /api/ingredients?like=, and pressing Enter on an empty
 * dropdown falls back to an exact match via GET /api/ingredients?name=.
 *
 * Unlike NameRow, the form field is the ingredient id (a number), not the
 * name text. The input shows the selected ingredient's name when the user is
 * not actively searching, and switches to the search query while typing.
 */
export interface IngredientComboboxProps {
  /** Selected ingredient id. 0 means "no selection". */
  value: number;
  /** Name to display when an ingredient is selected and the user is not typing. */
  selectedName?: string;
  disabled?: boolean;
  placeholder?: string;
  ariaLabel?: string;
  ariaInvalid?: boolean;
  /** Fired when the user picks an ingredient (from the list or an exact Enter match). */
  onChange: (ingredient: Ingredient) => void;
  /** Fired when a lookup request fails. */
  onError?: (err: unknown) => void;
}

const IngredientCombobox = ({
  value,
  selectedName,
  disabled = false,
  placeholder = "Search an ingredient",
  ariaLabel,
  ariaInvalid = false,
  onChange,
  onError,
}: IngredientComboboxProps) => {
  const [items, setItems] = useState<Ingredient[]>([]);
  const [query, setQuery] = useState("");

  // Keep the latest error handler without re-running the lookup effect on
  // every render (the parent recreates the callback each time).
  const onErrorRef = useRef(onError);
  onErrorRef.current = onError;

  const displayName = value > 0 ? (selectedName ?? "") : "";
  const displayValue = query !== "" ? query : displayName;

  useEffect(() => {
    if (query === "") {
      setItems([]);
      return;
    }

    let cancelled = false;
    getIngredientByLike(query)
      .then((next) => {
        if (!cancelled) setItems(next);
      })
      .catch((err) => {
        if (cancelled) return;
        setItems([]);
        onErrorRef.current?.(err);
      });

    return () => {
      cancelled = true;
    };
  }, [query]);

  const confirmIngredient = (item: Ingredient) => {
    onChange(item);
    setQuery("");
    setItems([]);
  };

  return (
    <Combobox items={items}>
      <ComboboxInput
        value={displayValue}
        disabled={disabled}
        aria-label={ariaLabel}
        aria-invalid={ariaInvalid}
        placeholder={value > 0 ? undefined : placeholder}
        onFocus={(e) => e.currentTarget.select()}
        onBlur={() => setQuery("")}
        onChange={(e) => setQuery(e.target.value)}
        onKeyDown={async (e) => {
          if (e.key !== "Enter") return;
          e.preventDefault();

          if (query === "") return;
          // While suggestions are visible the user should pick one.
          if (items.length > 0) return;

          try {
            const exact = await getIngredientByName(query);
            if (exact) confirmIngredient(exact);
          } catch (err) {
            onErrorRef.current?.(err);
          }
        }}
      />
      <ComboboxContent>
        <ComboboxList>
          {(item: Ingredient) => (
            <ComboboxItem
              key={item.id}
              value={item.name}
              onClick={() => confirmIngredient(item)}
            >
              <div className="flex justify-between w-full">
                <span>{item.name}</span>
                <span className="text-muted-foreground">
                  {item.unit.abbreviation}
                </span>
              </div>
            </ComboboxItem>
          )}
        </ComboboxList>
      </ComboboxContent>
    </Combobox>
  );
};

export default IngredientCombobox;
