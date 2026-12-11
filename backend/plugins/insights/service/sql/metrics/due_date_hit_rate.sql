WITH
-- include: status_lists
,
project_issues AS (
  SELECT DISTINCT bi.issue_id
  FROM board_issues bi
  JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'
  WHERE pm.project_name IN (@projects)
),
due AS (
  SELECT i.resolution_date <= i.due_date + INTERVAL 1 DAY AS on_time
  FROM issues i
  JOIN project_issues pi ON pi.issue_id = i.id
  WHERE i.due_date IS NOT NULL
    AND i.resolution_date >= @from
    AND i.resolution_date < @to
    AND COALESCE(LOWER(TRIM(i.original_status)), '') NOT IN (SELECT name FROM excluded_names)
)
SELECT
  CAST(COALESCE(SUM(on_time), 0) AS DOUBLE) / NULLIF(COUNT(*), 0) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  CAST(COALESCE(SUM(on_time), 0) AS DOUBLE) AS numerator,
  CAST(COUNT(*) AS DOUBLE) AS denominator
FROM due
