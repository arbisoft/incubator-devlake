WITH
-- include: sprint_commitment
,
churned AS (
  SELECT DISTINCT ch.sprint_id, ch.issue_id
  FROM changes ch
  WHERE ch.created_date > ch.st
    AND ch.created_date <= ch.en
    AND ch.in_to <> ch.in_from
  UNION
  -- Jira writes no Sprint changelog for a sprint set at creation
  SELECT sp.id, si.issue_id
  FROM sprint_issues si
  JOIN sp ON sp.id = si.sprint_id
  JOIN issues i ON i.id = si.issue_id
  WHERE i.created_date > sp.st
    AND i.created_date <= sp.en
    AND EXISTS (SELECT 1 FROM project_issues pi WHERE pi.id = si.issue_id)
    AND NOT EXISTS (SELECT 1 FROM sprint_changes sc WHERE sc.issue_id = si.issue_id)
  UNION
  -- in the sprint before its first changelog, so set at creation
  SELECT fa.sprint_id, fa.issue_id
  FROM first_after_start fa
  JOIN sp ON sp.id = fa.sprint_id
  JOIN issues i ON i.id = fa.issue_id
  LEFT JOIN last_before_start lb ON lb.sprint_id = fa.sprint_id AND lb.issue_id = fa.issue_id
  WHERE fa.in_from = 1
    AND lb.issue_id IS NULL
    AND i.created_date > sp.st
    AND i.created_date <= sp.en
)
SELECT
  CAST((SELECT COUNT(*) FROM churned) AS DOUBLE) / NULLIF((SELECT COUNT(*) FROM committed), 0) AS value,
  CAST((SELECT COUNT(*) FROM sp) AS SIGNED) AS n,
  CAST((SELECT COUNT(*) FROM churned) AS DOUBLE) AS numerator,
  CAST((SELECT COUNT(*) FROM committed) AS DOUBLE) AS denominator
