WITH windows AS (
  SELECT 'current' AS win, @from AS w_from, @to AS w_to, 1 AS ord
  UNION ALL
  SELECT 'previous', @from - INTERVAL TIMESTAMPDIFF(SECOND, @from, @to) SECOND, @from, 2
)
SELECT
  w.win AS `window`,
  CAST(AVG(m.pr_coding_time) / 60 AS DOUBLE) AS coding_h,
  CAST(AVG(m.pr_pickup_time) / 60 AS DOUBLE) AS pickup_h,
  CAST(AVG(m.pr_review_time) / 60 AS DOUBLE) AS review_h,
  CAST(AVG(m.pr_deploy_time) / 60 AS DOUBLE) AS deploy_h,
  CAST(COUNT(DISTINCT m.id) AS SIGNED) AS n
FROM windows w
LEFT JOIN project_pr_metrics m
  ON m.project_name IN @projects
  AND m.pr_merged_date >= w.w_from
  AND m.pr_merged_date < w.w_to
GROUP BY w.win, w.ord
ORDER BY w.ord
