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
adopters AS (
  -- a scalar probe per author uses the user_email index, the column collation is case-insensitive
  SELECT a.email
  FROM authors a
  WHERE (
    SELECT 1 FROM ai_prompts ap
    WHERE ap.user_email = a.email
      AND ap.started_at >= @from
      AND ap.started_at < @to
    LIMIT 1
  ) IS NOT NULL
)
SELECT
  CAST((SELECT COUNT(*) FROM adopters) AS DOUBLE)
    / NULLIF((SELECT COUNT(*) FROM authors), 0) * 100 AS value,
  CAST((SELECT COUNT(*) FROM authors) AS SIGNED) AS n,
  CAST((SELECT COUNT(*) FROM adopters) AS DOUBLE) AS numerator,
  CAST((SELECT COUNT(*) FROM authors) AS DOUBLE) AS denominator
