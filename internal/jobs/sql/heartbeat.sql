UPDATE jobs SET state = :state, lease_expires = max(lease_expires, :expires), updated = :now WHERE id = :id
