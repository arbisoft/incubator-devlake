ap_repos AS (
  SELECT DISTINCT
    LOWER(TRIM(TRAILING '.git' FROM TRIM(TRAILING '/' FROM r.url))) AS u,
    pm.project_name AS pn
  FROM repos r
  JOIN project_mapping pm ON pm.row_id = r.id AND pm.`table` = 'repos'
  WHERE r.url <> ''
),
ap_repo_keys AS (
  SELECT u, MAX(pn IN @projects) AS mine
  FROM ap_repos
  GROUP BY u
),
ap_single_connection AS (
  SELECT connection_id, MIN(project_name) AS pn
  FROM _tool_claude_code_otel_connection_projects
  GROUP BY connection_id
  HAVING COUNT(DISTINCT project_name) = 1
),
ap_prompts AS (
  SELECT
    p.id,
    p.session_id,
    p.started_at,
    COALESCE(p.models_used, '') AS models_used,
    p.estimated_cost_usd AS cost,
    p.input_tokens AS i,
    p.output_tokens AS o,
    p.cache_read_tokens AS cr,
    p.cache_creation_tokens AS cc,
    p.source_connection_id AS conn,
    p.user_email AS email,
    LOWER(TRIM(TRAILING '.git' FROM TRIM(TRAILING '/' FROM COALESCE(p.repository_url, '')))) AS u
  FROM ai_prompts p
  WHERE p.started_at >= @from AND p.started_at < @to
),
attributed_prompts AS (
  SELECT
    ap_prompts.id, ap_prompts.session_id, ap_prompts.started_at, ap_prompts.models_used, ap_prompts.cost,
    ap_prompts.i, ap_prompts.o, ap_prompts.cr, ap_prompts.cc, ap_prompts.conn, ap_prompts.email, ap_prompts.u,
    k.u AS ku
  FROM ap_prompts
  LEFT JOIN ap_repo_keys k ON k.u = ap_prompts.u
  LEFT JOIN ap_single_connection sc ON sc.connection_id = ap_prompts.conn
  WHERE k.mine = 1 OR (k.u IS NULL AND sc.pn IN @projects)
)
