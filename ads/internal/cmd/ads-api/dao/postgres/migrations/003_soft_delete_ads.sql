-- Ads are soft deleted: a deleted ad keeps its row with deleted_at set, and every read hides it.
ALTER TABLE ads ADD COLUMN deleted_at TIMESTAMPTZ NULL;
