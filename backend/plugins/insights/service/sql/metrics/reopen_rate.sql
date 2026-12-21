WITH
-- include: status_lists
,
project_issues AS (
  SELECT DISTINCT bi.issue_id
  FROM board_issues bi
  JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'
  WHERE pm.project_name IN (@projects)
),
reopened AS (
  SELECT DISTINCT c.issue_id
  FROM issue_changelogs c
  JOIN project_issues pi ON pi.issue_id = c.issue_id
  WHERE c.field_name = 'status'
    AND c.created_date >= @from
    AND c.created_date < @to
    AND LOWER(TRIM(c.original_from_value)) IN (SELECT name FROM done_names)
    AND LOWER(TRIM(c.original_to_value)) NOT IN (SELECT name FROM done_names)
    AND LOWER(TRIM(c.original_to_value)) NOT IN (SELECT name FROM excluded_names)
),
resolved AS (
  SELECT i.id
  FROM issues i
  JOIN project_issues pi ON pi.issue_id = i.id
  WHERE i.resolution_date >= @from
    AND i.resolution_date < @to
    AND COALESCE(LOWER(TRIM(i.original_status)), '') NOT IN (SELECT name FROM excluded_names)
)
SELECT
  CAST((SELECT COUNT(*) FROM reopened) AS DOUBLE) / NULLIF((SELECT COUNT(*) FROM resolved), 0) AS value,
  CAST((SELECT COUNT(*) FROM resolved) AS SIGNED) AS n,
  CAST((SELECT COUNT(*) FROM reopened) AS DOUBLE) AS numerator,
  CAST((SELECT COUNT(*) FROM resolved) AS DOUBLE) AS denominator
