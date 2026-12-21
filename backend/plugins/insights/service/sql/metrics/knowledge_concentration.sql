WITH per_author AS (
  SELECT rc.repo_id, LOWER(c.author_email) AS email, COUNT(*) AS commits
  FROM project_mapping pm
  JOIN repo_commits rc ON rc.repo_id = pm.row_id
  JOIN commits c ON c.sha = rc.commit_sha
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'repos'
    AND c.authored_date >= @from
    AND c.authored_date < @to
    AND c.author_email <> ''
    AND NOT (COALESCE(c.author_name, '') LIKE '%[bot]%' OR COALESCE(c.author_email, '') LIKE '%[bot]%' OR COALESCE(c.author_email, '') REGEXP '^(project|group)_[0-9]+_bot')
  GROUP BY rc.repo_id, LOWER(c.author_email)
),
per_repo AS (
  SELECT repo_id, MAX(commits) / SUM(commits) AS top_share
  FROM per_author
  GROUP BY repo_id
)
SELECT
  CAST(COALESCE(SUM(top_share > 0.5), 0) AS DOUBLE) / NULLIF(COUNT(*), 0) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  CAST(COALESCE(SUM(top_share > 0.5), 0) AS DOUBLE) AS numerator,
  CAST(COUNT(*) AS DOUBLE) AS denominator
FROM per_repo
