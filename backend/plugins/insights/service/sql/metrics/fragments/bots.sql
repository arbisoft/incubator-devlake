bots AS (SELECT DISTINCT id FROM accounts WHERE user_name LIKE '%[bot]' OR user_name REGEXP '^(project|group)_[0-9]+_bot')
