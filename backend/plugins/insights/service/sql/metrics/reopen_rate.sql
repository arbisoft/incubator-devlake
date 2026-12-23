WITH
-- include: status_lists
,
history_boards AS (
  -- only boards that record status changes can show a reopen
  SELECT DISTINCT bi.board_id
  FROM board_issues bi
  JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'
  WHERE pm.project_name IN (@projects)
    AND EXISTS (
      SELECT 1 FROM issue_changelogs c
      WHERE c.issue_id = bi.issue_id AND c.field_name = 'status' AND c.created_date < @to
    )
),
project_issues AS (
  SELECT DISTINCT bi.issue_id
  FROM board_issues bi
  JOIN history_boards hb ON hb.board_id = bi.board_id
),
status_changes AS (
  -- read once, DISTINCT keeps it materialized (c.id is unique, so no rows are dropped)
  SELECT DISTINCT
    c.id, c.issue_id,
    LOWER(TRIM(c.original_from_value)) AS from_name,
    LOWER(TRIM(c.original_to_value)) AS to_name,
    c.from_value, c.to_value
  FROM issue_changelogs c
  JOIN project_issues pi ON pi.issue_id = c.issue_id
  WHERE c.field_name = 'status'
    AND c.created_date >= @from
    AND c.created_date < @to
),
reopened AS (
  SELECT DISTINCT issue_id
  FROM status_changes
  WHERE CASE
    WHEN from_value IN ('TODO', 'IN_PROGRESS', 'DONE', 'OTHER') AND to_value IN ('TODO', 'IN_PROGRESS', 'DONE', 'OTHER') THEN from_value = 'DONE' AND to_value <> 'DONE'
      AND COALESCE(from_name, '') NOT IN (SELECT name FROM excluded_names)
    ELSE from_name IN (SELECT name FROM done_names)
      AND to_name NOT IN (SELECT name FROM done_names)
      AND to_name NOT IN (SELECT name FROM excluded_names)
  END
),
has_history AS (
  SELECT EXISTS (SELECT 1 FROM history_boards) AS present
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
  CASE WHEN (SELECT present FROM has_history) = 0 THEN NULL
    ELSE CAST((SELECT COUNT(*) FROM reopened) AS DOUBLE) / NULLIF((SELECT COUNT(*) FROM resolved), 0)
  END AS value,
  CASE WHEN (SELECT present FROM has_history) = 0 THEN 0
    ELSE CAST((SELECT COUNT(*) FROM resolved) AS SIGNED)
  END AS n,
  CASE WHEN (SELECT present FROM has_history) = 0 THEN NULL
    ELSE CAST((SELECT COUNT(*) FROM reopened) AS DOUBLE)
  END AS numerator,
  CASE WHEN (SELECT present FROM has_history) = 0 THEN NULL
    ELSE CAST((SELECT COUNT(*) FROM resolved) AS DOUBLE)
  END AS denominator
