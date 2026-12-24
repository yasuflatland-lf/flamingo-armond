-- 20261226000001_cap_user_card_fsrs_due_at_180_days.up.sql
--
-- Apply the scheduler's 180-day limit to stored review schedules. The strict
-- comparison leaves cards already at or below the limit untouched, including
-- cards capped by an earlier run.
--
-- The scheduler counts 24-hour periods. Adding 180 calendar days can change
-- the elapsed time across daylight saving transitions in the session time zone.
-- Use 4320 hours and leave updated_at to trg_user_card_fsrs_set_updated_at.
--
-- The golang-migrate pgx/v5 driver does not wrap migrations in a transaction,
-- so explicit BEGIN/COMMIT ensures all-or-nothing execution.

BEGIN;

UPDATE public.user_card_fsrs
SET due            = last_review + interval '4320 hours',
    scheduled_days = 180
WHERE due > last_review + interval '4320 hours';

COMMIT;
