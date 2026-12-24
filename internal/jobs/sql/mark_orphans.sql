DELETE FROM p.orphans
WHERE NOT EXISTS (SELECT 1 FROM jobs)
  OR id IN (SELECT id FROM jobs)
  OR id IN (SELECT result_id FROM results)
  OR (id NOT IN (SELECT job_id FROM p.inputs) AND id NOT IN (SELECT result_id FROM p.outputs));
INSERT OR IGNORE INTO p.orphans (id, since)
SELECT job_id, :now FROM p.inputs
WHERE job_id NOT IN (SELECT id FROM jobs) AND EXISTS (SELECT 1 FROM jobs)
UNION ALL
SELECT result_id, :now FROM p.outputs
WHERE result_id NOT IN (SELECT result_id FROM results) AND EXISTS (SELECT 1 FROM jobs)
