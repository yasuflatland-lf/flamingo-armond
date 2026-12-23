-- Deleting cards or decks preserves review counts and streaks.
-- Nullable card_id and cardgroup_id use ON DELETE SET NULL. user_id keeps ON DELETE CASCADE.
BEGIN;

ALTER TABLE public.swipe_records
    ALTER COLUMN card_id DROP NOT NULL,
    ALTER COLUMN cardgroup_id DROP NOT NULL;

ALTER TABLE public.swipe_records
    DROP CONSTRAINT swipe_records_card_id_fkey,
    ADD CONSTRAINT swipe_records_card_id_fkey
        FOREIGN KEY (card_id) REFERENCES public.cards(id) ON DELETE SET NULL;

ALTER TABLE public.swipe_records
    DROP CONSTRAINT swipe_records_cardgroup_id_fkey,
    ADD CONSTRAINT swipe_records_cardgroup_id_fkey
        FOREIGN KEY (cardgroup_id) REFERENCES public.cardgroups(id) ON DELETE SET NULL;

COMMIT;
