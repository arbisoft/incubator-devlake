WITH
-- include: direct_pushes
SELECT
  CAST(direct AS DOUBLE) / NULLIF(commits, 0) AS value,
  CAST(commits AS SIGNED) AS n,
  CAST(direct AS DOUBLE) AS numerator,
  CAST(commits AS DOUBLE) AS denominator
FROM direct_pushes
