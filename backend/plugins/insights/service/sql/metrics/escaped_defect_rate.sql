WITH
-- include: prod_deployments_history
,
-- include: merged_prs
,
defects AS (
  SELECT DISTINCT i.id
  FROM issues i
  JOIN board_issues bi ON bi.issue_id = i.id
  JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'
  WHERE pm.project_name IN (@projects)
    AND (i.type IN ('BUG', 'INCIDENT') OR LOWER(COALESCE(i.original_type, '')) REGEXP 'bug|defect|incident')
    AND i.created_date >= @from
    AND i.created_date < @to
    AND (
      EXISTS (SELECT 1 FROM issue_labels l WHERE l.issue_id = i.id AND LOWER(l.label_name) = 'production-bug')
      OR i.priority IN ('High', 'Highest')
    )
    AND EXISTS (
      SELECT 1 FROM prod_deployments d
      WHERE d.counted = 1 AND i.created_date >= d.finished AND i.created_date <= d.finished + INTERVAL 14 DAY
    )
)
SELECT
  CAST((SELECT COUNT(*) FROM defects) AS DOUBLE) / NULLIF((SELECT COUNT(*) FROM merged_prs), 0) * 100 AS value,
  CAST((SELECT COUNT(*) FROM merged_prs) AS SIGNED) AS n,
  CAST((SELECT COUNT(*) FROM defects) AS DOUBLE) AS numerator,
  CAST((SELECT COUNT(*) FROM merged_prs) AS DOUBLE) AS denominator
