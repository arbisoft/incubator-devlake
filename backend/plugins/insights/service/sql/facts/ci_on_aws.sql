SELECT
  CAST(EXISTS (
    SELECT 1
    FROM project_mapping pm
    WHERE pm.project_name IN (@projects)
      AND pm.`table` = 'cicd_scopes'
      AND pm.row_id LIKE 'aws:%'
  ) AS DOUBLE) AS value,
  CAST(1 AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
