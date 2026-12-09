WITH
-- include: issue_status_at
,
-- include: status_lists
,
project_issues AS (
  SELECT DISTINCT bi.board_id, bi.issue_id
  FROM board_issues bi
  JOIN project_mapping pm ON pm.row_id = bi.board_id AND pm.`table` = 'boards'
  WHERE pm.project_name IN (@projects)
),
resolved AS (
  SELECT p.board_id, p.issue_id, i.lead_time_minutes AS lt
  FROM project_issues p
  JOIN issues i ON i.id = p.issue_id
  WHERE i.resolution_date >= @to - INTERVAL 180 DAY
    AND i.resolution_date < @to
    AND i.lead_time_minutes > 0
),
board_ranked AS (
  SELECT board_id, lt, ROW_NUMBER() OVER (PARTITION BY board_id ORDER BY lt) AS rn, COUNT(*) OVER (PARTITION BY board_id) AS c
  FROM resolved
),
board_threshold AS (
  SELECT board_id, MAX(c) AS c, MAX(CASE WHEN rn = CEIL(c * 0.85) THEN lt END) AS p85
  FROM board_ranked
  GROUP BY board_id
),
project_ranked AS (
  SELECT lt, ROW_NUMBER() OVER (ORDER BY lt) AS rn, COUNT(*) OVER () AS c
  FROM (SELECT DISTINCT issue_id, lt FROM resolved) distinct_resolved
),
project_threshold AS (
  SELECT MAX(CASE WHEN rn = CEIL(c * 0.85) THEN lt END) AS p85
  FROM project_ranked
),
in_progress AS (
  SELECT issue_id, board_id, created_date
  FROM issue_status_at
  WHERE status_name IN (SELECT name FROM in_progress_names)
),
flagged AS (
  SELECT
    ip.issue_id,
    MAX(TIMESTAMPDIFF(MINUTE, ip.created_date, @to) > CASE WHEN b.c >= 10 THEN b.p85 ELSE (SELECT p85 FROM project_threshold) END) AS aging
  FROM in_progress ip
  LEFT JOIN board_threshold b ON b.board_id = ip.board_id
  GROUP BY ip.issue_id
)
SELECT
  CAST(COALESCE(SUM(aging), 0) AS DOUBLE) / NULLIF(COUNT(*), 0) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  CAST(COALESCE(SUM(aging), 0) AS DOUBLE) AS numerator,
  CAST(COUNT(*) AS DOUBLE) AS denominator
FROM flagged
