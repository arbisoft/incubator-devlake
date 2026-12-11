WITH
-- include: prod_deployments
,
native AS (
  SELECT COUNT(*) AS c
  FROM project_incident_deployment_relationships
  WHERE project_name IN (@projects)
),
revert_prs AS (
  SELECT p.merged_date
  FROM pull_requests p
  JOIN project_mapping pm ON pm.row_id = p.base_repo_id AND pm.`table` = 'repos'
  WHERE pm.project_name IN (@projects)
    AND p.merged_date >= @from
    AND p.merged_date < @to
    AND (p.title LIKE 'Revert %' OR p.head_ref LIKE 'hotfix/%' OR p.head_ref LIKE 'revert-%')
),
windowed AS (
  SELECT deployment_id, finished, failure_counted, counted, 0 AS is_revert
  FROM prod_deployments
  WHERE finished >= @from
    AND (counted = 1 OR failure_counted = 1)
  UNION ALL
  SELECT NULL, merged_date, 0, 0, 1
  FROM revert_prs
),
revert_groups AS (
  SELECT
    w.*,
    -- reverts seen so far, newest first, a deployment shares its group with the next revert after it
    SUM(is_revert) OVER (ORDER BY finished DESC, is_revert ROWS UNBOUNDED PRECEDING) AS grp
  FROM windowed w
),
next_revert AS (
  SELECT
    g.*,
    MIN(CASE WHEN is_revert = 1 THEN finished END) OVER (PARTITION BY grp) AS next_revert_at
  FROM revert_groups g
),
flagged AS (
  SELECT
    CASE
      WHEN nt.c > 0 THEN d.counted = 1
      ELSE d.counted = 1 OR d.failure_counted = 1
    END AS in_denominator,
    CASE
      WHEN nt.c > 0 THEN d.counted = 1 AND EXISTS (
        SELECT 1 FROM project_incident_deployment_relationships r
        WHERE r.project_name IN (@projects) AND r.deployment_id = d.deployment_id
      )
      ELSE d.failure_counted = 1
        OR (d.counted = 1 AND COALESCE(d.next_revert_at <= d.finished + INTERVAL 7 DAY, 0))
    END AS is_failure
  FROM next_revert d
  CROSS JOIN native nt
  WHERE d.is_revert = 0
)
SELECT
  CAST(COALESCE(SUM(is_failure), 0) AS DOUBLE) / NULLIF(SUM(in_denominator), 0) AS value,
  CAST(COALESCE(SUM(in_denominator), 0) AS SIGNED) AS n,
  CAST(COALESCE(SUM(is_failure), 0) AS DOUBLE) AS numerator,
  CAST(COALESCE(SUM(in_denominator), 0) AS DOUBLE) AS denominator
FROM flagged
WHERE in_denominator = 1
