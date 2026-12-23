-- Rollback deletes reviews with a NULL card_id or cardgroup_id before restoring CASCADE and NOT NULL.
BEGIN;

DELETE FROM public.swipe_records
WHERE card_id IS NULL OR cardgroup_id IS NULL;

ALTER TABLE public.swipe_records
    DROP CONSTRAINT swipe_records_card_id_fkey,
    ADD CONSTRAINT swipe_records_card_id_fkey
        FOREIGN KEY (card_id) REFERENCES public.cards(id) ON DELETE CASCADE;

ALTER TABLE public.swipe_records
    DROP CONSTRAINT swipe_records_cardgroup_id_fkey,
    ADD CONSTRAINT swipe_records_cardgroup_id_fkey
        FOREIGN KEY (cardgroup_id) REFERENCES public.cardgroups(id) ON DELETE CASCADE;

ALTER TABLE public.swipe_records
    ALTER COLUMN card_id SET NOT NULL,
    ALTER COLUMN cardgroup_id SET NOT NULL;

COMMIT;
