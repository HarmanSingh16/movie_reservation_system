import { useEffect, useState } from "react";
import { ChevronDown, MapPin, Search } from "lucide-react";
import {
  discoveryApi,
  screeningHref,
  showTime,
  type ScreeningFilters,
  type ScreeningPage,
  type Show,
} from "@/api/discovery";
import { formatMoney } from "@/api/commerce";

const pageSize = 20;

function readFilters(query: URLSearchParams): ScreeningFilters {
  const field = (key: string) => query.get(key)?.trim() || undefined;
  const number = (key: string) => field(key) === undefined ? undefined : Number(field(key));
  const sort = field("sort");
  return {
    limit: pageSize,
    offset: number("offset") ?? 0,
    title: field("title"),
    city: field("city"),
    cinema: field("cinema"),
    genre: field("genre"),
    language: field("language"),
    date: field("date"),
    from_time: field("from_time"),
    until_time: field("until_time"),
    min_seats: number("min_seats"),
    max_price: number("max_price"),
    sort: sort as ScreeningFilters["sort"],
  };
}

function Filters({ query }: { query: URLSearchParams }) {
  const value = (key: string) => query.get(key) ?? "";
  const advanced = ["cinema", "min_seats", "genre", "language", "from_time", "until_time", "max_price", "sort"];
  return (
    <form className="show-filters" method="get" action={window.location.pathname}>
      <div className="basic-filters">
        <label>Film title
          <span className="filter-field"><Search aria-hidden="true" size={17} />
            <input name="title" type="search" placeholder="Search films" defaultValue={value("title")} />
          </span>
        </label>
        <label>City
          <span className="filter-field"><MapPin aria-hidden="true" size={17} />
            <input name="city" placeholder="Any city" defaultValue={value("city")} />
          </span>
        </label>
        <label>Date
          <input name="date" type="date" defaultValue={value("date")} />
        </label>
        <button className="primary-action" type="submit">Find screenings</button>
      </div>
      <details open={advanced.some((key) => value(key) && (key !== "sort" || value(key) !== "start"))}>
        <summary>More filters <ChevronDown aria-hidden="true" size={16} /></summary>
        <div className="advanced-filters">
          <label>Cinema<input name="cinema" defaultValue={value("cinema")} /></label>
          <label>Minimum seats<input name="min_seats" type="number" min="0" max="5000" defaultValue={value("min_seats")} /></label>
          <label>Genre<input name="genre" defaultValue={value("genre")} /></label>
          <label>Language code<input name="language" placeholder="en" defaultValue={value("language")} /></label>
          <label>From local time<input name="from_time" type="time" defaultValue={value("from_time")} /></label>
          <label>Until local time<input name="until_time" type="time" defaultValue={value("until_time")} /></label>
          <label>Maximum price in minor units<input name="max_price" type="number" min="0" max={Number.MAX_SAFE_INTEGER} defaultValue={value("max_price")} /></label>
          <label>Sort by<select name="sort" defaultValue={value("sort") || "start"}>
            <option value="start">Start time</option>
            <option value="popularity">Popularity</option>
            <option value="release_date">Release date</option>
            <option value="price">Lowest price</option>
          </select></label>
        </div>
      </details>
    </form>
  );
}

function Showtime({ show, query }: { show: Show; query: URLSearchParams }) {
  const available = show.available_seats > 0;
  const content = <>
    <span className="showtime-time">{showTime(show, { hour: "numeric", minute: "2-digit" })}</span>
    <span>{showTime(show, { weekday: "short", month: "short", day: "numeric" })}</span>
    <span>{show.cinema} · {show.city}</span>
    <span className="showtime-meta">{available
      ? <>{show.available_seats} {show.available_seats === 1 ? "seat" : "seats"} · From {formatMoney(show.starting_price, show.currency)}</>
      : "Sold out"}</span>
  </>;
  return <a className={available ? "showtime" : "showtime sold-out"} href={screeningHref(query, show)}>{content}</a>;
}

function Results({ page, query }: { page: ScreeningPage; query: URLSearchParams }) {
  const films = new Map<number, Show[]>();
  for (const show of page.items) {
    const shows = films.get(show.movie_id);
    if (shows) shows.push(show);
    else films.set(show.movie_id, [show]);
  }

  function pageHref(offset: number) {
    const next = new URLSearchParams(query);
    if (offset) next.set("offset", String(offset));
    else next.delete("offset");
    return '?' + next.toString();
  }

  const { offset, limit, has_more: hasMore } = page.pagination;
  const hasFilters = Object.entries(readFilters(query)).some(([key, value]) =>
    value !== undefined && !["limit", "offset", "sort"].includes(key),
  );

  return (
    <>
      {films.size === 0 && <div className="flow-message">
        <p>{offset > 0 ? "No screenings on this page." : hasFilters
          ? "No screenings match your filters."
          : "No upcoming screenings are scheduled."}</p>
        {hasFilters && <a className="secondary-action" href={window.location.pathname}>Clear filters</a>}
      </div>}
      <div className="film-list">
        {Array.from(films, ([id, shows]) => (
          <section className="film-row" key={id} aria-labelledby={`film-${id}`}>
            <h3 id={`film-${id}`}>{shows[0].title}</h3>
            <ul className="showtimes" aria-label={`Showtimes for ${shows[0].title}`}>
              {shows.map((show) => <li key={show.id}><Showtime show={show} query={query} /></li>)}
            </ul>
          </section>
        ))}
      </div>
      {(offset > 0 || hasMore) && (
        <nav className="show-pages" aria-label="Screening pages">
          {offset > 0 && <a className="secondary-action" href={pageHref(Math.max(0, offset - limit))}>Previous page</a>}
          {hasMore && <a className="secondary-action" href={pageHref(offset + limit)}>Next page</a>}
        </nav>
      )}
    </>
  );
}

export function Discovery({ query }: { query: URLSearchParams }) {
  const search = query.toString();
  const [state, setState] = useState<{ page: ScreeningPage } | { error: string }>();
  useEffect(() => {
    const controller = new AbortController();
    void discoveryApi.shows({
      query: readFilters(new URLSearchParams(search)),
      fetchOptions: { signal: controller.signal },
    }).then((result) => {
      if (controller.signal.aborted) return;
      if (result.status === 200) setState({ page: result.body });
      else if (result.status === 422) setState({ error: "Check your filters. The end time must be later than the start time." });
      else throw new Error();
    }).catch(() => {
      if (!controller.signal.aborted) setState({ error: "Could not load screenings. Try again." });
    });
    return () => controller.abort();
  }, [search]);

  return (
    <div className="discovery">
      <div className="discovery-intro">
        <h1>Find a screening</h1>
        <p>Browse films and check seat availability by showtime.</p>
      </div>
      <Filters query={query} />
      <section className="screening-results" aria-labelledby="screenings-heading">
        <h2 id="screenings-heading">Showtimes</h2>
        {!state && <p className="flow-message" role="status">Loading screenings…</p>}
        {state && "error" in state && <div className="flow-message">
          <p role="alert">{state.error}</p>
          <a className="secondary-action" href={window.location.href}>Reload screenings</a>
        </div>}
        {state && "page" in state && <Results page={state.page} query={query} />}
      </section>
      <footer className="cinema-footer">Movie data from TMDB. This product uses the TMDB API but is not endorsed or certified by TMDB.</footer>
    </div>
  );
}
