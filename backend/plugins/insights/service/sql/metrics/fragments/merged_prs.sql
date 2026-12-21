merged_prs AS (
  SELECT
    p.id,
    p.author_id,
    p.head_commit_sha AS head_sha,
    p.merged_date,
    p.created_date,
    p.additions + p.deletions AS loc,
    p.id LIKE 'github:%' AS is_github
  FROM pull_requests p
  JOIN project_mapping pm ON pm.row_id = p.base_repo_id AND pm.`table` = 'repos'
  WHERE pm.project_name IN (@projects)
    AND p.merged_date >= @from
    AND p.merged_date < @to
)
