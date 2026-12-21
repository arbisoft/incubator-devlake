WITH
-- include: bots
,
-- include: merged_prs
,
large_prs AS (
  SELECT id, author_id, merged_date FROM merged_prs WHERE loc > 300
),
signals AS (
  SELECT
    l.id,
    MAX(c.type = 'REVIEW' AND c.account_id <> l.author_id AND c.account_id NOT LIKE '%:0' AND c.account_id NOT IN (SELECT id FROM bots)) AS has_review,
    MAX(c.type IN ('DIFF', 'NORMAL') AND c.account_id <> l.author_id AND c.account_id NOT LIKE '%:0' AND c.account_id NOT IN (SELECT id FROM bots)) AS has_comment,
    MAX(c.type = 'REVIEW' AND c.status IN ('COMMENTED', 'CHANGES_REQUESTED') AND c.account_id <> l.author_id AND c.account_id NOT LIKE '%:0' AND c.account_id NOT IN (SELECT id FROM bots)) AS has_review_comment
  FROM large_prs l
  JOIN pull_request_comments c ON c.pull_request_id = l.id AND c.created_date < l.merged_date
  GROUP BY l.id
)
SELECT
  CAST(COALESCE(SUM(s.has_review = 1 AND s.has_comment = 0 AND s.has_review_comment = 0), 0) AS DOUBLE) / NULLIF(COUNT(*), 0) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  CAST(COALESCE(SUM(s.has_review = 1 AND s.has_comment = 0 AND s.has_review_comment = 0), 0) AS DOUBLE) AS numerator,
  CAST(COUNT(*) AS DOUBLE) AS denominator
FROM large_prs l
LEFT JOIN signals s ON s.id = l.id
