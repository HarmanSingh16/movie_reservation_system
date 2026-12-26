import { useEffect, useState, type FormEvent } from "react";
import { apiContract, operationsContract } from "@mrs/openapi/contracts";
import type { ClientInferResponses } from "@ts-rest/core";
import { discoveryApi, screeningHref, showTime, type Show } from "@/api/discovery";
import { operationError, useOperations } from "@/api/operations";

type Venue = ClientInferResponses<typeof operationsContract.ownerCinemas, 200>["body"]["items"][number];
type Screen = Venue["screens"][number];
type Layout = Screen["layouts"][number];
type Feedback = { text: string; error: boolean };
const moviePageSize = 20;

type MoviePage = ClientInferResponses<typeof apiContract.Discovery.movies, 200>["body"];

function MoneyFields({ layout, currency }: { layout: Layout; currency: string }) {
  const validCurrency = /^[A-Z]{3}$/.test(currency);
  const digits = validCurrency
    ? new Intl.NumberFormat(undefined, { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? 2
    : 2;
  const step = digits === 0 ? "1" : (1 / 10 ** digits).toFixed(digits);
  return <fieldset>
    <legend>Seat prices {validCurrency && `(${currency})`}</legend>
    <div className="operations-fields">
      {layout.categories.map((category, index) => <label key={category}>{category}
        <input name={`price-${index}`} type="number" min="0" step={step} inputMode="decimal" placeholder={digits ? (0).toFixed(digits) : "0"} required />
      </label>)}
    </div>
  </fieldset>;
}

function PublishScreening({ venue, screen, layout, onPublished }: {
  venue: Venue; screen: Screen; layout: Layout; onPublished: () => void;
}) {
  const api = useOperations();
  const [title, setTitle] = useState("");
  const [search, setSearch] = useState("");
  const [offset, setOffset] = useState(0);
  const [movies, setMovies] = useState<MoviePage>();
  const [movie, setMovie] = useState<{ id: number; title: string }>();
  const [searchError, setSearchError] = useState("");
  const [currency, setCurrency] = useState("INR");
  const [busy, setBusy] = useState(false);
  const [feedback, setFeedback] = useState<Feedback>();
  const [publicLink, setPublicLink] = useState("");

  useEffect(() => {
    const controller = new AbortController();
    void discoveryApi.movies({ query: { title: search || undefined, offset, limit: moviePageSize }, fetchOptions: { signal: controller.signal } })
      .then((result) => {
        if (controller.signal.aborted) return;
        if (result.status === 200) setMovies(result.body);
        else setSearchError(operationError(result.body));
      }).catch(() => {
        if (!controller.signal.aborted) setSearchError("Could not load the movie catalogue.");
      });
    return () => controller.abort();
  }, [search, offset]);

  function findMovies(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const query = title.trim();
    if (query !== search || offset > 0) {
      setMovies(undefined);
      setSearchError("");
      setSearch(query);
      setOffset(0);
    }
  }

  async function publish(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!movie) return;
    const form = event.currentTarget;
    const fields = new FormData(form);
    const starts = String(fields.get("starts"));
    const ends = String(fields.get("ends"));
    setFeedback(undefined);
    setPublicLink("");
    if (ends <= starts) {
      setFeedback({ error: true, text: "End time must be later than start time. Use the next date for an overnight screening." });
      return;
    }
    const digits = new Intl.NumberFormat(undefined, { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? 2;
    const amounts = layout.categories.map((category, index) => {
      const [whole, fraction = ""] = String(fields.get(`price-${index}`)).split(".");
      const valid = /^\d+$/.test(whole) && /^\d*$/.test(fraction) && fraction.length <= digits;
      return [category, valid ? Number(whole + fraction.padEnd(digits, "0")) : NaN] as const;
    });
    if (amounts.some(([, amount]) => !Number.isSafeInteger(amount) || amount > 1501199875790165)) {
      setFeedback({ error: true, text: "Enter a valid price for each category using the currency's decimal places." });
      return;
    }
    setBusy(true);
    try {
      const result = await api.publishShow({ params: { id: screen.id }, body: {
        movie_id: String(movie.id), layout_id: layout.id, starts_local: starts, ends_local: ends,
        currency, prices: Object.fromEntries(amounts),
      } });
      if (result.status === 200) {
        const query = new URLSearchParams({
          screening: result.body.id, movie: String(movie.id), venue: venue.id, screening_date: starts.slice(0, 10),
        });
        setPublicLink(`/?${query.toString()}`);
        setFeedback({ error: false, text: `${movie.title} is published and available in screenings.` });
        form.reset();
        setMovie(undefined);
        onPublished();
      } else {
        setFeedback({ error: true, text: result.status === 422 && result.body.code === "INVALID_INVENTORY"
          ? "Check that the screening starts in the future and that each category has a valid price."
          : operationError(result.body) });
      }
    } catch {
      setFeedback({ error: true, text: "Could not confirm publication. Check upcoming screenings before retrying." });
      onPublished();
    } finally {
      setBusy(false);
    }
  }

  function showMoviePage(next: number) {
    setOffset(next);
    setMovies(undefined);
    setSearchError("");
  }

  return (
    <div className="schedule-form">
      <form className="operations-inline" onSubmit={findMovies}>
        <label>Find a movie
          <input type="search" value={title} onChange={(event) => setTitle(event.target.value)} placeholder="Search the local catalogue" />
        </label>
        <button className="secondary-action" disabled={busy}>Search catalogue</button>
      </form>
      {searchError && <p role="alert">{searchError}</p>}
      {!movies && !searchError && <p role="status">Loading catalogue…</p>}
      {movies && movies.items.length === 0 && <p>No movies found. Ask an admin to import the movie if it is missing.</p>}
      {movies && (
        <div className="operations-actions">
          {offset > 0 && <button className="secondary-action" type="button" disabled={busy} onClick={() => showMoviePage(Math.max(0, offset - movies.pagination.limit))}>Previous movies</button>}
          {movies.pagination.has_more && <button className="secondary-action" type="button" disabled={busy} onClick={() => showMoviePage(offset + movies.pagination.limit)}>More movies</button>}
        </div>
      )}
      <form className="operations-form" onSubmit={(event) => void publish(event)}>
        <fieldset disabled={busy}>
          <label>Movie
            <select required value={movie?.id ?? ""} onChange={(event) => {
              setMovie(movies?.items.find(({ id }) => String(id) === event.target.value));
            }}>
              <option value="">Choose a movie</option>
              {movie && !movies?.items.some(({ id }) => id === movie.id) && <option value={movie.id}>{movie.title}</option>}
              {movies?.items.map((entry) => <option key={entry.id} value={entry.id}>
                {entry.title}{entry.release_date ? ` (${entry.release_date.slice(0, 4)})` : ""}
              </option>)}
            </select>
          </label>
          <div className="operations-fields">
            <label>Start time<input name="starts" type="datetime-local" required aria-describedby="cinema-zone" /></label>
            <label>End time<input name="ends" type="datetime-local" required aria-describedby="cinema-zone" /></label>
            <label>Currency code<input value={currency} pattern="[A-Z]{3}" maxLength={3}
              onChange={(event) => setCurrency(event.target.value.toUpperCase())} required /></label>
          </div>
          <p id="cinema-zone">Times are local to {venue.name} ({venue.timezone}).</p>
          <MoneyFields layout={layout} currency={currency} />
          <button className="primary-action" disabled={busy || !movie}>
            {busy ? "Publishing…" : "Publish screening"}
          </button>
        </fieldset>
      </form>
      {feedback && <p role={feedback.error ? "alert" : "status"}>{feedback.text}</p>}
      {publicLink && <a className="secondary-action" href={publicLink}>View public screening</a>}
    </div>
  );
}

function ScreenSetup({ cinema, screen, onCreated }: {
  cinema: Venue;
  screen?: Screen;
  onCreated: (screenId: string) => void;
}) {
  const api = useOperations();
  const [busy, setBusy] = useState<"screen" | "layout">();
  const [feedback, setFeedback] = useState<Feedback>();

  async function createScreen(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    setBusy("screen");
    setFeedback(undefined);
    try {
      const result = await api.createScreen({ params: { id: cinema.id }, body: {
        name: String(new FormData(form).get("name")).trim(),
      } });
      if (result.status === 200) {
        form.reset();
        setFeedback({ error: false, text: "Screen added. Publish its seating layout before scheduling." });
        onCreated(result.body.id);
      } else setFeedback({ error: true, text: operationError(result.body) });
    } catch {
      setFeedback({ error: true, text: "Could not confirm screen creation." });
    } finally {
      setBusy(undefined);
    }
  }

  async function createLayout(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!screen) return;
    const fields = new FormData(event.currentTarget);
    const rowCount = Number(fields.get("rows"));
    const width = Number(fields.get("width"));
    const category = String(fields.get("category")).trim();
    const seats = Array.from({ length: rowCount * width }, (_, index) => ({
      row: String.fromCharCode(65 + Math.floor(index / width)),
      label: String(index % width + 1), category,
      row_position: Math.floor(index / width) + 1, column_position: index % width + 1,
    }));
    setBusy("layout");
    setFeedback(undefined);
    try {
      const result = await api.publishLayout({ params: { id: screen.id }, body: { seats } });
      if (result.status === 200) {
        setFeedback({ error: false, text: "Layout published. It is ready to use for a screening." });
        onCreated(screen.id);
      } else setFeedback({ error: true, text: operationError(result.body) });
    } catch {
      setFeedback({ error: true, text: "Could not confirm layout publication. Check the screen before retrying." });
    } finally {
      setBusy(undefined);
    }
  }

  return (
    <details className="operations-panel operations-details" open={!screen || !screen.layouts.length}>
      <summary>Set up a screen</summary>
      <form className="operations-inline" onSubmit={(event) => void createScreen(event)}>
        <label>Screen name<input name="name" maxLength={120} required /></label>
        <button className="secondary-action" disabled={Boolean(busy)}>{busy === "screen" ? "Adding…" : "Add screen"}</button>
      </form>
      {screen && !screen.layouts.length && <form className="operations-form" onSubmit={(event) => void createLayout(event)}>
        <h3>Starter layout for {screen.name}</h3>
        <p>Create a rectangular layout with one category.</p>
        <div className="operations-fields">
          <label>Rows<input name="rows" defaultValue="6" type="number" min="1" max="26" required /></label>
          <label>Seats per row<input name="width" defaultValue="10" type="number" min="1" max="50" required /></label>
          <label>Seat category<input name="category" defaultValue="Standard" maxLength={120} required /></label>
        </div>
        <button className="secondary-action" disabled={Boolean(busy)}>{busy === "layout" ? "Publishing…" : "Publish layout"}</button>
      </form>}
      {feedback && <p role={feedback.error ? "alert" : "status"}>{feedback.text}</p>}
    </details>
  );
}

function Upcoming({ cinemaId, revision }: { cinemaId: string; revision: number }) {
  const [shows, setShows] = useState<Show[]>();
  const [error, setError] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    void discoveryApi.shows({ query: { cinema_id: Number(cinemaId), limit: 10 }, fetchOptions: { signal: controller.signal } })
      .then((result) => {
        if (controller.signal.aborted) return;
        if (result.status === 200) {
          setShows(result.body.items);
          setError("");
        } else setError(operationError(result.body));
      }).catch(() => {
        if (!controller.signal.aborted) setError("Could not load upcoming screenings.");
      });
    return () => controller.abort();
  }, [cinemaId, revision]);

  return <section className="operations-panel" aria-labelledby="upcoming-heading">
    <h2 id="upcoming-heading">Upcoming screenings</h2>
    {error ? <p role="alert">{error}</p> : !shows ? <p role="status">Loading screenings…</p>
      : shows.length === 0 ? <p>No upcoming screenings at this cinema.</p>
        : <ul className="operations-list">{shows.map((show) => <li key={show.id}>
          <a href={'/' + screeningHref(new URLSearchParams(), show)}>{show.title}</a>
          <span>{show.screen} · {showTime(show, { dateStyle: "medium", timeStyle: "short" })}</span>
        </li>)}</ul>}
  </section>;
}

export function OwnerDashboard() {
  const api = useOperations();
  const [venues, setVenues] = useState<Venue[]>();
  const [error, setError] = useState("");
  const [refresh, setRefresh] = useState(0);
  const [published, setPublished] = useState(0);
  const [cinemaId, setCinemaId] = useState("");
  const [screenId, setScreenId] = useState("");
  const [layoutId, setLayoutId] = useState("");

  useEffect(() => {
    const controller = new AbortController();
    void api.ownerCinemas({ fetchOptions: { signal: controller.signal } }).then((result) => {
      if (controller.signal.aborted) return;
      if (result.status === 200) {
        setVenues(result.body.items);
        setError("");
      } else {
        setVenues(undefined);
        setError(operationError(result.body));
      }
    }).catch(() => {
      if (!controller.signal.aborted) setError("Could not load your cinemas.");
    });
    return () => controller.abort();
  }, [api, refresh]);

  const cinema = venues?.find(({ id }) => id === cinemaId) ?? venues?.[0];
  const screen = cinema?.screens.find(({ id }) => id === screenId) ?? cinema?.screens[0];
  const layout = screen?.layouts.find(({ id }) => id === layoutId) ?? screen?.layouts[0];

  return (
    <div className="operations">
      <header className="operations-title"><h1>Cinema owner dashboard</h1></header>
      {error && <p role="alert">{error}</p>}
      {!venues && !error && <p role="status">Loading your cinemas…</p>}
      {venues && !cinema && <p>No cinema is assigned to your account. An admin can add a cinema for you.</p>}
      {cinema && <div className="operations-columns">
        <div className="operations-stack">
          <section className="operations-panel" aria-labelledby="schedule-heading">
            <h2 id="schedule-heading">Schedule a screening</h2>
            <div className="operations-fields">
              <label>Cinema<select value={cinema.id} onChange={(event) => {
                setCinemaId(event.target.value);
                setScreenId("");
                setLayoutId("");
              }}>
                {venues?.map((venue) => <option key={venue.id} value={venue.id}>{venue.name} · {venue.city}</option>)}
              </select></label>
              {screen && <label>Screen<select value={screen.id} onChange={(event) => {
                setScreenId(event.target.value);
                setLayoutId("");
              }}>
                {cinema.screens.map((entry) => <option key={entry.id} value={entry.id}>{entry.name}</option>)}
              </select></label>}
              {layout && <label>Published layout<select value={layout.id} onChange={(event) => setLayoutId(event.target.value)}>
                {screen?.layouts.map((entry) => <option key={entry.id} value={entry.id}>Version {entry.version}</option>)}
              </select></label>}
            </div>
            {screen && layout ? <PublishScreening key={layout.id} venue={cinema} screen={screen} layout={layout}
              onPublished={() => setPublished((value) => value + 1)} />
              : <p>{screen ? "Publish a seat layout for this screen to continue." : "Add a screen and publish its seat layout to continue."}</p>}
          </section>
          <ScreenSetup key={cinema.id} cinema={cinema} screen={screen} onCreated={(id) => {
            setScreenId(id);
            setLayoutId("");
            setRefresh((value) => value + 1);
          }} />
        </div>
        <Upcoming key={cinema.id} cinemaId={cinema.id} revision={published} />
      </div>}
    </div>
  );
}
