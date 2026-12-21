native AS (
  SELECT COUNT(*) AS c, MIN(cd.finished_date) AS since
  FROM project_incident_deployment_relationships r
  JOIN cicd_deployments cd ON cd.id = r.deployment_id
  WHERE r.project_name IN (@projects)
    AND cd.finished_date < @to
)
