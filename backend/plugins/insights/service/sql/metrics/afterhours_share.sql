WITH project_commits AS (
  SELECT DISTINCT c.sha, c.authored_date + INTERVAL @utc_offset_s SECOND AS local_time
  FROM project_mapping pm
  JOIN repo_commits rc ON rc.repo_id = pm.row_id
  JOIN commits c ON c.sha = rc.commit_sha
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'repos'
    AND c.authored_date >= @from
    AND c.authored_date < @to
    AND NOT (COALESCE(c.author_name, '') LIKE '%[bot]%' OR COALESCE(c.author_email, '') LIKE '%[bot]%' OR COALESCE(c.author_email, '') REGEXP '^(project|group)_[0-9]+_bot')
),
flagged AS (
  SELECT HOUR(local_time) NOT BETWEEN 9 AND 17 OR DAYOFWEEK(local_time) IN (1, 7) AS after_hours
  FROM project_commits
)
SELECT
  CAST(COALESCE(SUM(after_hours), 0) AS DOUBLE) / NULLIF(COUNT(*), 0) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  CAST(COALESCE(SUM(after_hours), 0) AS DOUBLE) AS numerator,
  CAST(COUNT(*) AS DOUBLE) AS denominator
FROM flagged
