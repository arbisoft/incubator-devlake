WITH project_commits AS (
  SELECT DISTINCT c.sha, LOWER(c.author_email) AS email
  FROM project_mapping pm
  JOIN repo_commits rc ON rc.repo_id = pm.row_id
  JOIN commits c ON c.sha = rc.commit_sha
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'repos'
    AND c.authored_date >= @from
    AND c.authored_date < @to
    AND c.author_email <> ''
    AND NOT (COALESCE(c.author_name, '') LIKE '%[bot]%' OR COALESCE(c.author_email, '') LIKE '%[bot]%' OR COALESCE(c.author_email, '') REGEXP '^(project|group)_[0-9]+_bot')
),
per_author AS (
  SELECT email, COUNT(*) AS commits
  FROM project_commits
  GROUP BY email
),
running AS (
  SELECT
    commits,
    SUM(commits) OVER (ORDER BY commits DESC ROWS UNBOUNDED PRECEDING) AS cumulative,
    SUM(commits) OVER () AS total,
    COUNT(*) OVER () AS authors
  FROM per_author
)
SELECT
  CAST(SUM(cumulative - commits < total / 2) AS DOUBLE) / NULLIF(MAX(authors), 0) AS value,
  CAST(COALESCE(MAX(total), 0) AS SIGNED) AS n,
  CAST(COALESCE(SUM(cumulative - commits < total / 2), 0) AS DOUBLE) AS numerator,
  CAST(COALESCE(MAX(authors), 0) AS DOUBLE) AS denominator
FROM running
