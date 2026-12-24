SELECT DISTINCT CASE WHEN provider IN ('ollama', 'openrouter') THEN provider ELSE 'runner' END
FROM attempts
WHERE job_id = :id AND provider IS NOT NULL AND ended > :unusable_since
  AND error IN ('no_output', 'schema_violation', 'context_too_small')
