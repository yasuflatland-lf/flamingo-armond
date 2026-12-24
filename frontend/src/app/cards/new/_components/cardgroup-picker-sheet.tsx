"use client";

import { useQuery } from "@apollo/client/react";
import { Check, Plus } from "lucide-react";
import Link from "next/link";
import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { MyCardgroupsConnectionDocument } from "@/generated/graphql";
import { PICKER_PAGE_SIZE } from "@/lib/pagination/page-size";
import { newCardgroupPath } from "@/lib/routes";
import { cn } from "@/lib/utils";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  selectedId?: string | null;
  onSelect: (cardgroupId: string) => void;
  /** Callers must supply a pre-sanitized internal path even though the receiving page applies sanitizeReturnTo defensively. */
  createReturnTo: string;
};

export default function CardgroupPickerSheet({
  open,
  onOpenChange,
  selectedId,
  onSelect,
  createReturnTo,
}: Props): React.ReactElement {
  const { data, loading, error, refetch } = useQuery(MyCardgroupsConnectionDocument, {
    variables: { first: PICKER_PAGE_SIZE },
    skip: !open,
    fetchPolicy: "cache-and-network",
  });

  const t = useTranslations("Cardgroups");
  const tCommon = useTranslations("Common");

  const rawConnection = data?.myCardgroupsConnection;
  if (data && rawConnection === null) {
    console.warn(
      "[cardgroup-picker-sheet] myCardgroupsConnection is null in server response (partial-response null-bubble)",
    );
  }
  const cardgroups = rawConnection?.edges?.map((e) => e.node) ?? [];

  function handleSelect(id: string) {
    onSelect(id);
    onOpenChange(false);
  }

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        side="bottom"
        className="mx-auto max-h-[70vh] w-full max-w-lg overflow-y-auto rounded-t-xl pb-safe"
        data-testid="cardgroup-picker-dialog"
      >
        <SheetHeader className="mb-4">
          <SheetTitle>{t("pickerTitle")}</SheetTitle>
          <SheetDescription className="sr-only">{t("pickerDescription")}</SheetDescription>
        </SheetHeader>

        {loading && (
          <p className="py-6 text-center text-sm text-muted-foreground">{t("pickerLoading")}</p>
        )}

        {!loading && error && (
          <div className="flex flex-col items-center gap-3 py-6 text-center">
            <p className="text-sm text-destructive">{t("pickerFailed")}</p>
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                refetch().catch((err) => {
                  console.warn("[cardgroup-picker-sheet] refetch failed", {
                    message: err instanceof Error ? err.message : String(err),
                    err,
                  });
                });
              }}
            >
              {tCommon("retry")}
            </Button>
          </div>
        )}

        {!loading && !error && data && (
          <>
            {cardgroups.length === 0 ? (
              <p className="py-6 text-center text-sm text-muted-foreground">
                {t("pickerNoCardgroups")}
              </p>
            ) : (
              <ul className="space-y-1">
                {cardgroups.map((cg) => {
                  const isSelected = cg.id === selectedId;
                  return (
                    <li key={cg.id}>
                      <button
                        type="button"
                        onClick={() => handleSelect(cg.id)}
                        className={cn(
                          "flex w-full items-center justify-between rounded-md px-3 py-3 text-left text-sm",
                          "transition-colors hover:bg-accent hover:text-accent-foreground active:bg-accent active:text-accent-foreground",
                          "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2",
                          isSelected && "font-medium",
                        )}
                        aria-pressed={isSelected}
                      >
                        <span className="truncate">{cg.name}</span>
                        {isSelected && (
                          <Check
                            size={16}
                            className="ml-2 flex-shrink-0 text-primary"
                            aria-hidden="true"
                          />
                        )}
                      </button>
                    </li>
                  );
                })}
              </ul>
            )}

            <div className="mt-3 border-t pt-3">
              <Link
                href={newCardgroupPath({ returnTo: createReturnTo })}
                onClick={() => onOpenChange(false)}
                className="flex w-full items-center gap-2 rounded-md px-3 py-3 text-sm text-brand-primary hover:bg-accent active:bg-accent transition-colors"
              >
                <Plus className="h-4 w-4" aria-hidden="true" />
                {t("createNewCardgroup")}
              </Link>
            </div>
          </>
        )}
      </SheetContent>
    </Sheet>
  );
}
