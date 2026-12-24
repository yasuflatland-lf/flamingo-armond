BEGIN;

CREATE INDEX IF NOT EXISTS idx_cards_cardgroup_id_id ON public.cards (cardgroup_id, id);
DROP INDEX IF EXISTS public.idx_cards_cardgroup_batch_order;

COMMIT;
