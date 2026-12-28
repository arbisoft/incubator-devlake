WITH
-- include: bots
,
-- include: merged_prs
,
authors AS (
  SELECT DISTINCT LOWER(prc.commit_author_email) AS email
  FROM merged_prs m
  JOIN pull_request_commits prc ON prc.pull_request_id = m.id
  WHERE m.author_id NOT IN (SELECT id FROM bots)
    AND prc.commit_author_email <> ''
    AND NOT (
      COALESCE(prc.commit_author_name, '') LIKE '%[bot]%'
      OR COALESCE(prc.commit_author_email, '') LIKE '%[bot]%'
      OR COALESCE(prc.commit_author_email, '') REGEXP '^(project|group)_[0-9]+_bot'
    )
),
prompt_users AS (
  SELECT DISTINCT LOWER(user_email) AS email
  FROM ai_prompts
  WHERE started_at >= @from
    AND started_at < @to
    AND user_email <> ''
),
adopters AS (
  SELECT a.email
  FROM authors a
  JOIN prompt_users u ON u.email = a.email
)
SELECT
  CAST((SELECT COUNT(*) FROM adopters) AS DOUBLE)
    / NULLIF((SELECT COUNT(*) FROM authors), 0) * 100 AS value,
  CAST((SELECT COUNT(*) FROM authors) AS SIGNED) AS n,
  CAST((SELECT COUNT(*) FROM adopters) AS DOUBLE) AS numerator,
  CAST((SELECT COUNT(*) FROM authors) AS DOUBLE) AS denominator
