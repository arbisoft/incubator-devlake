WITH
-- include: prod_deployments
SELECT
  CAST(COALESCE(SUM(counted), 0) AS DOUBLE) / NULLIF(TIMESTAMPDIFF(DAY, @from, @to), 0) AS value,
  CAST(COALESCE(SUM(counted), 0) AS SIGNED) AS n,
  CAST(COALESCE(SUM(counted), 0) AS DOUBLE) AS numerator,
  CAST(TIMESTAMPDIFF(DAY, @from, @to) AS DOUBLE) AS denominator
FROM prod_deployments
WHERE finished >= @from
