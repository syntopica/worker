SELECT count(*) FROM attempts
WHERE job_id = :id AND error IN ('rate_limited', 'node_shutdown', 'no_output')
