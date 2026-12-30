WITH
-- include: bots
,
-- include: merged_prs
,
-- include: direct_pushes
,
approvals AS (
  SELECT m.id, COUNT(DISTINCT c.account_id) AS approvers
  FROM merged_prs m
  JOIN pull_request_comments c ON c.pull_request_id = m.id
  WHERE c.type = 'REVIEW'
    AND c.status = 'APPROVED'
    AND c.created_date < m.merged_date
    AND c.account_id <> m.author_id
    AND c.account_id NOT LIKE '%:0'
    AND c.account_id NOT IN (SELECT id FROM bots)
  GROUP BY m.id
),
merged AS (
  SELECT
    COUNT(*) AS prs,
    COALESCE(SUM(COALESCE(a.approvers, 0) = 0), 0) AS unapproved,
    AVG(COALESCE(a.approvers, 0)) AS mean_approvers
  FROM merged_prs m
  LEFT JOIN approvals a ON a.id = m.id
)
SELECT
  CAST(direct_pushes.direct AS SIGNED) AS direct_pushes,
  CAST(merged.prs AS SIGNED) AS merged_prs,
  CAST(merged.unapproved AS SIGNED) AS merged_without_approval,
  CAST(merged.mean_approvers AS DOUBLE) AS mean_approvers
FROM direct_pushes
CROSS JOIN merged
