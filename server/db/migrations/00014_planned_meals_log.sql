-- +goose Up

-- When the day of an entry is over, the server writes a "made" entry on
-- the timeline for its recipe. This is the time when the server looked at
-- the entry for that, also when it wrote nothing. A person can delete the
-- timeline entry, and it does not come back. Null: not looked at yet.
ALTER TABLE meal_plan_entries ADD COLUMN made_logged_at timestamptz;
CREATE INDEX meal_plan_entries_to_log_idx ON meal_plan_entries (day)
    WHERE made_logged_at IS NULL AND end_day IS NULL;

-- +goose Down
DROP INDEX meal_plan_entries_to_log_idx;
ALTER TABLE meal_plan_entries DROP COLUMN made_logged_at;
