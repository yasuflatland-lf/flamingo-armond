"use client";

import { useTranslations } from "next-intl";
import { HoverRevealDeleteButton } from "@/components/cardgroups/hover-reveal-delete-button";
import { SwipeableRow } from "@/components/cardgroups/swipeable-row";

export type RoleListItemProps = {
  id: string;
  name: string;
  isSystem: boolean;
  busy: boolean;
  onEdit: (id: string) => void;
  onDelete: (id: string) => void;
};

export function RoleListItem({ id, name, isSystem, busy, onEdit, onDelete }: RoleListItemProps) {
  const t = useTranslations("Admin");
  if (isSystem) {
    return (
      <li
        className="flex items-center gap-2 rounded-lg border border-border pr-2 opacity-60"
        data-testid={`admin-role-row-${id}`}
      >
        <div className="flex min-w-0 flex-1 flex-col gap-1 p-4">
          <span className="truncate font-medium text-foreground" data-testid="admin-role-name">
            {name}
          </span>
          <span className="text-xs text-muted-foreground">{t("systemRole")}</span>
        </div>
      </li>
    );
  }

  return (
    <SwipeableRow onDelete={() => onDelete(id)} disabled={busy}>
      <li
        className="group flex items-center gap-2 rounded-lg border border-border pr-2 hover:bg-accent active:bg-accent transition-colors"
        data-testid={`admin-role-row-${id}`}
      >
        <button
          type="button"
          onClick={() => onEdit(id)}
          aria-label={t("editRoleAriaLabel", { name })}
          className="flex min-w-0 flex-1 flex-col gap-1 p-4 text-left"
        >
          <span className="truncate font-medium text-foreground" data-testid="admin-role-name">
            {name}
          </span>
        </button>
        <HoverRevealDeleteButton
          onDelete={() => onDelete(id)}
          disabled={busy}
          ariaLabel={t("deleteRoleAriaLabel", { name })}
          data-testid={`admin-role-delete-btn-${id}`}
        />
      </li>
    </SwipeableRow>
  );
}
