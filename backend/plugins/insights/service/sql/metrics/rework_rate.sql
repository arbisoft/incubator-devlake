WITH
-- include: bots
,
-- include: merged_prs
,
-- include: first_review
SELECT
  CAST(COALESCE(SUM(prc.commit_authored_date > f.first_at), 0) AS DOUBLE) / NULLIF(COUNT(*), 0) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  CAST(COALESCE(SUM(prc.commit_authored_date > f.first_at), 0) AS DOUBLE) AS numerator,
  CAST(COUNT(*) AS DOUBLE) AS denominator
FROM first_review f
JOIN pull_request_commits prc ON prc.pull_request_id = f.id
WHERE COALESCE(prc.commit_author_name, '') NOT LIKE '%[bot]%'
  AND COALESCE(prc.commit_author_email, '') NOT LIKE '%[bot]%'
  AND COALESCE(prc.commit_author_email, '') NOT REGEXP '^(project|group)_[0-9]+_bot'
