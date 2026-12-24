UPDATE jobs SET lease_expires = max(lease_expires, :expires) WHERE state IN ('leased', 'running', 'draining')
