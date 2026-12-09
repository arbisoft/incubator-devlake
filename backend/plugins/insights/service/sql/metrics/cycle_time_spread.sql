WITH
-- include: status_lists
,
project_issues AS (
  SELECT DISTINCT bi.issue_id
  FROM board_issues bi
  JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'
  WHERE pm.project_name IN (@projects)
),
ranked AS (
  SELECT
    i.lead_time_minutes / 60 AS h,
    ROW_NUMBER() OVER (ORDER BY i.lead_time_minutes) AS rn,
    COUNT(*) OVER () AS c
  FROM issues i
  JOIN project_issues pi ON pi.issue_id = i.id
  WHERE i.resolution_date >= @from
    AND i.resolution_date < @to
    AND i.lead_time_minutes > 0
    AND COALESCE(LOWER(TRIM(i.original_status)), '') NOT IN (SELECT name FROM excluded_names)
)
SELECT
  MAX(CASE WHEN rn = CEIL(c * 0.85) THEN h END) / NULLIF(MAX(CASE WHEN rn = CEIL(c * 0.5) THEN h END), 0) AS value,
  CAST(COALESCE(MAX(c), 0) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM ranked
