WITH sp AS (
  SELECT DISTINCT s.id
  FROM sprints s
  JOIN board_sprints bs ON bs.sprint_id = s.id
  JOIN project_mapping pm ON pm.row_id = bs.board_id AND pm.`table` = 'boards'
  WHERE pm.project_name IN (@projects)
    AND s.started_date >= @from
    AND s.started_date < @to
)
SELECT
  CAST(COUNT(*) AS DOUBLE) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM sp
