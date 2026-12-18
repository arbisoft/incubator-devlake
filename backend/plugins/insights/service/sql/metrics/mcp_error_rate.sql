WITH
-- include: attributed_prompts
,
totals AS (
  SELECT
    COALESCE(SUM(t.failure_count), 0) AS failures,
    COALESCE(SUM(t.call_count), 0) AS calls
  FROM attributed_prompts ap
  JOIN ai_prompt_tools t ON t.ai_prompt_id = ap.id
  WHERE t.mcp_server_name <> ''
)
SELECT
  CAST(failures AS DOUBLE) / NULLIF(calls, 0) AS value,
  CAST(calls AS SIGNED) AS n,
  CAST(failures AS DOUBLE) AS numerator,
  CAST(calls AS DOUBLE) AS denominator
FROM totals
