WITH
-- include: status_lists
,
project_issues AS (
  SELECT DISTINCT bi.issue_id
  FROM board_issues bi
  JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'
  WHERE pm.project_name IN (@projects)
),
counts AS (
  SELECT
    COALESCE(SUM(i.created_date >= @from AND i.created_date < @to), 0) AS created,
    COALESCE(SUM(i.resolution_date >= @from AND i.resolution_date < @to
      AND COALESCE(LOWER(TRIM(i.original_status)), '') NOT IN (SELECT name FROM excluded_names)), 0) AS resolved
  FROM project_issues p
  JOIN issues i ON i.id = p.issue_id
)
SELECT
  CAST(created AS DOUBLE) / NULLIF(resolved, 0) AS value,
  CAST(resolved AS SIGNED) AS n,
  CAST(created AS DOUBLE) AS numerator,
  CAST(resolved AS DOUBLE) AS denominator
FROM counts
