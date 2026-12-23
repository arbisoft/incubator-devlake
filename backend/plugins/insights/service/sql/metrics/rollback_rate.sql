WITH
-- include: prod_deployments_history
,
successes AS (
  SELECT
    d.finished,
    d.sha,
    d.deployment_id,
    LAG(d.sha) OVER (PARTITION BY d.scope_id, d.env, d.repo_id ORDER BY d.finished) AS prev_sha,
    MIN(d.finished) OVER (PARTITION BY d.scope_id, d.env, d.sha) AS first_finished
  FROM prod_deployments d
  WHERE d.counted = 1
)
SELECT
  CAST(COALESCE(COUNT(DISTINCT CASE WHEN prev_sha IS NOT NULL AND sha <> prev_sha AND first_finished < finished THEN deployment_id END), 0) AS DOUBLE) / NULLIF(COUNT(DISTINCT deployment_id), 0) AS value,
  CAST(COUNT(DISTINCT deployment_id) AS SIGNED) AS n,
  CAST(COALESCE(COUNT(DISTINCT CASE WHEN prev_sha IS NOT NULL AND sha <> prev_sha AND first_finished < finished THEN deployment_id END), 0) AS DOUBLE) AS numerator,
  CAST(COUNT(DISTINCT deployment_id) AS DOUBLE) AS denominator
FROM successes
WHERE finished >= @from
