done_names AS (
  SELECT 'done' AS name
  UNION ALL SELECT 'closed'
  UNION ALL SELECT 'resolved'
  UNION ALL SELECT 'done - in prod'
),
excluded_names AS (
  SELECT 'cancelled' AS name
  UNION ALL SELECT 'canceled'
  UNION ALL SELECT 'invalid'
  UNION ALL SELECT 'won''t do'
  UNION ALL SELECT 'won''t fix'
  UNION ALL SELECT 'duplicate'
),
in_progress_names AS (
  SELECT DISTINCT LOWER(TRIM(original_status)) AS name
  FROM issues
  WHERE status = 'IN_PROGRESS'
    AND LOWER(TRIM(original_status)) NOT IN ('closed', 'to do', 'todo', 'ready for development', 'selected for development', 'dev ready', 'ready for dev')
  UNION SELECT 'blocked'
  UNION SELECT 'tech block'
  UNION SELECT 'business block'
  UNION SELECT 're-open'
)
