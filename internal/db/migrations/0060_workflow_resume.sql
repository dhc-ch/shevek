-- A workflow job relaunched from its failed steps doesn't run the others
-- again: they keep their jobs, which ran for an earlier workflow job.
ALTER TABLE workflow_job_nodes
    ADD COLUMN kept boolean NOT NULL DEFAULT false,
    -- The earlier run's node that this one goes on from, for its nested
    -- workflow to do the same. Not a foreign key: that run can be deleted.
    ADD COLUMN resumes_node_id bigint;
ALTER TABLE workflow_job_node_iterations ADD COLUMN kept boolean NOT NULL DEFAULT false;

-- The workflow node each job ran for, loop iterations included.
CREATE OR REPLACE VIEW workflow_node_jobs AS
    SELECT id AS node_id, workflow_job_id, job_id FROM workflow_job_nodes WHERE job_id IS NOT NULL AND NOT kept
    UNION ALL
    SELECT n.id, n.workflow_job_id, i.job_id FROM workflow_job_node_iterations i
        JOIN workflow_job_nodes n ON n.id = i.node_id WHERE i.job_id IS NOT NULL AND NOT i.kept;

-- The jobs a workflow job's result rests on: those it ran and those it kept.
CREATE VIEW workflow_result_jobs AS
    SELECT id AS node_id, workflow_job_id, job_id FROM workflow_job_nodes WHERE job_id IS NOT NULL
    UNION ALL
    SELECT n.id, n.workflow_job_id, i.job_id FROM workflow_job_node_iterations i
        JOIN workflow_job_nodes n ON n.id = i.node_id WHERE i.job_id IS NOT NULL;
