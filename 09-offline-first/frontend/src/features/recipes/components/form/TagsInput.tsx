import { useState } from "react";
import { X } from "lucide-react";

interface TagsInputProps {
  id?: string;
  value: string[];
  onChange: (tags: string[]) => void;
  placeholder?: string;
}

const TagsInput = ({
  id,
  value,
  onChange,
  placeholder = "Add a tag and press Enter",
}: TagsInputProps) => {
  const [draft, setDraft] = useState("");

  const addDraft = () => {
    const tag = draft.trim();
    if (!tag) return;

    if (!value.includes(tag)) {
      onChange([...value, tag]);
    }
    setDraft("");
  };

  const removeTag = (tag: string) => {
    onChange(value.filter((current) => current !== tag));
  };

  return (
    <div className="flex min-h-8 flex-wrap items-center gap-1 rounded-lg border border-input bg-transparent px-2 py-1 transition-colors focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/50 dark:bg-input/30">
      {value.map((tag) => (
        <span
          key={tag}
          className="inline-flex h-6 items-center gap-1 rounded-sm bg-muted px-1.5 text-xs font-medium text-foreground"
        >
          {tag}
          <button
            type="button"
            className="opacity-60 hover:opacity-100"
            onClick={() => removeTag(tag)}
            aria-label={`Remove ${tag}`}
          >
            <X className="size-3" />
          </button>
        </span>
      ))}

      <input
        id={id}
        value={draft}
        onChange={(event) => setDraft(event.target.value)}
        onBlur={addDraft}
        onKeyDown={(event) => {
          if (event.key === "Enter" || event.key === ",") {
            event.preventDefault();
            addDraft();
          }

          if (event.key === "Backspace" && draft.length === 0) {
            const lastTag = value[value.length - 1];
            if (lastTag) removeTag(lastTag);
          }
        }}
        placeholder={value.length === 0 ? placeholder : ""}
        className="min-w-24 flex-1 bg-transparent text-sm outline-none placeholder:text-muted-foreground"
      />
    </div>
  );
};

export default TagsInput;
