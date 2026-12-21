WITH
-- include: issue_status_at
,
-- include: status_lists
,
wip AS (
  SELECT DISTINCT issue_id, assignee_id
  FROM issue_status_at
  WHERE status_name IN (SELECT name FROM in_progress_names)
    AND NULLIF(assignee_id, '') IS NOT NULL
)
SELECT
  CAST(COUNT(DISTINCT issue_id) AS DOUBLE) / NULLIF(COUNT(DISTINCT NULLIF(assignee_id, '')), 0) AS value,
  CAST(COUNT(DISTINCT issue_id) AS SIGNED) AS n,
  CAST(COUNT(DISTINCT issue_id) AS DOUBLE) AS numerator,
  CAST(COUNT(DISTINCT NULLIF(assignee_id, '')) AS DOUBLE) AS denominator
FROM wip
