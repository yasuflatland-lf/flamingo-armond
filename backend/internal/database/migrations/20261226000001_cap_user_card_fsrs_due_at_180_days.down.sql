-- 20261226000001_cap_user_card_fsrs_due_at_180_days.down.sql
--
-- Reverse of 20261226000001_cap_user_card_fsrs_due_at_180_days.up.sql: intentionally a no-op.
-- The up migration overwrote the original due times and scheduled intervals
-- without recording them, so the previous values cannot be restored.

DO $$
BEGIN
    RAISE NOTICE '20261226000001_cap_user_card_fsrs_due_at_180_days: down is a no-op; capped due times are not restored';
END
$$;
