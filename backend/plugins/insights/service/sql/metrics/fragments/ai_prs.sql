ai_prs AS (
  SELECT DISTINCT prc.pull_request_id AS id
  FROM pull_request_commits prc
  JOIN merged_prs ON merged_prs.id = prc.pull_request_id
  JOIN ai_commits ac ON ac.commit_sha = prc.commit_sha
)
