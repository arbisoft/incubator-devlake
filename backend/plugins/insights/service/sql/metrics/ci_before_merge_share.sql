WITH
-- include: merged_prs
,
ci_present AS (
  SELECT EXISTS (
    SELECT 1
    FROM project_mapping pm
    JOIN cicd_pipelines cp ON cp.cicd_scope_id = pm.row_id
    WHERE pm.project_name IN (@projects)
      AND pm.`table` = 'cicd_scopes'
      AND cp.is_child = 0
      AND cp.finished_date >= @from
      AND cp.finished_date < @to
  ) AS present
),
heads AS (
  SELECT
    m.id,
    m.merged_date,
    COALESCE(NULLIF(m.head_sha, ''), (
      SELECT prc.commit_sha
      FROM pull_request_commits prc
      WHERE prc.pull_request_id = m.id
      ORDER BY prc.commit_authored_date DESC, prc.commit_sha DESC
      LIMIT 1
    )) AS head_sha
  FROM merged_prs m
),
green AS (
  SELECT pc.commit_sha AS sha, MIN(CASE WHEN cp.result = 'SUCCESS' THEN cp.finished_date END) AS first_green
  FROM project_mapping pm
  JOIN cicd_pipelines cp ON cp.cicd_scope_id = pm.row_id
  JOIN cicd_pipeline_commits pc ON pc.pipeline_id = cp.id
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'cicd_scopes'
    AND cp.is_child = 0
    AND cp.finished_date >= @from - INTERVAL 30 DAY
    AND cp.finished_date < @to
  GROUP BY pc.commit_sha
)
SELECT
  CASE WHEN (SELECT present FROM ci_present) = 0 THEN NULL
    ELSE CAST(COALESCE(SUM(g.first_green <= h.merged_date), 0) AS DOUBLE) / NULLIF(COUNT(*), 0)
  END AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  CASE WHEN (SELECT present FROM ci_present) = 0 THEN NULL
    ELSE CAST(COALESCE(SUM(g.first_green <= h.merged_date), 0) AS DOUBLE)
  END AS numerator,
  CASE WHEN (SELECT present FROM ci_present) = 0 THEN NULL
    ELSE CAST(COUNT(*) AS DOUBLE)
  END AS denominator
FROM heads h
LEFT JOIN green g ON g.sha = h.head_sha
