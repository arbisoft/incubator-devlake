WITH
-- include: status_lists
,
sp AS (
  SELECT DISTINCT s.id, COALESCE(s.completed_date, s.ended_date) AS en
  FROM sprints s
  JOIN board_sprints bs ON bs.sprint_id = s.id
  JOIN project_mapping pm ON pm.row_id = bs.board_id AND pm.`table` = 'boards'
  WHERE pm.project_name IN (@projects)
    AND s.started_date IS NOT NULL
    AND COALESCE(s.completed_date, s.ended_date) >= @from
    AND COALESCE(s.completed_date, s.ended_date) < @to
),
per_sprint AS (
  SELECT
    sp.id,
    COALESCE(SUM(
      i.resolution_date IS NOT NULL
      AND i.resolution_date <= sp.en
      AND COALESCE(LOWER(TRIM(i.original_status)), '') NOT IN (SELECT name FROM excluded_names)
    ), 0) AS done
  FROM sp
  LEFT JOIN sprint_issues si ON si.sprint_id = sp.id
  LEFT JOIN issues i ON i.id = si.issue_id
  GROUP BY sp.id, sp.en
)
SELECT
  1 - STDDEV_POP(done) / NULLIF(AVG(done), 0) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM per_sprint
