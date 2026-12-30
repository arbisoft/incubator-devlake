WITH
-- include: prod_deployments
,
-- include: merged_prs
,
-- include: incident_links
,
revert_prs AS (
  SELECT p.base_repo_id AS repo_id, p.merged_date
  FROM pull_requests p
  JOIN project_mapping pm ON pm.row_id = p.base_repo_id AND pm.`table` = 'repos'
  WHERE pm.project_name IN (@projects)
    AND p.merged_date >= @from
    AND p.merged_date < @to
    AND (p.title LIKE 'Revert %' OR p.head_ref LIKE 'hotfix/%' OR p.head_ref LIKE 'revert-%')
),
windowed AS (
  SELECT deployment_id, repo_id, finished, failure_counted, counted
  FROM prod_deployments
  WHERE finished >= @from
    AND (counted = 1 OR failure_counted = 1)
),
repo_events AS (
  SELECT repo_id, finished, 0 AS is_revert
  FROM prod_deployments
  WHERE counted = 1
  UNION ALL
  SELECT repo_id, merged_date, 1
  FROM revert_prs
),
latest_before_revert AS (
  SELECT
    e.*,
    -- the newest counted deployment of the same repo up to this event, a revert sorts before a deployment at the same time
    MAX(CASE WHEN is_revert = 0 THEN finished END) OVER (PARTITION BY repo_id ORDER BY finished, is_revert DESC ROWS UNBOUNDED PRECEDING) AS latest_deploy_at,
    -- the same over every repo, for deployments with no known repo
    MAX(CASE WHEN is_revert = 0 THEN finished END) OVER (ORDER BY finished, is_revert DESC ROWS UNBOUNDED PRECEDING) AS latest_any_at
  FROM repo_events e
),
reverted_deployments AS (
  SELECT DISTINCT repo_id, latest_deploy_at
  FROM latest_before_revert
  WHERE is_revert = 1
    AND latest_deploy_at >= finished - INTERVAL 7 DAY
),
reverted_any AS (
  -- only a revert that matched no deployment of its own repo falls back to the latest deployment of any repo
  SELECT DISTINCT latest_any_at AS latest_deploy_at
  FROM latest_before_revert
  WHERE is_revert = 1
    AND latest_any_at >= finished - INTERVAL 7 DAY
    AND (latest_deploy_at IS NULL OR latest_deploy_at < finished - INTERVAL 7 DAY)
),
ruled AS (
  SELECT
    d.*,
    -- a bucket uses the incident rule only once a linked deployment has finished before it ends
    nt.since < CASE @bucket
      WHEN 'month' THEN DATE_FORMAT(d.finished, '%Y-%m-01') + INTERVAL 1 MONTH
      ELSE DATE_FORMAT(d.finished - INTERVAL WEEKDAY(d.finished) DAY, '%Y-%m-%d') + INTERVAL 7 DAY
    END AS incident_rule
  FROM windowed d
  CROSS JOIN native nt
),
flagged AS (
  SELECT
    d.deployment_id,
    d.finished,
    d.counted,
    CASE
      WHEN d.incident_rule THEN d.counted = 1
      ELSE d.counted = 1 OR d.failure_counted = 1
    END AS in_denominator,
    CASE
      WHEN d.incident_rule THEN d.counted = 1 AND EXISTS (
        SELECT 1 FROM project_incident_deployment_relationships r
        WHERE r.project_name IN (@projects) AND r.deployment_id = d.deployment_id
      )
      ELSE d.failure_counted = 1
        OR (d.counted = 1 AND d.repo_id <> '' AND EXISTS (
          SELECT 1 FROM reverted_deployments rd WHERE rd.repo_id = d.repo_id AND rd.latest_deploy_at = d.finished
        ))
        OR (d.counted = 1 AND d.repo_id = '' AND EXISTS (
          SELECT 1 FROM reverted_any ra WHERE ra.latest_deploy_at = d.finished
        ))
    END AS is_failure
  FROM ruled d
),
per_deployment AS (
  SELECT deployment_id, MIN(finished) AS finished, MAX(counted) AS counted, MAX(is_failure) AS is_failure
  FROM flagged
  WHERE in_denominator = 1
  GROUP BY deployment_id
),
deploy_stats AS (
  SELECT
    CASE @bucket
      WHEN 'month' THEN DATE_FORMAT(finished, '%Y-%m-01')
      ELSE DATE_FORMAT(finished - INTERVAL WEEKDAY(finished) DAY, '%Y-%m-%d')
    END AS period,
    CAST(COALESCE(SUM(counted), 0) AS SIGNED) AS deploys,
    CAST(COALESCE(SUM(is_failure), 0) AS SIGNED) AS failures,
    CAST(COUNT(*) AS SIGNED) AS denominator
  FROM per_deployment
  GROUP BY 1
),
pr_stats AS (
  SELECT
    CASE @bucket
      WHEN 'month' THEN DATE_FORMAT(merged_date, '%Y-%m-01')
      ELSE DATE_FORMAT(merged_date - INTERVAL WEEKDAY(merged_date) DAY, '%Y-%m-%d')
    END AS period,
    CAST(COUNT(*) AS SIGNED) AS prs_merged
  FROM merged_prs
  GROUP BY 1
),
deployed AS (
  SELECT
    CASE @bucket
      WHEN 'month' THEN DATE_FORMAT(m.pr_deployed_date, '%Y-%m-01')
      ELSE DATE_FORMAT(m.pr_deployed_date - INTERVAL WEEKDAY(m.pr_deployed_date) DAY, '%Y-%m-%d')
    END AS period,
    TIMESTAMPDIFF(MINUTE, m.first_commit_authored_date, m.pr_deployed_date) / 60 AS h
  FROM project_pr_metrics m
  WHERE m.project_name IN (@projects)
    AND m.pr_deployed_date >= @from
    AND m.pr_deployed_date < @to
    AND m.first_commit_authored_date IS NOT NULL
    AND TIMESTAMPDIFF(MINUTE, m.first_commit_authored_date, m.pr_deployed_date) >= 0
    AND m.deployment_commit_id IN (SELECT deployment_commit_id FROM prod_deployments)
),
deployed_ranked AS (
  SELECT period, h, ROW_NUMBER() OVER (PARTITION BY period ORDER BY h) AS rn, COUNT(*) OVER (PARTITION BY period) AS c
  FROM deployed
),
lead_stats AS (
  SELECT period, CAST(MAX(CASE WHEN rn = CEIL(c * 0.5) THEN h END) AS DOUBLE) AS p50
  FROM deployed_ranked
  GROUP BY period
),
events AS (
  SELECT
    deployment_commit_id, deployment_id, scope_id, env, finished, counted,
    failure_counted = 1 AND finished >= @from AS is_failure,
    -- successes seen so far, newest first, a failure shares its group with the next success after it
    SUM(counted) OVER (PARTITION BY scope_id, env ORDER BY finished DESC, counted ROWS UNBOUNDED PRECEDING) AS grp
  FROM prod_deployments
  WHERE counted = 1 OR failure_counted = 1
),
next_success AS (
  SELECT
    deployment_commit_id, deployment_id, finished, is_failure,
    MIN(CASE WHEN counted = 1 THEN finished END) OVER (PARTITION BY scope_id, env, grp) AS next_success
  FROM events
),
recovered AS (
  SELECT deployment_commit_id, deployment_id, finished, MIN(next_success) AS next_success
  FROM next_success
  WHERE is_failure = 1 AND next_success IS NOT NULL
  GROUP BY deployment_commit_id, deployment_id, finished
),
first_failed AS (
  SELECT
    r.*,
    -- one recovery per release, taken from its earliest failed row
    ROW_NUMBER() OVER (PARTITION BY r.deployment_id ORDER BY r.finished, r.deployment_commit_id) AS rn
  FROM recovered r
),
hours_raw AS (
  SELECT
    CASE @bucket
      WHEN 'month' THEN DATE_FORMAT(r.finished, '%Y-%m-01')
      ELSE DATE_FORMAT(r.finished - INTERVAL WEEKDAY(r.finished) DAY, '%Y-%m-%d')
    END AS period,
    TIMESTAMPDIFF(MINUTE, r.finished, r.next_success) / 60 AS h,
    0 AS incident
  FROM first_failed r
  WHERE r.rn = 1
  UNION ALL
  SELECT
    CASE @bucket
      WHEN 'month' THEN DATE_FORMAT(i.resolution_date, '%Y-%m-01')
      ELSE DATE_FORMAT(i.resolution_date - INTERVAL WEEKDAY(i.resolution_date) DAY, '%Y-%m-%d')
    END AS period,
    TIMESTAMPDIFF(MINUTE, i.created_date, i.resolution_date) / 60 AS h,
    1 AS incident
  FROM incidents i
  JOIN project_incident_deployment_relationships rel ON rel.id = i.id AND rel.project_name IN (@projects)
  WHERE i.created_date IS NOT NULL
    AND i.resolution_date >= @from
    AND i.resolution_date < @to
),
hours AS (
  SELECT h.period, h.h
  FROM hours_raw h
  CROSS JOIN native nt
  -- the CI branch keeps buckets on the CI rule, the incident branch keeps buckets on the incident rule
  WHERE h.incident = COALESCE(nt.since < CASE @bucket
    WHEN 'month' THEN h.period + INTERVAL 1 MONTH
    ELSE h.period + INTERVAL 7 DAY
  END, 0)
),
hours_ranked AS (
  SELECT period, h, ROW_NUMBER() OVER (PARTITION BY period ORDER BY h) AS rn, COUNT(*) OVER (PARTITION BY period) AS c
  FROM hours
),
recovery_stats AS (
  SELECT period, CAST(MAX(CASE WHEN rn = CEIL(c * 0.5) THEN h END) AS DOUBLE) AS p50
  FROM hours_ranked
  GROUP BY period
),
defect_deploys AS (
  SELECT
    cdc.finished_date AS finished,
    LOWER(cdc.environment) REGEXP @prod_pattern AS is_prod
  FROM cicd_deployment_commits cdc
  JOIN project_mapping pm ON pm.row_id = cdc.cicd_scope_id AND pm.`table` = 'cicd_scopes'
  WHERE pm.project_name IN (@projects)
    AND cdc.result = 'SUCCESS'
    AND cdc.finished_date >= @from - INTERVAL 14 DAY
    AND cdc.finished_date < @to
    AND (
      LOWER(cdc.environment) REGEXP @prod_pattern
      OR LOWER(cdc.environment) REGEXP 'stag|dev|qa|uat|test|demo'
    )
),
defects AS (
  SELECT DISTINCT i.id, i.created_date
  FROM issues i
  JOIN board_issues bi ON bi.issue_id = i.id
  JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'
  WHERE pm.project_name IN (@projects)
    AND (i.type IN ('BUG', 'INCIDENT') OR LOWER(COALESCE(i.original_type, '')) REGEXP '(^|[^a-z])(bug|bugs|defect|defects|incident|incidents)([^a-z]|$)')
    AND i.created_date >= @from
    AND i.created_date < @to
),
defect_events AS (
  SELECT finished AS at, 0 AS is_defect, CASE WHEN is_prod = 1 THEN finished END AS prod_at, CASE WHEN is_prod = 0 THEN finished END AS staging_at
  FROM defect_deploys
  UNION ALL
  SELECT created_date, 1, NULL, NULL
  FROM defects
),
defects_flagged AS (
  SELECT
    at AS created_date,
    is_defect,
    -- the newest deployment up to the defect decides, one at the same time counts
    COALESCE(MAX(prod_at) OVER (ORDER BY at, is_defect ROWS UNBOUNDED PRECEDING) >= at - INTERVAL 14 DAY, 0) AS after_prod,
    COALESCE(MAX(staging_at) OVER (ORDER BY at, is_defect ROWS UNBOUNDED PRECEDING) >= at - INTERVAL 14 DAY, 0) AS after_staging
  FROM defect_events
),
defect_stats AS (
  SELECT
    CASE @bucket
      WHEN 'month' THEN DATE_FORMAT(created_date, '%Y-%m-01')
      ELSE DATE_FORMAT(created_date - INTERVAL WEEKDAY(created_date) DAY, '%Y-%m-%d')
    END AS period,
    CAST(COALESCE(SUM(after_prod = 1), 0) AS SIGNED) AS defects_prod,
    CAST(COALESCE(SUM(after_prod = 0 AND after_staging = 1), 0) AS SIGNED) AS defects_staging
  FROM defects_flagged
  WHERE is_defect = 1
  GROUP BY 1
),
tracking AS (
  SELECT
    EXISTS (
      SELECT 1 FROM board_issues bi
      JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'
      JOIN issues i ON i.id = bi.issue_id
      WHERE pm.project_name IN (@projects) AND i.created_date < @to
    ) AS has_board,
    EXISTS (SELECT 1 FROM defect_deploys x WHERE x.is_prod = 1) AS has_prod
),
stats AS (
  -- each statistics step is read once here, a second read can fail with error 1146 when temporary memory is full
  SELECT period, deploys, failures, denominator, NULL AS prs_merged, NULL AS lead_p50, NULL AS recovery_p50, NULL AS defects_prod, NULL AS defects_staging
  FROM deploy_stats
  UNION ALL
  SELECT period, NULL, NULL, NULL, prs_merged, NULL, NULL, NULL, NULL
  FROM pr_stats
  UNION ALL
  SELECT period, NULL, NULL, NULL, NULL, p50, NULL, NULL, NULL
  FROM lead_stats
  UNION ALL
  SELECT period, NULL, NULL, NULL, NULL, NULL, p50, NULL, NULL
  FROM recovery_stats
  UNION ALL
  SELECT period, NULL, NULL, NULL, NULL, NULL, NULL, defects_prod, defects_staging
  FROM defect_stats
),
by_period AS (
  SELECT
    period,
    COALESCE(MAX(deploys), 0) AS deploys,
    COALESCE(MAX(failures), 0) AS failures,
    MAX(denominator) AS denominator,
    COALESCE(MAX(prs_merged), 0) AS prs_merged,
    MAX(lead_p50) AS lead_p50,
    MAX(recovery_p50) AS recovery_p50,
    COALESCE(MAX(defects_prod), 0) AS defects_prod,
    COALESCE(MAX(defects_staging), 0) AS defects_staging
  FROM stats
  GROUP BY period
)
SELECT
  p.period AS period,
  p.deploys AS deploys,
  p.failures AS failures,
  CAST(p.failures AS DOUBLE) / NULLIF(p.denominator, 0) AS change_failure_rate,
  p.lead_p50 AS lead_time_p50_h,
  p.recovery_p50 AS recovery_p50_h,
  p.prs_merged AS prs_merged,
  p.defects_prod AS defects_prod,
  p.defects_staging AS defects_staging,
  CAST(IF(t.has_board AND t.has_prod, p.defects_prod, NULL) AS DOUBLE) / NULLIF(p.prs_merged, 0) * 100 AS defects_prod_per100,
  CAST(IF(t.has_board, p.defects_staging, NULL) AS DOUBLE) / NULLIF(p.prs_merged, 0) * 100 AS defects_staging_per100
FROM by_period p
CROSS JOIN tracking t
ORDER BY p.period
