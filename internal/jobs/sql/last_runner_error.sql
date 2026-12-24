SELECT error FROM attempts WHERE ended IS NOT NULL AND provider = :runner AND job_id <> :id ORDER BY ended DESC LIMIT 1
