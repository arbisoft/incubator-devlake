WITH
-- include: status_lists
,
project_issues AS (
  SELECT DISTINCT bi.issue_id
  FROM board_issues bi
  JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'
  WHERE pm.project_name IN (@projects)
),
base AS (
  SELECT i.id, i.lead_time_minutes AS m, i.resolution_date AS r
  FROM issues i
  JOIN project_issues pi ON pi.issue_id = i.id
  WHERE i.resolution_date >= @from - INTERVAL 180 DAY
    AND i.resolution_date < @to
    AND i.lead_time_minutes > 0
    AND COALESCE(LOWER(TRIM(i.original_status)), '') NOT IN (SELECT name FROM excluded_names)
),
history AS (
  SELECT m, ROW_NUMBER() OVER (ORDER BY m) AS rn, COUNT(*) OVER () AS c
  FROM base
  WHERE r < @from
),
threshold AS (
  SELECT MAX(CASE WHEN rn = CEIL(c * 0.85) THEN m END) AS v FROM history WHERE c >= 20
)
SELECT
  CASE
    WHEN MAX(t.v) IS NULL THEN NULL
    ELSE CAST(COALESCE(SUM(b.m <= t.v), 0) AS DOUBLE) / NULLIF(COUNT(*), 0)
  END AS value,
  CAST(CASE WHEN MAX(t.v) IS NULL THEN 0 ELSE COUNT(*) END AS SIGNED) AS n,
  CASE WHEN MAX(t.v) IS NULL THEN NULL ELSE CAST(COALESCE(SUM(b.m <= t.v), 0) AS DOUBLE) END AS numerator,
  CASE WHEN MAX(t.v) IS NULL THEN NULL ELSE CAST(COUNT(*) AS DOUBLE) END AS denominator
FROM base b
CROSS JOIN threshold t
WHERE b.r >= @from
