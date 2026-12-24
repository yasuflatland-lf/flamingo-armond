BEGIN;

-- Writes to cards wait while the index builds.
CREATE INDEX IF NOT EXISTS idx_cards_cardgroup_batch_order ON public.cards (cardgroup_id, created_at DESC, position, id);
DROP INDEX IF EXISTS public.idx_cards_cardgroup_id_id;

COMMIT;
