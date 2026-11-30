-- The nightly scheduled query: yesterday's counters summed into
-- daily_counts. BigQuery's scheduler gives @run_date; run again for a day,
-- it replaces that day. A report received yesterday that was also
-- received the day before is counted on the day before only.
DECLARE d DATE DEFAULT DATE_SUB(@run_date, INTERVAL 1 DAY);

BEGIN TRANSACTION;

DELETE FROM bento_reports.daily_counts WHERE day = d;

INSERT INTO bento_reports.daily_counts (day, version, os, country, actor, path, installs, n)
SELECT
  r.day,
  r.version,
  r.os,
  r.country,
  c.actor,
  c.path,
  COUNT(DISTINCT r.install_id) AS installs,
  SUM(c.n) AS n
FROM bento_reports.reports_once(DATE_SUB(d, INTERVAL 1 DAY), d) AS r, UNNEST(r.counters) AS c
WHERE r.day = d
GROUP BY day, version, os, country, actor, path;

COMMIT TRANSACTION;
