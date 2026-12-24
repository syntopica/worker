SELECT id FROM jobs WHERE state IN ('queued', 'leased', 'running', 'draining', 'split_requested')
  AND id NOT IN (SELECT job_id FROM p.inputs)
UNION
SELECT j.id FROM jobs j JOIN results r ON r.job_id = j.id
WHERE j.state = 'succeeded' AND j.payloads_deleted = 0 AND r.control IS NULL AND r.acked IS NULL
  AND r.result_id NOT IN (SELECT result_id FROM p.outputs)
