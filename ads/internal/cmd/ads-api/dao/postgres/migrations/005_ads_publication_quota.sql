-- POST /ads is limited to a number of ads per user per rolling 24 hours; the bulk import is not. Imported ads are flagged
-- so the quota does not count them. Ads created before this migration cannot be told apart and default to false.
ALTER TABLE ads ADD COLUMN imported BOOLEAN NOT NULL DEFAULT false;

-- Serves the quota count: the ads one user published since a given time.
CREATE INDEX ads_user_id_created_at_idx ON ads (user_id, created_at);
