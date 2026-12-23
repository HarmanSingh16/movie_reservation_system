CREATE TABLE reservations (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 show_id bigint NOT NULL REFERENCES shows, user_id bigint NOT NULL REFERENCES users,
 state text NOT NULL DEFAULT 'HELD' CHECK(state IN ('HELD','PAYMENT_PENDING','RECONCILING','CONVERTED','EXPIRED','RELEASED')),
 created_at timestamptz NOT NULL, hold_until timestamptz NOT NULL,
 payment_until timestamptz, protection_until timestamptz NOT NULL,
 converted_at timestamptz,
 payment_failed boolean NOT NULL DEFAULT false,
 price_changed boolean NOT NULL DEFAULT false,
 total bigint NOT NULL CHECK(total BETWEEN 0 AND 9007199254740991),
 currency text NOT NULL CHECK(currency ~ '^[A-Z]{3}$'),
 UNIQUE(show_id,id),
 CHECK(hold_until > created_at AND protection_until >= hold_until),
 CHECK(payment_until IS NULL OR payment_until >= hold_until),
 CHECK((state='CONVERTED')=(converted_at IS NOT NULL)),
 CHECK(state NOT IN ('PAYMENT_PENDING','RECONCILING') OR
       (payment_until IS NOT NULL AND protection_until >= payment_until))
);
CREATE UNIQUE INDEX reservation_active_user_show ON reservations(user_id,show_id)
 WHERE state IN ('HELD','PAYMENT_PENDING','RECONCILING');
CREATE INDEX reservation_due ON reservations(protection_until,id)
 WHERE state IN ('HELD','PAYMENT_PENDING','RECONCILING');
CREATE INDEX reservation_user_deadlines ON reservations(user_id,protection_until);
ALTER TABLE show_seats ADD FOREIGN KEY(show_id,reservation_id) REFERENCES reservations(show_id,id);
CREATE INDEX show_seats_reservation ON show_seats(show_id,reservation_id,seat_id) WHERE reservation_id IS NOT NULL;
CREATE TABLE reservation_seats (
 show_id bigint NOT NULL, reservation_id bigint NOT NULL, seat_id bigint NOT NULL,
 amount bigint NOT NULL CHECK(amount BETWEEN 0 AND 1501199875790165),
 PRIMARY KEY(reservation_id,seat_id),
 FOREIGN KEY(show_id,reservation_id) REFERENCES reservations(show_id,id),
 FOREIGN KEY(show_id,seat_id) REFERENCES show_seats(show_id,seat_id)
);
INSERT INTO background_jobs(kind,category,operation_key,reference) VALUES ('reservation_expiry','operations','scan','{"id":0}');

---- create above / drop below ----
DELETE FROM background_jobs WHERE kind='reservation_expiry';
DROP TABLE reservation_seats;
DROP INDEX show_seats_reservation;
ALTER TABLE show_seats DROP CONSTRAINT show_seats_show_id_reservation_id_fkey;
DROP TABLE reservations;
