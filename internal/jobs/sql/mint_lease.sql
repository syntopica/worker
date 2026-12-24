UPDATE jobs SET state = 'leased', generation = generation + 1,
  lease_node = :node, lease_attempt = :attempt, lease_expires = :expires, updated = :now
WHERE id = :id
RETURNING generation
