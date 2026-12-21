WITH
-- include: sprint_commitment
,
churned AS (
  SELECT DISTINCT ch.sprint_id, ch.issue_id
  FROM changes ch
  WHERE ch.created_date > ch.st
    AND ch.created_date <= ch.en
    AND ch.in_to <> ch.in_from
)
SELECT
  CAST((SELECT COUNT(*) FROM churned) AS DOUBLE) / NULLIF((SELECT COUNT(*) FROM committed), 0) AS value,
  CAST((SELECT COUNT(*) FROM sp) AS SIGNED) AS n,
  CAST((SELECT COUNT(*) FROM churned) AS DOUBLE) AS numerator,
  CAST((SELECT COUNT(*) FROM committed) AS DOUBLE) AS denominator
