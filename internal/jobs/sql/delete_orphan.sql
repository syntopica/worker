DELETE FROM p.inputs WHERE job_id = :id;
DELETE FROM p.outputs WHERE result_id = :id;
DELETE FROM p.orphans WHERE id = :id
