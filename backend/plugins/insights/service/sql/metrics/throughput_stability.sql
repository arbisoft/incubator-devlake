WITH
-- include: status_lists
,
project_issues AS (
  SELECT DISTINCT bi.issue_id
  FROM board_issues bi
  JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'
  WHERE pm.project_name IN (@projects)
),
buckets AS (
  SELECT 0 AS k UNION ALL SELECT 1 UNION ALL SELECT 2 UNION ALL SELECT 3
  UNION ALL SELECT 4 UNION ALL SELECT 5 UNION ALL SELECT 6 UNION ALL SELECT 7
),
resolved AS (
  SELECT k, COUNT(*) AS c
  FROM (
    SELECT FLOOR(TIMESTAMPDIFF(SECOND, i.resolution_date, @to) / 604800) AS k
    FROM issues i
    JOIN project_issues pi ON pi.issue_id = i.id
    WHERE i.resolution_date >= @from
      AND i.resolution_date < @to
      AND COALESCE(LOWER(TRIM(i.original_status)), '') NOT IN (SELECT name FROM excluded_names)
  ) week_of
  GROUP BY k
),
weekly AS (
  SELECT b.k, COALESCE(r.c, 0) AS c
  FROM buckets b
  LEFT JOIN resolved r ON r.k = b.k
)
SELECT
  1 - STDDEV_POP(c) / NULLIF(AVG(c), 0) AS value,
  CAST(COALESCE(SUM(c > 0), 0) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM weekly
