import { useEffect, useState, type FormEvent } from "react";
import { apiContract } from "@mrs/openapi/contracts";
import { initClient, type ClientInferRequest, type ClientInferResponses } from "@ts-rest/core";
import { API_URL } from "@/config/env";
import { SeatCheckout } from "@/Checkout";
import { formatMoney as money } from "@/api/commerce";
import "./discovery.css";

const api = initClient(apiContract, { baseUrl: API_URL, baseHeaders: {} }).Discovery;
type Filters = NonNullable<ClientInferRequest<typeof apiContract.Discovery.shows>["query"]>;
type Results = ClientInferResponses<typeof apiContract.Discovery.shows, 200>["body"];
type SeatMap = ClientInferResponses<typeof apiContract.Discovery.seats, 200>["body"];
function SeatPicker({ show, checkout }: { show: Results["items"][number]; checkout: boolean }) {
  const [map, setMap] = useState<SeatMap>();
  const [selected, setSelected] = useState<number[]>([]);
  const [refresh, setRefresh] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    api.seats({ params: { id: show.id }, fetchOptions: { signal: controller.signal } })
      .then((result) => {
        if (controller.signal.aborted) return;
        if (result.status !== 200) throw new Error();
        const seats = result.body.seats;
        const available = new Set(seats.filter((seat) => seat.available).map((seat) => seat.id));
        setMap(result.body);
        setSelected((current) => current.filter((id) => available.has(id)));
        setError("");
      })
      .catch(() => {
        if (!controller.signal.aborted) setError("Could not load current seats.");
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [show.id, refresh]);

  const chosen = map?.seats.filter((seat) => selected.includes(seat.id)) ?? [];
  return (
    <section className="seat-picker" aria-label={`Seats for ${show.title}`}>
      <div className="seat-picker-heading">
        <h3>Choose up to six seats</h3>
        <button type="button" disabled={loading} onClick={() => {
          setLoading(true);
          setRefresh(refresh + 1);
        }}>Refresh seats</button>
      </div>
      <p>Selections stay on this device and do not reserve seats.</p>
      {loading && <p role="status">Checking availability…</p>}
      {error && <p role="alert">{error}</p>}
      {map && <>
        <p>Checked at {new Date(map.as_of).toLocaleTimeString()}</p>
        <div className="seat-scroll">
          <div className="seat-grid">
            {map.seats.map((seat) => (
              <button type="button" key={seat.id}
                style={{ gridColumn: seat.column_position, gridRow: seat.row_position }}
                disabled={!seat.available || loading || Boolean(error) || (selected.length >= 6 && !selected.includes(seat.id))}
                aria-pressed={selected.includes(seat.id)}
                aria-label={`Row ${seat.row}, seat ${seat.label}, ${seat.category}, ${money(seat.amount, map.currency)}${seat.available ? "" : ", unavailable"}`}
                onClick={() => setSelected((current) => current.includes(seat.id)
                  ? current.filter((id) => id !== seat.id)
                  : current.length < 6 ? [...current, seat.id] : current)}
              >{seat.row}{seat.label}</button>
            ))}
          </div>
        </div>
        {chosen.length > 0 && <p aria-live="polite">
          {chosen.map((seat) => ` ${seat.row}${seat.label}`.trim()).join(", ")} · {money(chosen.reduce((sum, seat) => sum + seat.amount, 0), map.currency)}
        </p>}
        {checkout && <SeatCheckout show={show.id} seats={chosen} refresh={() => {
          setLoading(true);
          setRefresh((value) => value + 1);
        }} />}
      </>}
    </section>
  );
}

export function Discovery({ checkout = false }: { checkout?: boolean }) {
  const [filters, setFilters] = useState<Filters>({ limit: 20, offset: 0 });
  const [results, setResults] = useState<Results>();
  const [open, setOpen] = useState<number>();
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    const controller = new AbortController();
    api.shows({ query: filters, fetchOptions: { signal: controller.signal } })
      .then((result) => {
        if (controller.signal.aborted) return;
        if (result.status === 422) {
          setError("Check the filters and choose an end time later than the start time.");
          return;
        }
        if (result.status !== 200) throw new Error();
        setResults(result.body);
      })
      .catch(() => {
        if (!controller.signal.aborted) setError("Could not load screenings.");
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [filters]);

  function search(next: Filters) {
    setLoading(true);
    setError("");
    setOpen(undefined);
    setFilters(next);
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const fields = new FormData(event.currentTarget);
    const field = (key: string) => String(fields.get(key) ?? "").trim() || undefined;
    const number = (key: string) => field(key) === undefined ? undefined : Number(field(key));
    search({
      limit: 20, offset: 0,
      title: field("title"), city: field("city"), cinema: field("cinema"), genre: field("genre"),
      language: field("language"), date: field("date"),
      from_time: field("from_time"), until_time: field("until_time"),
      min_seats: number("min_seats"), max_price: number("max_price"),
      sort: field("sort") as Filters["sort"],
    });
  }

  return (
    <section className="discovery" aria-label="Find screenings">
      <form className="show-filters" onSubmit={submit}>
        <label>Movie title<input name="title" type="search" /></label>
        <label>City<input name="city" /></label>
        <label>Cinema<input name="cinema" /></label>
        <label>Date<input name="date" type="date" /></label>
        <label>Minimum seats<input name="min_seats" type="number" min="0" max="5000" /></label>
        <label>Genre<input name="genre" /></label>
        <label>Language code<input name="language" placeholder="en" /></label>
        <label>From local time<input name="from_time" type="time" /></label>
        <label>Until local time<input name="until_time" type="time" /></label>
        <label>Maximum price in minor units<input name="max_price" type="number" min="0" max={Number.MAX_SAFE_INTEGER} /></label>
        <label>Sort by<select name="sort">
          <option value="start">Start time</option>
          <option value="popularity">Popularity</option>
          <option value="release_date">Release date</option>
          <option value="price">Lowest price</option>
        </select></label>
        <button type="submit">Find screenings</button>
      </form>
      {loading && <p role="status">Loading screenings…</p>}
      {error && <p role="alert">{error}</p>}
      {!loading && !error && results && <>
        <h2>Screenings</h2>
        {results.items.length === 0 && <p>No screenings match your filters.</p>}
        <ul className="show-list">
          {results.items.map((show) => (
            <li key={show.id}>
              <h3>{show.title}</h3>
              <p>{show.cinema} · {show.city} · {show.screen}</p>
              <p>{new Date(show.starts_at).toLocaleString(undefined, { timeZone: show.timezone, timeZoneName: "short" })} · From {money(show.starting_price, show.currency)}</p>
              <p>{show.available_seats} seats available at {new Date(show.as_of).toLocaleTimeString()}</p>
              <button type="button" aria-expanded={open === show.id}
                onClick={() => setOpen(open === show.id ? undefined : show.id)}>
                {open === show.id ? "Close seat map" : "View seats"}
              </button>
              {open === show.id && <SeatPicker show={show} checkout={checkout} />}
            </li>
          ))}
        </ul>
        {(results.pagination.offset > 0 || results.pagination.has_more) && <nav className="show-pages" aria-label="Screening pages">
          <button type="button" disabled={results.pagination.offset === 0}
            onClick={() => search({ ...filters, offset: Math.max(0, results.pagination.offset - results.pagination.limit) })}>Previous</button>
          <button type="button" disabled={!results.pagination.has_more}
            onClick={() => search({ ...filters, offset: results.pagination.offset + results.pagination.limit })}>Next</button>
        </nav>}
      </>}
      <footer>Movie data from TMDB. This product uses the TMDB API but is not endorsed or certified by TMDB.</footer>
    </section>
  );
}
