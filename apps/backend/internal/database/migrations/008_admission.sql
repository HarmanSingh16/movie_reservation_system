CREATE TABLE show_cancellations (
 show_id bigint PRIMARY KEY REFERENCES shows,
 accepted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 phase text NOT NULL DEFAULT 'holds' CHECK(phase IN ('holds','attempts','bookings','complete')),
 cursor_id bigint NOT NULL DEFAULT 0,
 processed_holds bigint NOT NULL DEFAULT 0,
 processed_attempts bigint NOT NULL DEFAULT 0,
 processed_bookings bigint NOT NULL DEFAULT 0
);
CREATE TABLE show_hold_notices (
 reservation_id bigint PRIMARY KEY REFERENCES reservations,
 sent_at timestamptz
);
CREATE INDEX reservations_show_history ON reservations(show_id,id);
CREATE INDEX reservation_user_history ON reservations(user_id,id);

---- create above / drop below ----
DROP INDEX reservation_user_history, reservations_show_history;
DELETE FROM background_jobs WHERE kind IN ('show_cancellation','booking_cancellation','show_hold_cancelled');
DROP TABLE show_hold_notices,show_cancellations;
