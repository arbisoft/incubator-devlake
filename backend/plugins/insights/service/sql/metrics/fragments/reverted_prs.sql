reverted AS (
  -- a revert title may carry the pull request's own number, as Bitbucket and squash merges write it
  SELECT m.id
  FROM merged_prs m
  JOIN pull_requests p ON p.id = m.id
  JOIN revert_prs rv ON rv.by_title = 1 AND rv.repo_id = p.base_repo_id AND rv.title IN (
    CONCAT('Revert "', p.title, '"'),
    CONCAT('Revert "', p.title, ' (#', p.pull_request_key, ')"'),
    CONCAT('Revert "', p.title, ' (pull request #', p.pull_request_key, ')"')
  )
  WHERE p.title <> ''
  GROUP BY m.id
  HAVING MAX(rv.merged_date > m.merged_date) = 1
)
