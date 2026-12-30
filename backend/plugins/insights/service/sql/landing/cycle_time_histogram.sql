WITH
buckets AS (
  SELECT 'lt_1h' AS bucket, 1 AS ord, NULL AS lo, 60 AS hi
  UNION ALL SELECT '1h_8h', 2, 60, 480
  UNION ALL SELECT '8h_24h', 3, 480, 1440
  UNION ALL SELECT '1d_7d', 4, 1440, 10080
  UNION ALL SELECT '1w_4w', 5, 10080, 40320
  UNION ALL SELECT 'gte_4w', 6, 40320, NULL
),
prs AS (
  SELECT m.id, MAX(m.pr_cycle_time) AS mins
  FROM project_pr_metrics m
  WHERE m.project_name IN @projects
    AND m.pr_merged_date >= @from
    AND m.pr_merged_date < @to
    AND m.pr_cycle_time IS NOT NULL
  GROUP BY m.id
),
counts AS (
  SELECT b.bucket, b.ord, COUNT(p.id) AS prs
  FROM buckets b
  LEFT JOIN prs p
    ON (b.lo IS NULL OR p.mins >= b.lo)
    AND (b.hi IS NULL OR p.mins < b.hi)
  GROUP BY b.bucket, b.ord
)
SELECT
  c.bucket AS bucket,
  CAST(c.prs AS SIGNED) AS prs,
  CAST(COALESCE(c.prs / NULLIF((SELECT SUM(prs) FROM counts), 0), 0) AS DOUBLE) AS share
FROM counts c
ORDER BY c.ord
