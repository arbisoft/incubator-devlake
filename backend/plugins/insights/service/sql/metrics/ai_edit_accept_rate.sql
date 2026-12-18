WITH
-- include: attributed_prompts
,
totals AS (
  SELECT
    COALESCE(SUM(t.user_accept_count), 0) AS accepted,
    COALESCE(SUM(t.user_accept_count + t.user_reject_count), 0) AS decided
  FROM attributed_prompts ap
  JOIN ai_prompt_tools t ON t.ai_prompt_id = ap.id
  WHERE t.tool_name IN ('Edit', 'Write', 'MultiEdit')
)
SELECT
  CAST(accepted AS DOUBLE) / NULLIF(decided, 0) AS value,
  CAST(decided AS SIGNED) AS n,
  CAST(accepted AS DOUBLE) AS numerator,
  CAST(decided AS DOUBLE) AS denominator
FROM totals
