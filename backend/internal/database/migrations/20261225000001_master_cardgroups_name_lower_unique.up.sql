-- An expression index preserves the column type and existing sort order.
-- Existing names that match under lower() will cause index creation to fail.
BEGIN;
CREATE UNIQUE INDEX IF NOT EXISTS uq_master_cardgroups_name_lower
    ON public.master_cardgroups (lower(name));
COMMIT;
