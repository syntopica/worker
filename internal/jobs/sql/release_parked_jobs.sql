UPDATE jobs SET not_before = :now, updated = :now
WHERE state = 'queued' AND not_before > :now AND error IN ('quota_wall', 'rate_limited', 'unknown_model')
