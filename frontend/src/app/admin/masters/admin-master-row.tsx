"use client";

import { Pencil } from "lucide-react";
import Link from "next/link";
import { useTranslations } from "next-intl";
import { adminMasterEditPath } from "@/lib/routes";
import { MasterStatusBadge } from "./master-status-badge";

type MasterStatus = "DRAFT" | "PUBLISHED";

export type AdminMasterListItem = {
  id: string;
  name: string;
  description: string | null;
  isDefaultStarter: boolean;
  sortOrder: number;
  status: MasterStatus;
  cardCount: number;
};

type Props = { master: AdminMasterListItem };

// An interactive edit control would be nested inside the row link.
export function AdminMasterRow({ master }: Props) {
  const t = useTranslations("AdminMasters");
  const tCommon = useTranslations("Common");
  const published = master.status === "PUBLISHED";

  return (
    <li
      className="rounded-md border border-border transition-colors hover:bg-accent"
      data-testid={`master-catalog-row-${master.id}`}
    >
      <Link
        href={adminMasterEditPath(master.id)}
        className="flex flex-wrap items-center gap-x-3 gap-y-3 p-4 sm:py-3"
        data-testid="master-row-edit"
        aria-label={t("editAriaLabel", { name: master.name })}
      >
        <p
          className="order-1 w-full min-w-0 truncate text-sm font-medium tracking-tight sm:order-2 sm:w-auto sm:flex-1"
          title={master.name}
        >
          {master.name}
        </p>

        <div className="order-2 flex min-w-0 flex-1 items-center gap-2 sm:contents">
          <MasterStatusBadge
            published={published}
            data-testid="master-row-status-badge"
            className="shrink-0 sm:order-1"
          />
          <span aria-hidden="true" className="text-muted-foreground sm:hidden">
            ·
          </span>
          <span className="shrink-0 text-xs tabular-nums text-muted-foreground sm:order-3">
            {t("cardCount", { count: master.cardCount })}
          </span>
        </div>

        <span className="order-3 inline-flex shrink-0 items-center gap-1 text-sm text-muted-foreground sm:order-4">
          <Pencil aria-hidden="true" className="h-4 w-4" />
          <span>{tCommon("edit")}</span>
        </span>
      </Link>
    </li>
  );
}
