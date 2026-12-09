WITH
-- include: bots
,
-- include: merged_prs
,
authors AS (
  SELECT DISTINCT LOWER(c.author_email) AS email
  FROM merged_prs m
  JOIN pull_request_commits prc ON prc.pull_request_id = m.id
  JOIN commits c ON c.sha = prc.commit_sha
  WHERE m.author_id NOT IN (SELECT id FROM bots)
    AND c.author_email <> ''
    AND NOT (COALESCE(c.author_name, '') LIKE '%[bot]%' OR COALESCE(c.author_email, '') LIKE '%[bot]%')
),
prompt_users AS (
  SELECT DISTINCT LOWER(user_email) AS email
  FROM ai_prompts
  WHERE started_at >= @from
    AND started_at < @to
    AND user_email <> ''
)
SELECT
  CAST((SELECT COUNT(*) FROM authors a JOIN prompt_users u ON u.email = a.email) AS DOUBLE)
    / NULLIF((SELECT COUNT(*) FROM authors), 0) * 100 AS value,
  CAST((SELECT COUNT(*) FROM authors) AS SIGNED) AS n,
  CAST((SELECT COUNT(*) FROM authors a JOIN prompt_users u ON u.email = a.email) AS DOUBLE) AS numerator,
  CAST((SELECT COUNT(*) FROM authors) AS DOUBLE) AS denominator
