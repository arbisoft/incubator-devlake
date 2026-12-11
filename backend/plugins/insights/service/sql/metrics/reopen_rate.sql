WITH
-- include: status_lists
,
project_issues AS (
  SELECT DISTINCT bi.issue_id
  FROM board_issues bi
  JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'
  WHERE pm.project_name IN (@projects)
),
status_changes AS (
  -- read once, DISTINCT keeps it materialized (c.id is unique, so no rows are dropped)
  SELECT DISTINCT
    c.id, c.issue_id,
    LOWER(TRIM(c.original_from_value)) AS from_name,
    LOWER(TRIM(c.original_to_value)) AS to_name
  FROM issue_changelogs c
  JOIN project_issues pi ON pi.issue_id = c.issue_id
  WHERE c.field_name = 'status'
    AND c.created_date >= @from
    AND c.created_date < @to
),
reopened AS (
  SELECT DISTINCT issue_id
  FROM status_changes
  WHERE from_name IN (SELECT name FROM done_names)
    AND to_name NOT IN (SELECT name FROM done_names)
    AND to_name NOT IN (SELECT name FROM excluded_names)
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
