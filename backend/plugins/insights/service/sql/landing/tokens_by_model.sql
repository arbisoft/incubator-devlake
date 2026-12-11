WITH repo_scope AS (
  SELECT
    LOWER(TRIM(TRAILING '.git' FROM TRIM(TRAILING '/' FROM r.url))) AS repo_url,
    MAX(pm.project_name IN @projects) AS in_scope
  FROM repos r
  JOIN project_mapping pm ON pm.row_id = r.id AND pm.`table` = 'repos'
  WHERE r.url <> ''
  GROUP BY 1
),
single_connection AS (
  SELECT connection_id, MIN(project_name) AS project_name
  FROM _tool_claude_code_otel_connection_projects
  GROUP BY connection_id
  HAVING COUNT(DISTINCT project_name) = 1
),
prompts AS (
  SELECT
    p.started_at,
    COALESCE(p.models_used, '') AS models_used,
    COALESCE(p.input_tokens, 0) AS input_tokens,
    COALESCE(p.output_tokens, 0) AS output_tokens,
    COALESCE(p.cache_read_tokens, 0) AS cache_read_tokens,
    COALESCE(p.cache_creation_tokens, 0) AS cache_creation_tokens,
    p.estimated_cost_usd,
    p.source_connection_id,
    p.repository_url AS repo_url
  FROM ai_prompts p
  WHERE p.started_at >= @from AND p.started_at < @to
)
SELECT
  CASE @bucket
    WHEN 'month' THEN DATE_FORMAT(p.started_at, '%Y-%m-01')
    ELSE DATE_FORMAT(p.started_at - INTERVAL WEEKDAY(p.started_at) DAY, '%Y-%m-%d')
  END AS period,
  CASE
    WHEN p.models_used = '' THEN 'unknown'
    WHEN p.models_used LIKE '%,%' THEN 'mixed'
    ELSE p.models_used
  END AS model,
  CAST(SUM(p.input_tokens) AS SIGNED) AS input_tokens,
  CAST(SUM(p.output_tokens) AS SIGNED) AS output_tokens,
  CAST(SUM(p.cache_read_tokens) AS SIGNED) AS cache_read_tokens,
  CAST(SUM(p.cache_creation_tokens) AS SIGNED) AS cache_creation_tokens,
  ROUND(SUM(p.estimated_cost_usd), 2) AS cost_usd
FROM prompts p
LEFT JOIN repo_scope rs ON rs.repo_url = p.repo_url
LEFT JOIN single_connection sc ON sc.connection_id = p.source_connection_id
WHERE rs.in_scope = 1
   OR (rs.repo_url IS NULL AND sc.project_name IN @projects)
GROUP BY 1, 2
HAVING SUM(p.input_tokens + p.output_tokens + p.cache_read_tokens + p.cache_creation_tokens) > 0
ORDER BY 1, 2
