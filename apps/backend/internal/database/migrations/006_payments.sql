CREATE TYPE payment_state AS ENUM ('PENDING','PAID','FAILED');
CREATE TYPE payment_attempt_state AS ENUM ('INITIATED','PENDING','UNKNOWN','SUCCEEDED','FAILED');
CREATE TABLE payments (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 reservation_id bigint NOT NULL UNIQUE REFERENCES reservations,
 state payment_state NOT NULL DEFAULT 'PENDING',
 UNIQUE(id,reservation_id)
);
CREATE TABLE payment_attempts (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 payment_id bigint NOT NULL REFERENCES payments,
 receipt text NOT NULL UNIQUE CHECK(length(receipt) BETWEEN 1 AND 40),
 order_id text UNIQUE,
 order_valid boolean NOT NULL DEFAULT false CHECK(NOT order_valid OR order_id IS NOT NULL),
 state payment_attempt_state NOT NULL DEFAULT 'INITIATED',
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(id,payment_id)
);
CREATE UNIQUE INDEX one_unresolved_attempt ON payment_attempts(payment_id)
 WHERE state IN ('INITIATED','PENDING','UNKNOWN');

---- create above / drop below ----
DELETE FROM background_jobs WHERE kind IN ('reconcile','payment_webhook');
DELETE FROM webhook_events WHERE provider='razorpay';
DROP TABLE payment_attempts;
DROP TABLE payments;
DROP TYPE payment_attempt_state;
DROP TYPE payment_state;
