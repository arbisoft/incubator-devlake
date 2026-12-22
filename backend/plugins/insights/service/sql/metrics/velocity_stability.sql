WITH
-- include: status_lists
,
-- include: sprint_commitment
,
per_sprint AS (
  SELECT
    sp.id,
    COALESCE(SUM(
      i.resolution_date IS NOT NULL
      AND i.resolution_date >= sp.st
      AND i.resolution_date <= sp.en
      AND COALESCE(LOWER(TRIM(i.original_status)), '') NOT IN (SELECT name FROM excluded_names)
    ), 0) AS done
  FROM sp
  LEFT JOIN sprint_issues si ON si.sprint_id = sp.id AND si.issue_id IN (SELECT id FROM project_issues)
  LEFT JOIN issues i ON i.id = si.issue_id
  GROUP BY sp.id, sp.en
)
SELECT
  1 - STDDEV_POP(done) / NULLIF(AVG(done), 0) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM per_sprint
