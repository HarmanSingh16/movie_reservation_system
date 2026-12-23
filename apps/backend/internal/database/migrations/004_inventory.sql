CREATE EXTENSION IF NOT EXISTS btree_gist;

ALTER TABLE cinemas ADD COLUMN name text NOT NULL DEFAULT '',
 ADD COLUMN city text NOT NULL DEFAULT '', ADD COLUMN timezone text NOT NULL DEFAULT 'UTC';
CREATE TABLE movies (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 provider text NOT NULL, external_id bigint NOT NULL, title text NOT NULL,
 overview text NOT NULL, release_date date, runtime_minutes integer CHECK(runtime_minutes > 0),
 UNIQUE(provider, external_id)
);
CREATE TABLE genres (name text PRIMARY KEY);
CREATE TABLE languages (code text PRIMARY KEY);
CREATE TABLE movie_genres (movie_id bigint REFERENCES movies, genre text REFERENCES genres, PRIMARY KEY(movie_id,genre));
CREATE TABLE movie_languages (movie_id bigint REFERENCES movies, language text REFERENCES languages, PRIMARY KEY(movie_id,language));
CREATE TABLE screens (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 cinema_id bigint NOT NULL REFERENCES cinemas, name text NOT NULL, UNIQUE(cinema_id,name)
);
CREATE TABLE seat_layouts (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 screen_id bigint NOT NULL REFERENCES screens, version integer NOT NULL CHECK(version > 0),
 UNIQUE(screen_id,version), UNIQUE(screen_id,id)
);
CREATE TABLE seat_categories (
 layout_id bigint REFERENCES seat_layouts, name text, PRIMARY KEY(layout_id,name)
);
CREATE TABLE seats (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 layout_id bigint NOT NULL, category text NOT NULL, row_label text NOT NULL, seat_label text NOT NULL,
 row_position integer NOT NULL CHECK(row_position > 0),
 column_position integer NOT NULL CHECK(column_position > 0),
 FOREIGN KEY(layout_id,category) REFERENCES seat_categories,
 UNIQUE(layout_id,id), UNIQUE(layout_id,row_label,seat_label), UNIQUE(layout_id,row_position,column_position)
);
CREATE TABLE shows (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 movie_id bigint NOT NULL REFERENCES movies, screen_id bigint NOT NULL, layout_id bigint NOT NULL,
 starts_at timestamptz NOT NULL, ends_at timestamptz NOT NULL CHECK(ends_at > starts_at),
 status text NOT NULL DEFAULT 'SCHEDULED' CHECK(status IN ('SCHEDULED','CANCELLED','COMPLETED')),
 currency text NOT NULL CHECK(currency ~ '^[A-Z]{3}$'),
 FOREIGN KEY(screen_id,layout_id) REFERENCES seat_layouts(screen_id,id),
 UNIQUE(id,layout_id),
 EXCLUDE USING gist (screen_id WITH =, tstzrange(starts_at,ends_at,'[)') WITH &&) WHERE (status <> 'CANCELLED')
);
CREATE TABLE show_prices (
 show_id bigint NOT NULL, layout_id bigint NOT NULL, category text NOT NULL,
 amount bigint NOT NULL CHECK(amount BETWEEN 0 AND 1501199875790165),
 FOREIGN KEY(show_id,layout_id) REFERENCES shows(id,layout_id),
 FOREIGN KEY(layout_id,category) REFERENCES seat_categories,
 PRIMARY KEY(show_id,category)
);
CREATE TABLE show_seats (
 show_id bigint NOT NULL, seat_id bigint NOT NULL, layout_id bigint NOT NULL, reservation_id bigint,
 FOREIGN KEY(show_id,layout_id) REFERENCES shows(id,layout_id),
 FOREIGN KEY(layout_id,seat_id) REFERENCES seats(layout_id,id),
 PRIMARY KEY(show_id,seat_id)
);
CREATE INDEX shows_movie_starts ON shows(movie_id,starts_at,id);
CREATE INDEX shows_discovery ON shows(starts_at,id) WHERE status='SCHEDULED';

---- create above / drop below ----
DROP TABLE show_seats, show_prices, shows, seats, seat_categories, seat_layouts, screens,
 movie_languages, movie_genres, languages, genres, movies;
ALTER TABLE cinemas DROP COLUMN timezone, DROP COLUMN city, DROP COLUMN name;
