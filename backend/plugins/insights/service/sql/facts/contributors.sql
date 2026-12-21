WITH authors AS (
  SELECT DISTINCT LOWER(c.author_email) AS email
  FROM project_mapping pm
  JOIN repo_commits rc ON rc.repo_id = pm.row_id
  JOIN commits c ON c.sha = rc.commit_sha
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'repos'
    AND c.authored_date >= @from
    AND c.authored_date < @to
    AND c.author_email <> ''
    AND NOT (COALESCE(c.author_name, '') LIKE '%[bot]%' OR COALESCE(c.author_email, '') LIKE '%[bot]%' OR COALESCE(c.author_email, '') REGEXP '^(project|group)_[0-9]+_bot')
)
SELECT
  CAST(COUNT(*) AS DOUBLE) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM authors
