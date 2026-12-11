isa_issues AS (
  SELECT i.id, bi.board_id, i.created_date, i.assignee_id, i.original_status
  FROM issues i
  JOIN board_issues bi ON bi.issue_id = i.id
  JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'
  WHERE pm.project_name IN (@projects)
    AND i.created_date <= @to
),
isa_last_before AS (
  SELECT issue_id, field_name, original_to_value AS val
  FROM (
    SELECT
      c.issue_id, c.field_name, c.original_to_value,
      ROW_NUMBER() OVER (PARTITION BY c.issue_id, c.field_name ORDER BY c.created_date DESC, c.id DESC) AS rn
    FROM issue_changelogs c
    WHERE c.field_name IN ('status', 'assignee')
      AND c.created_date <= @to
      AND c.issue_id IN (SELECT id FROM isa_issues)
  ) ranked
  WHERE rn = 1
),
isa_first_after AS (
  SELECT issue_id, field_name, val
  FROM (
    SELECT
      c.issue_id, c.field_name, c.original_from_value AS val,
      ROW_NUMBER() OVER (PARTITION BY c.issue_id, c.field_name ORDER BY c.created_date, c.id) AS rn
    FROM issue_changelogs c
    WHERE c.field_name IN ('status', 'assignee')
      AND c.created_date > @to
      AND c.issue_id IN (SELECT id FROM isa_issues)
  ) ranked
  WHERE rn = 1
),
issue_status_at AS (
  SELECT
    x.id AS issue_id,
    x.board_id,
    LOWER(TRIM(CASE
      WHEN sb.issue_id IS NOT NULL THEN sb.val
      WHEN sa.issue_id IS NOT NULL THEN sa.val
      ELSE x.original_status
    END)) AS status_name,
    x.created_date,
    CASE
      WHEN ab.issue_id IS NOT NULL THEN ab.val
      WHEN aa.issue_id IS NOT NULL THEN aa.val
      ELSE x.assignee_id
    END AS assignee_id
  FROM isa_issues x
  LEFT JOIN isa_last_before sb ON sb.issue_id = x.id AND sb.field_name = 'status'
  LEFT JOIN isa_first_after sa ON sa.issue_id = x.id AND sa.field_name = 'status'
  LEFT JOIN isa_last_before ab ON ab.issue_id = x.id AND ab.field_name = 'assignee'
  LEFT JOIN isa_first_after aa ON aa.issue_id = x.id AND aa.field_name = 'assignee'
)
