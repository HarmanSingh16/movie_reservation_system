CREATE TYPE app_role AS ENUM ('CUSTOMER','OWNER','VERIFIER','ADMIN','SUPER_ADMIN');
CREATE TYPE application_status AS ENUM ('PENDING','APPROVED','REJECTED','SUSPENDED');
CREATE TABLE users (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 clerk_id text NOT NULL UNIQUE,
 display_name text NOT NULL,
 profile_time bigint NOT NULL,
 roles app_role[] NOT NULL DEFAULT '{CUSTOMER}',
 suspended boolean NOT NULL DEFAULT false,
 deleted_at timestamptz
);
CREATE TABLE privilege_guard (singleton boolean PRIMARY KEY CHECK(singleton));
INSERT INTO privilege_guard VALUES(true);
CREATE TABLE owner_applications (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 user_id bigint NOT NULL REFERENCES users,
 status application_status NOT NULL DEFAULT 'PENDING',
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX open_application ON owner_applications(user_id) WHERE status <> 'REJECTED';
CREATE INDEX applications_review ON owner_applications(status,id);
-- U4 extends these tenant keys with catalogue fields.
CREATE TABLE cinemas (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 owner_id bigint NOT NULL REFERENCES users
);
CREATE TABLE verifier_assignments (
 user_id bigint REFERENCES users, cinema_id bigint REFERENCES cinemas,
 PRIMARY KEY(user_id,cinema_id)
);
CREATE TABLE audit_logs (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 actor_id bigint REFERENCES users, action text NOT NULL, resource text NOT NULL,
 resource_id bigint NOT NULL, details jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_actor ON audit_logs(actor_id,created_at,id);

---- create above / drop below ----
DROP TABLE audit_logs, verifier_assignments, cinemas, owner_applications, privilege_guard, users;
DROP TYPE application_status, app_role;
