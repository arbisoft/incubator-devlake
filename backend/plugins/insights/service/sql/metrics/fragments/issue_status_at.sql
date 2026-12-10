isa_issues AS (
  SELECT i.id, bi.board_id, i.created_date, i.assignee_id, i.original_status
  FROM issues i
  JOIN board_issues bi ON bi.issue_id = i.id
  JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'
  WHERE pm.project_name IN (@projects)
    AND i.created_date <= @to
),
isa_ranked AS (
  SELECT
    c.issue_id,
    c.field_name,
    c.created_date <= @to AS before_to,
    CASE WHEN c.created_date <= @to THEN c.original_to_value ELSE c.original_from_value END AS val,
    -- one pass: the last change at or before the window end and the first change after it
    ROW_NUMBER() OVER (
      PARTITION BY c.issue_id, c.field_name, c.created_date <= @to
      ORDER BY ABS(TIMESTAMPDIFF(MICROSECOND, @to, c.created_date)),
        CASE WHEN c.created_date <= @to THEN c.id END DESC,
        CASE WHEN c.created_date <= @to THEN NULL ELSE c.id END
    ) AS rn
  FROM issue_changelogs c
  WHERE c.field_name IN ('status', 'assignee')
    AND c.created_date IS NOT NULL
    AND c.issue_id IN (SELECT id FROM isa_issues)
),
isa_history AS (
  SELECT
    issue_id,
    MAX(field_name = 'status' AND before_to = 1) AS has_sb,
    MAX(CASE WHEN field_name = 'status' AND before_to = 1 THEN val END) AS sb,
    MAX(field_name = 'status' AND before_to = 0) AS has_sa,
    MAX(CASE WHEN field_name = 'status' AND before_to = 0 THEN val END) AS sa,
    MAX(field_name = 'assignee' AND before_to = 1) AS has_ab,
    MAX(CASE WHEN field_name = 'assignee' AND before_to = 1 THEN val END) AS ab,
    MAX(field_name = 'assignee' AND before_to = 0) AS has_aa,
    MAX(CASE WHEN field_name = 'assignee' AND before_to = 0 THEN val END) AS aa
  FROM isa_ranked
  WHERE rn = 1
  GROUP BY issue_id
),
issue_status_at AS (
  SELECT
    x.id AS issue_id,
    x.board_id,
    LOWER(TRIM(CASE
      WHEN h.has_sb = 1 THEN h.sb
      WHEN h.has_sa = 1 THEN h.sa
      ELSE x.original_status
    END)) AS status_name,
    x.created_date,
    CASE
      WHEN h.has_ab = 1 THEN h.ab
      WHEN h.has_aa = 1 THEN h.aa
      ELSE x.assignee_id
    END AS assignee_id
  FROM isa_issues x
  LEFT JOIN isa_history h ON h.issue_id = x.id
)