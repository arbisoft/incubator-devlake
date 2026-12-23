WITH
-- include: status_lists
,
-- include: sprint_commitment
,
totals AS (
  SELECT
    COUNT(*) AS committed,
    COALESCE(SUM(
      i.resolution_date IS NOT NULL
      AND i.resolution_date >= sp.st
      AND i.resolution_date <= sp.en
      AND COALESCE(LOWER(TRIM(i.original_status)), '') NOT IN (SELECT name FROM excluded_names)
    ), 0) AS completed
  FROM committed cm
  JOIN sp ON sp.id = cm.sprint_id
  JOIN issues i ON i.id = cm.issue_id
)
SELECT
  CAST(completed AS DOUBLE) / NULLIF(committed, 0) * 100 AS value,
  CAST((SELECT COUNT(*) FROM sp) AS SIGNED) AS n,
  CAST(completed AS DOUBLE) AS numerator,
  CAST(committed AS DOUBLE) AS denominator
FROM totals
