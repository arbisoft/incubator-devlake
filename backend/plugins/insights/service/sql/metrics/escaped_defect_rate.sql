WITH
-- include: prod_deployments_14d
,
-- include: merged_prs
,
has_prod_deployment AS (
  SELECT EXISTS (
    SELECT 1 FROM prod_deployments d WHERE d.counted = 1 AND d.finished >= @from - INTERVAL 14 DAY
  ) AS present
),
has_board AS (
  SELECT EXISTS (
    SELECT 1 FROM board_issues bi
    JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'
    JOIN issues i ON i.id = bi.issue_id
    WHERE pm.project_name IN (@projects) AND i.created_date < @to
  ) AS present
),
defects AS (
  SELECT DISTINCT i.id
  FROM issues i
  JOIN board_issues bi ON bi.issue_id = i.id
  JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'
  WHERE pm.project_name IN (@projects)
    AND (i.type IN ('BUG', 'INCIDENT') OR LOWER(COALESCE(i.original_type, '')) REGEXP '(^|[^a-z])(bug|bugs|defect|defects|incident|incidents)([^a-z]|$)')
    AND i.created_date >= @from
    AND i.created_date < @to
    AND (
      EXISTS (SELECT 1 FROM issue_labels l WHERE l.issue_id = i.id AND LOWER(l.label_name) = 'production-bug')
      OR LOWER(i.priority) IN ('high', 'highest', 'critical', 'blocker')
    )
    AND EXISTS (
      SELECT 1 FROM prod_deployments d
      WHERE d.counted = 1 AND i.created_date >= d.finished AND i.created_date <= d.finished + INTERVAL 14 DAY
    )
)
SELECT
  CASE WHEN (SELECT present FROM has_prod_deployment) = 0 OR (SELECT present FROM has_board) = 0 THEN NULL
    ELSE CAST((SELECT COUNT(*) FROM defects) AS DOUBLE) / NULLIF((SELECT COUNT(*) FROM merged_prs), 0) * 100
  END AS value,
  CAST((SELECT COUNT(*) FROM merged_prs) AS SIGNED) AS n,
  CASE WHEN (SELECT present FROM has_prod_deployment) = 0 OR (SELECT present FROM has_board) = 0 THEN NULL
    ELSE CAST((SELECT COUNT(*) FROM defects) AS DOUBLE)
  END AS numerator,
  CASE WHEN (SELECT present FROM has_prod_deployment) = 0 OR (SELECT present FROM has_board) = 0 THEN NULL
    ELSE CAST((SELECT COUNT(*) FROM merged_prs) AS DOUBLE)
  END AS denominator
