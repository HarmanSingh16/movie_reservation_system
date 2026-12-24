CREATE TYPE refund_state AS ENUM ('PENDING','PROCESSING','COMPLETED','FAILED','REVIEW');
CREATE TABLE payment_charges (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 payment_attempt_id bigint NOT NULL REFERENCES payment_attempts,
 provider_id text NOT NULL UNIQUE,
 amount bigint NOT NULL CHECK(amount>0),
 currency text NOT NULL CHECK(currency ~ '^[A-Z]{3}$'),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(payment_attempt_id,id)
);
CREATE TABLE bookings (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 reservation_id bigint NOT NULL UNIQUE REFERENCES reservations,
 payment_id bigint NOT NULL,
 payment_attempt_id bigint NOT NULL UNIQUE,
 charge_id bigint NOT NULL UNIQUE,
 confirmed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 cancelled_at timestamptz,
 FOREIGN KEY(payment_id,reservation_id) REFERENCES payments(id,reservation_id),
 FOREIGN KEY(payment_attempt_id,payment_id) REFERENCES payment_attempts(id,payment_id),
 FOREIGN KEY(payment_attempt_id,charge_id) REFERENCES payment_charges(payment_attempt_id,id)
);
CREATE TABLE tickets (
 booking_id bigint PRIMARY KEY REFERENCES bookings,
 token text NOT NULL UNIQUE,
 redeemed_at timestamptz,
 invalidated_at timestamptz,
 CHECK(redeemed_at IS NULL OR invalidated_at IS NULL)
);
CREATE TABLE refunds (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 charge_id bigint NOT NULL UNIQUE REFERENCES payment_charges,
 receipt text NOT NULL UNIQUE,
 provider_refund_id text UNIQUE,
 state refund_state NOT NULL DEFAULT 'PENDING',
 submitted_at timestamptz,
 completed_at timestamptz,
 CHECK((state='COMPLETED')=(completed_at IS NOT NULL))
);
CREATE INDEX refunds_outstanding ON refunds(id) WHERE state IN ('PENDING','PROCESSING');
CREATE INDEX payment_attempt_watch ON payment_attempts(id) WHERE state IN ('INITIATED','PENDING','UNKNOWN');
CREATE TABLE booking_notices (
 booking_id bigint NOT NULL REFERENCES bookings,
 kind text NOT NULL CHECK(kind IN ('confirmation','cancellation')),
 sent_at timestamptz,
 PRIMARY KEY(booking_id,kind)
);
INSERT INTO background_jobs(kind,category,operation_key,reference) VALUES ('finance_scan','financial','scan','{"id":0}');

---- create above / drop below ----
DELETE FROM background_jobs WHERE kind IN ('finance_scan','refund','booking_confirmation');
DROP TABLE booking_notices, refunds, tickets, bookings, payment_charges;
DROP TYPE refund_state;
