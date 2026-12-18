WITH
-- include: bots
,
-- include: merged_prs
,
-- include: first_human_review
,
shares AS (
  SELECT
    TIMESTAMPDIFF(SECOND, ppm.first_commit_authored_date, m.merged_date) AS cycle_s,
    GREATEST(0, TIMESTAMPDIFF(SECOND, ppm.first_commit_authored_date, m.created_date))
      + CASE WHEN f.first_at IS NULL THEN 0 ELSE GREATEST(0, TIMESTAMPDIFF(SECOND, f.first_at, m.merged_date)) END AS active_s
  FROM merged_prs m
  JOIN project_pr_metrics ppm ON ppm.id = m.id AND ppm.project_name IN (@projects)
  LEFT JOIN first_human_review f ON f.id = m.id
  WHERE ppm.first_commit_authored_date < m.merged_date
)
SELECT
  AVG(LEAST(active_s, cycle_s) / cycle_s * 100) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM shares
WHERE cycle_s > 0
