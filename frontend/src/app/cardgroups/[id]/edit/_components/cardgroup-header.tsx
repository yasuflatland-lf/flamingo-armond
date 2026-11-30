"use client";

import { MoreHorizontal, Pencil, Trash2 } from "lucide-react";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { useState } from "react";
import { CardgroupRenameForm } from "@/app/cardgroups/[id]/edit/_components/cardgroup-rename-form";
import { useDeleteCardgroup } from "@/app/cardgroups/use-delete-cardgroup";
import { DetailPageHeader } from "@/components/nav/detail-page-header";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Button, buttonVariants } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { FormSheet } from "@/components/ui/form-sheet";

type Props = {
  cardgroup: { id: string; name: string };
  totalCount: number;
};

export function CardgroupHeader({ cardgroup, totalCount }: Props) {
  const router = useRouter();
  const [renameOpen, setRenameOpen] = useState(false);
  const [renaming, setRenaming] = useState(false);
  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);

  const { deleteCardgroup } = useDeleteCardgroup();

  const t = useTranslations("Cardgroups");
  const tCommon = useTranslations("Common");

  function handleDelete() {
    deleteCardgroup(cardgroup);
    setDeleteDialogOpen(false);
    router.push("/cardgroups");
  }

  const actions = (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon" aria-label={t("cardgroupOptions")}>
          <MoreHorizontal className="h-4 w-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {/* Rename — the only editable attribute of a cardgroup, hosted as the
            top menu item. */}
        <DropdownMenuItem
          onSelect={() => setRenameOpen(true)}
          className="gap-2"
          data-testid="cardgroup-rename-menuitem"
        >
          <Pencil className="h-4 w-4" />
          {t("rename")}
        </DropdownMenuItem>
        {/* Separator divides the constructive Rename action from the
            destructive Delete action. Both Batch import and Merge are now
            hosted in the global "+" Add menu on mobile and in the desktop
            split-button menu in the cards section, so the overflow is
            lifecycle-only: Rename + Delete. */}
        <DropdownMenuSeparator />
        <DropdownMenuItem
          onSelect={() => setDeleteDialogOpen(true)}
          className="gap-2 text-destructive focus:text-destructive"
        >
          <Trash2 className="h-4 w-4" />
          {t("deleteCardgroupTitle")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );

  return (
    <>
      {/* Shared detail-page header: inline back (left), centered card-count
          meta, and the overflow menu as the trailing action cluster, with the
          deck name as the centered title one tier below. The 1fr/auto/1fr
          app-bar grid keeps the count truly centered regardless of the
          back/action cluster widths. */}
      <DetailPageHeader
        backHref="/cardgroups"
        backLabel={t("backLink")}
        title={cardgroup.name}
        meta={
          <p className="text-sm text-muted-foreground">{t("cardsCount", { count: totalCount })}</p>
        }
        actions={actions}
      />

      <FormSheet
        open={renameOpen}
        onOpenChange={setRenameOpen}
        title={t("renameCardgroupTitle")}
        confirmOnDismiss={false}
        submitting={renaming}
        size="sm"
      >
        <CardgroupRenameForm
          cardgroup={cardgroup}
          onSaved={() => {
            setRenaming(false);
            setRenameOpen(false);
          }}
          onSubmittingChange={setRenaming}
        />
      </FormSheet>

      <AlertDialog open={deleteDialogOpen} onOpenChange={setDeleteDialogOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("deleteCardgroupTitle")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t("deleteCardgroupDesc", { name: cardgroup.name })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{tCommon("cancel")}</AlertDialogCancel>
            <AlertDialogAction
              className={buttonVariants({ variant: "destructive" })}
              onClick={handleDelete}
            >
              {tCommon("delete")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}
