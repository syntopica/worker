SELECT id, queue, model, priority, privacy, created, parked, parked_min_idle_s, kind,
  coalesce(pin, ''), coalesce(exclude_providers, ''), unusable
FROM (
  SELECT *, row_number() OVER (
    PARTITION BY queue, kind, model, privacy, pin, exclude_providers, parked, parked_min_idle_s, unusable
    ORDER BY priority DESC, created
  ) AS rank
  FROM (
    SELECT *, CASE WHEN error IS NULL THEN '[]' ELSE (
      SELECT json_group_array(DISTINCT
        CASE WHEN attempts.provider IN ('ollama', 'openrouter') THEN attempts.provider ELSE 'runner' END)
      FROM attempts
      WHERE attempts.job_id = jobs.id AND attempts.provider IS NOT NULL AND attempts.ended > :unusable_since
        AND attempts.error IN ('no_output', 'schema_violation', 'context_too_small')
    ) END AS unusable
    FROM jobs
    WHERE state = 'queued' AND kind IN ('inference', :extra_kind) AND not_before <= :now
      AND (:created_before IS NULL OR created <= :created_before)
      AND (deadline IS NULL OR deadline > :now)
      AND privacy IN (SELECT value FROM json_each(:classes))
      AND queue IN (SELECT value FROM json_each(:queues))
  )
) AS ready
WHERE rank <= 200
ORDER BY priority DESC, created
