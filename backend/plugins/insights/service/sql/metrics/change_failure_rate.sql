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
flagged AS (
  SELECT
    CASE
      WHEN nt.c > 0 THEN d.counted = 1
      ELSE d.counted = 1 OR (d.result = 'FAILURE' AND d.cancelled = 0)
    END AS in_denominator,
    CASE
      WHEN nt.c > 0 THEN d.counted = 1 AND EXISTS (
        SELECT 1 FROM project_incident_deployment_relationships r
        WHERE r.project_name IN (@projects) AND r.deployment_id = d.deployment_id
      )
      ELSE (d.result = 'FAILURE' AND d.cancelled = 0) OR (d.counted = 1 AND EXISTS (
        SELECT 1 FROM revert_prs rv
        WHERE rv.merged_date > d.finished AND rv.merged_date <= d.finished + INTERVAL 7 DAY
      ))
    END AS is_failure
  FROM prod_deployments d
  CROSS JOIN native nt
  WHERE d.finished >= @from
)
SELECT
  CAST(COALESCE(SUM(is_failure), 0) AS DOUBLE) / NULLIF(SUM(in_denominator), 0) AS value,
  CAST(COALESCE(SUM(in_denominator), 0) AS SIGNED) AS n,
  CAST(COALESCE(SUM(is_failure), 0) AS DOUBLE) AS numerator,
  CAST(COALESCE(SUM(in_denominator), 0) AS DOUBLE) AS denominator
FROM flagged
WHERE in_denominator = 1
