"use client";

import { useEffect, useId, useRef, useState } from "react";
import { Input } from "@/components/ui";
import {
  filterProviders,
  nextHighlight,
  type ProviderSearchField,
} from "@/lib/supportDocuments/providers";
import type { Provider } from "@/types/support-document";
import styles from "./ProviderPickerInput.module.css";

interface ProviderPickerInputProps {
  label: string;
  value: string;
  field: ProviderSearchField;
  providers: readonly Provider[];
  onChange: (value: string) => void;
  onSelect: (provider: Provider) => void;
  error?: string;
  helper?: string;
  placeholder?: string;
}

export default function ProviderPickerInput({
  label,
  value,
  field,
  providers,
  onChange,
  onSelect,
  error,
  helper,
  placeholder,
}: ProviderPickerInputProps) {
  const [opened, setOpened] = useState(false);
  const [highlight, setHighlight] = useState(-1);
  const listId = useId();
  const rootRef = useRef<HTMLDivElement>(null);
  const listRef = useRef<HTMLUListElement>(null);
  const highlightedRef = useRef<HTMLLIElement>(null);

  const matches = filterProviders(providers, field, value);
  const open = opened && matches.length > 0;
  const optionId = (index: number) => `${listId}-${index}`;

  // The Modal's scrolling body can cut the list off. The field goes last, so it stays
  // visible when both don't fit.
  useEffect(() => {
    if (!open) return;
    listRef.current?.scrollIntoView({ block: "nearest" });
    rootRef.current?.scrollIntoView({ block: "nearest" });
  }, [open, matches.length]);

  useEffect(() => {
    highlightedRef.current?.scrollIntoView({ block: "nearest" });
  }, [highlight]);

  const close = () => {
    setOpened(false);
    setHighlight(-1);
  };

  const select = (provider: Provider) => {
    onSelect(provider);
    close();
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      setOpened(true);
      setHighlight(nextHighlight(highlight, e.key, matches.length));
    } else if (e.key === "Enter" && open && matches[highlight]) {
      e.preventDefault();
      select(matches[highlight]);
    } else if (e.key === "Escape" && open) {
      // Keeps the event from the Modal's document listener, which would close the form.
      e.stopPropagation();
      close();
    }
  };

  return (
    <div ref={rootRef} className={styles.root}>
      <Input
        label={label}
        type="text"
        value={value}
        error={error}
        helper={helper}
        placeholder={placeholder}
        autoComplete="off"
        role="combobox"
        aria-expanded={open}
        aria-controls={open ? listId : undefined}
        aria-autocomplete="list"
        aria-activedescendant={open && highlight >= 0 ? optionId(highlight) : undefined}
        onChange={(e) => {
          onChange(e.target.value);
          setOpened(true);
          setHighlight(-1);
        }}
        onFocus={() => setOpened(true)}
        onClick={() => setOpened(true)}
        onBlur={close}
        onKeyDown={handleKeyDown}
      />
      {open && (
        <ul
          ref={listRef}
          id={listId}
          role="listbox"
          aria-label={label}
          // Chrome makes scrollable elements a tab stop unless told otherwise.
          tabIndex={-1}
          className={styles.menu}
          // Keeps focus in the input, so its blur doesn't close the list before the click.
          onMouseDown={(e) => e.preventDefault()}
        >
          {matches.map((provider, index) => (
            <li
              key={`${provider.document_type}-${provider.id}`}
              id={optionId(index)}
              ref={index === highlight ? highlightedRef : undefined}
              role="option"
              aria-selected={index === highlight}
              className={styles.item}
              onClick={() => select(provider)}
            >
              <span>{provider.name}</span>
              <span className={styles.detail}>
                {provider.document_type} {provider.id} · {provider.email}
              </span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
