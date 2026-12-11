WITH
-- include: prod_deployments_history
,
successes AS (
  SELECT
    d.finished,
    d.sha,
    LAG(d.sha) OVER (PARTITION BY d.scope_id, d.env ORDER BY d.finished) AS prev_sha,
    MIN(d.finished) OVER (PARTITION BY d.scope_id, d.env, d.sha) AS first_finished
  FROM prod_deployments d
  WHERE d.counted = 1
)
SELECT
  CAST(COALESCE(SUM(prev_sha IS NOT NULL AND sha <> prev_sha AND first_finished < finished), 0) AS DOUBLE) / NULLIF(COUNT(*), 0) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  CAST(COALESCE(SUM(prev_sha IS NOT NULL AND sha <> prev_sha AND first_finished < finished), 0) AS DOUBLE) AS numerator,
  CAST(COUNT(*) AS DOUBLE) AS denominator
FROM successes
WHERE finished >= @from
