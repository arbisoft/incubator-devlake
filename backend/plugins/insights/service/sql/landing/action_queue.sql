WITH
-- include: bots
,
-- include: status_lists
,
-- include: prod_deployments
,
-- include: merged_prs
,
-- include: ai_prs
,
incident_deploys AS (
  SELECT id, title, url, created_date, resolution_date, scope_id, env
  FROM (
    SELECT
      i.id, i.title, i.url, i.created_date, i.resolution_date, cdc.cicd_scope_id AS scope_id, LOWER(cdc.environment) AS env,
      ROW_NUMBER() OVER (PARTITION BY i.id ORDER BY cdc.finished_date DESC, cdc.id DESC) AS rn
    FROM incidents i
    JOIN project_incident_deployment_relationships rel ON rel.id = i.id AND rel.project_name IN (@projects)
    -- read past the window, an unresolved incident stays listed however old its deployment is
    JOIN cicd_deployment_commits cdc ON cdc.cicd_deployment_id = rel.deployment_id
    JOIN project_mapping pm ON pm.row_id = cdc.cicd_scope_id AND pm.`table` = 'cicd_scopes' AND pm.project_name IN (@projects)
    WHERE i.created_date IS NOT NULL
      AND i.created_date <= @now
      AND cdc.finished_date < @to
      AND LOWER(cdc.environment) REGEXP @prod_pattern
  ) x
  WHERE rn = 1
),
-- include: incident_links
,
-- include: failed_deployments
,
open_prs AS (
  SELECT
    p.id, p.title, p.url, p.author_name, p.author_id, p.created_date,
    p.additions + p.deletions AS loc,
    CAST(TIMESTAMPDIFF(MINUTE, p.created_date, @now) AS DOUBLE) / 60 AS open_h
  FROM pull_requests p
  JOIN project_mapping pm ON pm.row_id = p.base_repo_id AND pm.`table` = 'repos'
  WHERE pm.project_name IN (@projects)
    AND p.status = 'OPEN'
    AND p.is_draft = 0
    AND p.created_date <= @now - INTERVAL 8 HOUR
    AND p.author_id NOT IN (SELECT id FROM bots)
    AND NOT EXISTS (
      SELECT 1
      FROM pull_request_comments c
      WHERE c.pull_request_id = p.id
        AND c.type = 'REVIEW'
        AND c.created_date < @now
        AND c.account_id <> p.author_id
        AND c.account_id NOT LIKE '%:0'
        AND c.account_id NOT IN (SELECT id FROM bots)
    )
),
reviewed AS (
  SELECT DISTINCT m.id
  FROM merged_prs m
  JOIN pull_request_comments c ON c.pull_request_id = m.id
  WHERE c.type = 'REVIEW'
    AND c.created_date < m.merged_date
    AND c.account_id <> m.author_id
    AND c.account_id NOT LIKE '%:0'
    AND c.account_id NOT IN (SELECT id FROM bots)
),
-- include: first_review
,
recent_merged AS (
  SELECT
    m.id,
    COALESCE(NULLIF(m.head_sha, ''), (
      SELECT prc.commit_sha
      FROM pull_request_commits prc
      WHERE prc.pull_request_id = m.id
      ORDER BY prc.commit_authored_date DESC, prc.commit_sha DESC
      LIMIT 1
    )) AS head_sha,
    m.merged_date
  FROM merged_prs m
  WHERE m.merged_date >= @now - INTERVAL 7 DAY
),
ci_runs AS (
  SELECT
    cp.id, cp.cicd_scope_id AS scope_id, cp.result, cp.finished_date,
    -- these tools name every run uniquely, so their runs are grouped by CI scope
    CASE WHEN SUBSTRING_INDEX(cp.id, ':', 1) IN ('gitlab', 'jenkins', 'bitbucket', 'bamboo') THEN '' ELSE cp.name END AS workflow
  FROM project_mapping pm
  JOIN cicd_pipelines cp ON cp.cicd_scope_id = pm.row_id
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'cicd_scopes'
    AND cp.is_child = 0
    AND cp.finished_date >= @now - INTERVAL 40 DAY
    AND cp.finished_date < @now
    AND cp.result IN ('SUCCESS', 'FAILURE')
    AND LOWER(COALESCE(NULLIF(cp.original_result, ''), cp.original_status, '')) NOT IN ('cancelled', 'canceled', 'aborted', 'stopped')
),
project_runs AS (
  SELECT DISTINCT pc.commit_sha AS sha, cr.id AS pipeline_id, cr.scope_id, cr.workflow, cr.result, cr.finished_date
  FROM ci_runs cr
  JOIN cicd_pipeline_commits pc ON pc.pipeline_id = cr.id
),
head_runs AS (
  SELECT
    r.id,
    pr.result,
    ROW_NUMBER() OVER (PARTITION BY r.id, pr.scope_id, pr.workflow ORDER BY pr.finished_date DESC, pr.pipeline_id DESC) AS rn
  FROM recent_merged r
  JOIN project_runs pr ON pr.sha = r.head_sha
  WHERE pr.finished_date <= r.merged_date
),
red_heads AS (
  SELECT DISTINCT id
  FROM head_runs
  WHERE rn = 1 AND result = 'FAILURE'
),
rework AS (
  SELECT
    f.id,
    CAST(SUM(prc.commit_authored_date > f.first_at) AS SIGNED) AS reworked,
    CAST(COUNT(*) AS SIGNED) AS commits
  FROM first_review f
  JOIN ai_prs a ON a.id = f.id
  JOIN merged_prs m ON m.id = f.id
  JOIN pull_request_commits prc ON prc.pull_request_id = f.id
  WHERE m.merged_date >= @now - INTERVAL 28 DAY
    AND COALESCE(prc.commit_author_name, '') NOT LIKE '%[bot]%'
    AND COALESCE(prc.commit_author_email, '') NOT LIKE '%[bot]%'
    AND COALESCE(prc.commit_author_email, '') NOT REGEXP '^(project|group)_[0-9]+_bot'
  GROUP BY f.id
  HAVING SUM(prc.commit_authored_date > f.first_at) > 0
),
pipeline_runs AS (
  SELECT
    scope_id, workflow, result,
    ROW_NUMBER() OVER (PARTITION BY scope_id, workflow ORDER BY finished_date DESC, id DESC) AS rn
  FROM ci_runs
  WHERE finished_date >= @now - INTERVAL 7 DAY
),
failing AS (
  SELECT
    scope_id,
    workflow,
    CAST(SUM(result = 'FAILURE') AS SIGNED) AS failed,
    CAST(COUNT(*) AS SIGNED) AS total,
    MAX(CASE WHEN rn = 1 THEN result = 'FAILURE' END) AS last_failed
  FROM pipeline_runs
  GROUP BY scope_id, workflow
  HAVING COUNT(*) >= 3 AND SUM(result = 'FAILURE') * 10 >= COUNT(*)
),
aging AS (
  SELECT
    i.id, i.issue_key, i.title, i.url, i.assignee_name, i.created_date,
    COALESCE(MAX(CASE WHEN LOWER(c.field_name) = 'status' THEN c.created_date END), i.created_date) AS touched
  FROM issues i
  JOIN board_issues bi ON bi.issue_id = i.id
  JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'
  LEFT JOIN issue_changelogs c ON c.issue_id = i.id
  WHERE pm.project_name IN (@projects)
    AND i.created_date IS NOT NULL
    AND LOWER(TRIM(i.original_status)) IN (SELECT name FROM in_progress_names)
  GROUP BY i.id, i.issue_key, i.title, i.url, i.assignee_name, i.created_date
),
aging_days AS (
  SELECT
    a.*,
    CAST(TIMESTAMPDIFF(MINUTE, a.created_date, @now) AS DOUBLE) / 1440 AS age_d,
    CAST(TIMESTAMPDIFF(MINUTE, a.touched, @now) AS DOUBLE) / 1440 AS untouched_d
  FROM aging a
),
per_author AS (
  SELECT rc.repo_id, LOWER(c.author_email) AS email, MAX(c.author_name) AS author_name, COUNT(*) AS commits
  FROM project_mapping pm
  JOIN repo_commits rc ON rc.repo_id = pm.row_id
  JOIN commits c ON c.sha = rc.commit_sha
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'repos'
    AND c.authored_date >= @from
    AND c.authored_date < @to
    AND c.author_email <> ''
    AND NOT (COALESCE(c.author_name, '') LIKE '%[bot]%' OR COALESCE(c.author_email, '') LIKE '%[bot]%' OR COALESCE(c.author_email, '') REGEXP '^(project|group)_[0-9]+_bot')
  GROUP BY rc.repo_id, LOWER(c.author_email)
),
per_repo AS (
  SELECT
    repo_id,
    SUM(commits) AS total,
    MAX(commits) AS top_commits
  FROM per_author
  GROUP BY repo_id
),
top_author AS (
  SELECT repo_id, author_name, commits,
    ROW_NUMBER() OVER (PARTITION BY repo_id ORDER BY commits DESC, email) AS rn
  FROM per_author
),
dominant AS (
  SELECT r.repo_id, r.total, r.top_commits, t.author_name
  FROM per_repo r
  JOIN top_author t ON t.repo_id = r.repo_id AND t.rn = 1
  WHERE r.total >= 20 AND r.top_commits * 5 >= r.total * 4
),
latest_deploy AS (
  SELECT
    d.*,
    ROW_NUMBER() OVER (PARTITION BY d.scope_id, d.env ORDER BY d.finished DESC, d.deployment_commit_id DESC) AS rn
  FROM prod_deployments d
  WHERE d.counted = 1 OR d.failure_counted = 1
),
deploy_events AS (
  SELECT
    deployment_commit_id, deployment_id, scope_id, env, finished, counted,
    failure_counted = 1 AND finished >= @now - INTERVAL 7 DAY AS is_failure,
    -- successes seen so far, newest first, a failure shares its group with the next success after it
    SUM(counted) OVER (PARTITION BY scope_id, env ORDER BY finished DESC, counted ROWS UNBOUNDED PRECEDING) AS grp
  FROM prod_deployments
  WHERE counted = 1 OR failure_counted = 1
),
deploy_next AS (
  SELECT
    deployment_commit_id, deployment_id, scope_id, env, finished, is_failure,
    MIN(CASE WHEN counted = 1 THEN finished END) OVER (PARTITION BY scope_id, env, grp) AS next_success
  FROM deploy_events
),
recovered AS (
  SELECT deployment_commit_id, deployment_id, scope_id, env, finished, MIN(next_success) AS next_success
  FROM deploy_next
  WHERE is_failure = 1 AND next_success IS NOT NULL
  GROUP BY deployment_commit_id, deployment_id, scope_id, env, finished
),
items AS (
  SELECT
    'pr_awaiting_review' AS type, 'flow' AS axis,
    CASE WHEN o.open_h >= 72 THEN 1 WHEN o.open_h >= 24 THEN 2 ELSE 3 END AS severity,
    o.id AS entity_id, COALESCE(o.title, '') AS title, COALESCE(o.url, '') AS url,
    o.open_h / 24 AS age_days, COALESCE(o.author_name, '') AS owner, o.open_h AS hours,
    CAST(o.loc AS SIGNED) AS line_count, CAST(NULL AS SIGNED) AS failed, CAST(NULL AS SIGNED) AS total, CAST(NULL AS DOUBLE) AS share
  FROM open_prs o
  UNION ALL
  SELECT
    'aging_work_item', 'flow',
    CASE WHEN a.age_d >= 30 AND a.untouched_d >= 14 THEN 1 WHEN a.untouched_d >= 14 THEN 2 ELSE 3 END,
    a.id, TRIM(CONCAT(COALESCE(a.issue_key, ''), ' ', COALESCE(a.title, ''))), COALESCE(a.url, ''),
    a.age_d, COALESCE(a.assignee_name, ''), a.untouched_d * 24,
    NULL, NULL, NULL, NULL
  FROM aging_days a
  WHERE a.untouched_d >= 7
  UNION ALL
  SELECT
    'failing_pipeline', 'ci_health',
    CASE WHEN f.failed * 2 >= f.total AND f.last_failed = 1 THEN 1 WHEN f.failed * 4 >= f.total THEN 2 ELSE 3 END,
    CONCAT(f.scope_id, '/', f.workflow), COALESCE(NULLIF(f.workflow, ''), s.name, f.scope_id), '',
    NULL, '', NULL,
    NULL, f.failed, f.total, CAST(f.failed AS DOUBLE) / f.total
  FROM failing f
  LEFT JOIN cicd_scopes s ON s.id = f.scope_id
  UNION ALL
  SELECT
    'merged_without_review', 'ci_health',
    CASE WHEN m.loc > 400 THEN 1 WHEN m.loc > 100 THEN 2 ELSE 3 END,
    m.id, COALESCE(p.title, ''), COALESCE(p.url, ''),
    CAST(TIMESTAMPDIFF(MINUTE, m.merged_date, @now) AS DOUBLE) / 1440, COALESCE(p.author_name, ''), NULL,
    m.loc, NULL, NULL, NULL
  FROM merged_prs m
  JOIN pull_requests p ON p.id = m.id
  LEFT JOIN reviewed r ON r.id = m.id
  WHERE m.merged_date >= @now - INTERVAL 7 DAY
    AND r.id IS NULL
    AND m.author_id NOT IN (SELECT id FROM bots)
  UNION ALL
  SELECT
    'merged_with_red_ci', 'ci_health',
    CASE WHEN dc.deployment_commit_id IS NOT NULL THEN 1 ELSE 2 END,
    m.id, COALESCE(p.title, ''), COALESCE(p.url, ''),
    CAST(TIMESTAMPDIFF(MINUTE, m.merged_date, @now) AS DOUBLE) / 1440, COALESCE(p.author_name, ''), NULL,
    NULL, NULL, NULL, NULL
  FROM merged_prs m
  JOIN red_heads g ON g.id = m.id
  JOIN pull_requests p ON p.id = m.id
  LEFT JOIN project_pr_metrics pr ON pr.id = m.id AND pr.project_name IN (@projects)
  LEFT JOIN (
    SELECT DISTINCT deployment_commit_id FROM prod_deployments WHERE counted = 1
  ) dc ON dc.deployment_commit_id = pr.deployment_commit_id
  WHERE m.merged_date >= @now - INTERVAL 7 DAY
  UNION ALL
  SELECT
    'ai_pr_reworked', 'ai_leverage', 2,
    m.id, COALESCE(p.title, ''), COALESCE(p.url, ''),
    CAST(TIMESTAMPDIFF(MINUTE, m.merged_date, @now) AS DOUBLE) / 1440, COALESCE(p.author_name, ''), NULL,
    NULL, NULL, NULL, CAST(w.reworked AS DOUBLE) / w.commits
  FROM rework w
  JOIN merged_prs m ON m.id = w.id
  JOIN pull_requests p ON p.id = m.id
  UNION ALL
  SELECT
    'dominant_author', 'quality',
    CASE WHEN d.top_commits * 10 >= d.total * 9 THEN 2 ELSE 3 END,
    d.repo_id, COALESCE(r.name, ''), '',
    NULL, COALESCE(d.author_name, ''), NULL,
    NULL, NULL, d.total, CAST(d.top_commits AS DOUBLE) / d.total
  FROM dominant d
  LEFT JOIN repos r ON r.id = d.repo_id
  UNION ALL
  SELECT
    'open_failed_deployment', 'stability',
    CASE WHEN TIMESTAMPDIFF(MINUTE, l.finished, @now) >= 60 THEN 1 ELSE 2 END,
    l.deployment_commit_id, CONCAT(l.env, ' · ', COALESCE(s.name, l.scope_id)), '',
    CAST(TIMESTAMPDIFF(MINUTE, l.finished, @now) AS DOUBLE) / 1440, '', CAST(TIMESTAMPDIFF(MINUTE, l.finished, @now) AS DOUBLE) / 60,
    NULL, NULL, NULL, NULL
  FROM latest_deploy l
  CROSS JOIN native nt
  LEFT JOIN cicd_scopes s ON s.id = l.scope_id
  WHERE nt.c = 0 AND l.rn = 1 AND l.failure_counted = 1
  UNION ALL
  SELECT
    'open_failed_deployment', 'stability',
    CASE WHEN TIMESTAMPDIFF(MINUTE, n.created_date, @now) >= 60 THEN 1 ELSE 2 END,
    n.id, CONCAT(COALESCE(NULLIF(n.title, ''), n.id), ' · ', n.env), COALESCE(n.url, ''),
    CAST(TIMESTAMPDIFF(MINUTE, n.created_date, @now) AS DOUBLE) / 1440, '', CAST(TIMESTAMPDIFF(MINUTE, n.created_date, @now) AS DOUBLE) / 60,
    NULL, NULL, NULL, NULL
  FROM incident_deploys n
  CROSS JOIN native nt
  WHERE nt.c > 0 AND (n.resolution_date IS NULL OR n.resolution_date > @now)
  UNION ALL
  SELECT
    'recovered_failed_deployment', 'stability', 3,
    CONCAT(r.scope_id, '/', r.env), CONCAT(r.env, ' · ', COALESCE(s.name, r.scope_id)), '',
    CAST(TIMESTAMPDIFF(MINUTE, MAX(r.finished), @now) AS DOUBLE) / 1440, '',
    CAST(MAX(TIMESTAMPDIFF(MINUTE, r.finished, r.next_success)) AS DOUBLE) / 60,
    NULL, CAST(COUNT(DISTINCT r.deployment_id) AS SIGNED), NULL, NULL
  FROM recovered r
  CROSS JOIN native nt
  LEFT JOIN cicd_scopes s ON s.id = r.scope_id
  WHERE nt.c = 0
  GROUP BY r.scope_id, r.env, s.name
  UNION ALL
  SELECT
    'recovered_failed_deployment', 'stability', 3,
    CONCAT(n.scope_id, '/', n.env), CONCAT(n.env, ' · ', COALESCE(s.name, n.scope_id)), '',
    CAST(TIMESTAMPDIFF(MINUTE, MAX(n.created_date), @now) AS DOUBLE) / 1440, '',
    CAST(MAX(TIMESTAMPDIFF(MINUTE, n.created_date, n.resolution_date)) AS DOUBLE) / 60,
    NULL, CAST(COUNT(*) AS SIGNED), NULL, NULL
  FROM incident_deploys n
  CROSS JOIN native nt
  LEFT JOIN cicd_scopes s ON s.id = n.scope_id
  WHERE nt.c > 0
    AND n.resolution_date >= @now - INTERVAL 7 DAY
    AND n.resolution_date <= @now
  GROUP BY n.scope_id, n.env, s.name
  UNION ALL
  SELECT
    'ai_pr_failed_deployment', 'ai_leverage', 2,
    m.id, COALESCE(p.title, ''), COALESCE(p.url, ''),
    CAST(TIMESTAMPDIFF(MINUTE, m.merged_date, @now) AS DOUBLE) / 1440, COALESCE(p.author_name, ''), NULL,
    NULL, NULL, NULL, NULL
  FROM merged_prs m
  JOIN ai_prs a ON a.id = m.id
  JOIN pull_requests p ON p.id = m.id
  JOIN project_pr_metrics pr ON pr.id = m.id AND pr.project_name IN (@projects)
  WHERE m.merged_date >= @now - INTERVAL 28 DAY
    AND pr.deployment_commit_id IN (SELECT deployment_commit_id FROM failed_deployments)
),
counted AS (
  SELECT
    i.*,
    CAST(SUM(i.severity = 1) OVER () AS SIGNED) AS urgent,
    CAST(SUM(i.axis = 'flow') OVER () AS SIGNED) AS flow_count,
    CAST(SUM(i.axis = 'quality') OVER () AS SIGNED) AS quality_count,
    CAST(SUM(i.axis = 'stability') OVER () AS SIGNED) AS stability_count,
    CAST(SUM(i.axis = 'ci_health') OVER () AS SIGNED) AS ci_health_count,
    CAST(SUM(i.axis = 'ai_leverage') OVER () AS SIGNED) AS ai_leverage_count
  FROM items i
)
SELECT
  c.type, c.axis, CAST(c.severity AS SIGNED) AS severity, c.entity_id, c.title, c.url,
  CAST(c.age_days AS DOUBLE) AS age_days, c.owner, CAST(c.hours AS DOUBLE) AS hours,
  c.line_count AS `lines`, c.failed, c.total, CAST(c.share AS DOUBLE) AS share,
  CAST(COUNT(*) OVER () AS SIGNED) AS items_total,
  c.urgent, c.flow_count, c.quality_count, c.stability_count, c.ci_health_count, c.ai_leverage_count
FROM counted c
WHERE @axis = 'all' OR c.axis = @axis
ORDER BY c.severity, COALESCE(c.age_days, 0) DESC, c.type, c.entity_id
LIMIT @limit OFFSET @offset
