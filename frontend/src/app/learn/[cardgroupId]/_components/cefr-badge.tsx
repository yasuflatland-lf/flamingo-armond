import { Badge } from "@/components/ui/badge";
import type { CefrLevel } from "@/generated/graphql";
import { cn } from "@/lib/utils";

// Badge needs role="img" because a generic div cannot reliably expose its aria-label.

// An exhaustive Record flags missing bands when the generated union grows.
const bandOf: Record<CefrLevel, "a" | "b" | "c"> = {
  A1: "a",
  A2: "a",
  B1: "b",
  B2: "b",
  C1: "c",
  C2: "c",
};

// Tailwind cannot detect interpolated class names.
const bandClass: Record<"a" | "b" | "c", string> = {
  a: "bg-cefr-a text-cefr-a-foreground",
  b: "bg-cefr-b text-cefr-b-foreground",
  c: "bg-cefr-c text-cefr-c-foreground",
};

interface CefrBadgeProps {
  level: CefrLevel | null;
}

export function CefrBadge({ level }: CefrBadgeProps) {
  if (level == null) {
    return null;
  }

  // During deployment, the backend may send a level missing from the generated union.
  const band: "a" | "b" | "c" | undefined = bandOf[level];
  if (band === undefined) {
    console.warn(`[CefrBadge] Unrecognized CEFR level "${level}" — badge suppressed.`);
    return null;
  }

  return (
    <Badge
      variant="outline"
      role="img"
      aria-label={`CEFR level ${level}`}
      className={cn(
        // FSRS badges must use another corner to avoid overlapping the CEFR badge.
        "absolute right-3 top-3 z-10",
        "border-transparent px-2",
        bandClass[band],
      )}
    >
      {level}
    </Badge>
  );
}
