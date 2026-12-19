"use client";

import { Input } from "@/components/ui/input";
import type { useHeaderTakeoverSearch } from "@/hooks/use-header-takeover-search";

interface AdminListSearchProps {
  /** The header-takeover search instance owned by the consuming client. */
  search: ReturnType<typeof useHeaderTakeoverSearch>;
  /** Field placeholder — caller-specific copy. */
  placeholder: string;
  /** Field aria-label — caller-specific copy. */
  ariaLabel: string;
}

/** Desktop-only search box for admin lists. */
export function AdminListSearch({ search, placeholder, ariaLabel }: AdminListSearchProps) {
  return (
    <div className="hidden md:block">
      <Input
        type="search"
        placeholder={placeholder}
        value={search.input}
        onChange={(e) => search.setInput(e.target.value)}
        aria-label={ariaLabel}
      />
    </div>
  );
}
