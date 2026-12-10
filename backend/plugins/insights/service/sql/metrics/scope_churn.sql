WITH project_issues AS (
  SELECT DISTINCT bi.issue_id AS id
  FROM board_issues bi
  JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'
  WHERE pm.project_name IN (@projects)
),
sp AS (
  SELECT DISTINCT s.id, s.started_date AS st, COALESCE(s.completed_date, s.ended_date) AS en
  FROM sprints s
  JOIN board_sprints bs ON bs.sprint_id = s.id
  JOIN project_mapping pm ON pm.row_id = bs.board_id AND pm.`table` = 'boards'
  WHERE pm.project_name IN (@projects)
    AND s.started_date IS NOT NULL
    AND COALESCE(s.completed_date, s.ended_date) >= @from
    AND COALESCE(s.completed_date, s.ended_date) < @to
),
sprint_changes AS (
  -- read once, DISTINCT keeps it materialized (c.id is unique, so no rows are dropped)
  SELECT DISTINCT c.id, c.issue_id, c.created_date, c.original_to_value, c.original_from_value
  FROM issue_changelogs c
  JOIN project_issues pi ON pi.id = c.issue_id
  WHERE c.field_name = 'Sprint'
),
changes AS (
  SELECT
    sp.id AS sprint_id, sp.st, sp.en, c.id AS change_id, c.issue_id, c.created_date,
    FIND_IN_SET(sp.id, REPLACE(c.original_to_value, ' ', '')) > 0 AS in_to,
    FIND_IN_SET(sp.id, REPLACE(c.original_from_value, ' ', '')) > 0 AS in_from
  FROM sp
  JOIN sprint_changes c
    ON (FIND_IN_SET(sp.id, REPLACE(c.original_to_value, ' ', '')) > 0
      OR FIND_IN_SET(sp.id, REPLACE(c.original_from_value, ' ', '')) > 0)
),
last_before_start AS (
  SELECT sprint_id, issue_id, in_to
  FROM (
    SELECT
      ch.sprint_id, ch.issue_id, ch.in_to,
      ROW_NUMBER() OVER (PARTITION BY ch.sprint_id, ch.issue_id ORDER BY ch.created_date DESC, ch.change_id DESC) AS rn
    FROM changes ch
    WHERE ch.created_date <= ch.st
  ) ranked
  WHERE rn = 1
),
changed_issues AS (
  SELECT DISTINCT issue_id FROM sprint_changes
),
committed AS (
  SELECT sprint_id, issue_id FROM last_before_start WHERE in_to = 1
  UNION
  SELECT si.sprint_id, si.issue_id
  FROM sprint_issues si
  JOIN sp ON sp.id = si.sprint_id
  LEFT JOIN changed_issues ci ON ci.issue_id = si.issue_id
  WHERE ci.issue_id IS NULL
),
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
