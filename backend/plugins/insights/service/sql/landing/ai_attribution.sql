WITH
-- include: attributed_prompts
,
mine AS (
  SELECT
    COALESCE(SUM(ku IS NOT NULL), 0) AS by_repo,
    COALESCE(SUM(ku IS NULL), 0) AS by_connection,
    COUNT(*) AS attributed
  FROM attributed_prompts
),
org AS (
  SELECT
    COUNT(*) AS prompts,
    COALESCE(SUM(k.u IS NOT NULL OR sc.connection_id IS NOT NULL), 0) AS attributed
  FROM ap_prompts p
  LEFT JOIN ap_repo_keys k ON k.u = p.u
  LEFT JOIN ap_single_connection sc ON sc.connection_id = p.conn
)
SELECT
  CAST(mine.by_repo AS SIGNED) AS by_repo,
  CAST(mine.by_connection AS SIGNED) AS by_connection,
  CAST(mine.attributed AS SIGNED) AS attributed,
  CAST(org.prompts AS SIGNED) AS org_prompts,
  CAST(org.attributed AS SIGNED) AS org_attributed
FROM mine
CROSS JOIN org
