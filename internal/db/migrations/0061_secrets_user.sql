-- Who typed the secret variables of a job: only they, and superusers, can
-- have them used again with other values. Null when nobody did (a schedule's,
-- a workflow's), or when it isn't known.
ALTER TABLE unified_jobs ADD COLUMN secrets_user_id bigint;
