SELECT DISTINCT job_id FROM attempts
WHERE profile = :profile AND error = 'no_output' AND ended > :since
