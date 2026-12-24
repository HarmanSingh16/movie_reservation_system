CREATE TABLE webhook_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 provider text NOT NULL, event_id text NOT NULL, payload jsonb NOT NULL,
 received_at timestamptz NOT NULL DEFAULT now(), processed_at timestamptz,
 UNIQUE(provider,event_id)
);
CREATE TYPE job_category AS ENUM ('financial','operations','notification');
CREATE TYPE job_status AS ENUM ('PENDING','PROCESSING','RETRY_PENDING','COMPLETED','DEAD');

CREATE TABLE background_jobs (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 kind text NOT NULL, category job_category NOT NULL, operation_key text NOT NULL,
 reference jsonb NOT NULL CHECK (jsonb_typeof(reference->'id')='number' AND reference ? 'id' AND reference - 'id' = '{}'),
 status job_status NOT NULL DEFAULT 'PENDING',
 attempts integer NOT NULL DEFAULT 0, next_run timestamptz NOT NULL DEFAULT now(),
 lease_token uuid, lease_until timestamptz, last_error text, completed_at timestamptz,
 UNIQUE(kind,operation_key),
 CHECK ((status='PROCESSING')=(lease_token IS NOT NULL)),
 CHECK ((status='PROCESSING')=(lease_until IS NOT NULL)),
 CHECK ((status='COMPLETED')=(completed_at IS NOT NULL))
);

CREATE INDEX jobs_due ON background_jobs(category,next_run,id) WHERE status IN ('PENDING','RETRY_PENDING');
CREATE INDEX jobs_expired ON background_jobs(category,lease_until) WHERE status='PROCESSING';
CREATE INDEX jobs_cleanup ON background_jobs(completed_at) WHERE status='COMPLETED';
INSERT INTO background_jobs(kind,category,operation_key,reference) VALUES ('retention','operations','daily','{"id":0}');

---- create above / drop below ----
DROP TABLE background_jobs,webhook_events;
DROP TYPE job_category,job_status;
