import { useEffect, useState } from "react";
import { ArrowLeft } from "lucide-react";
import { discoveryApi, screeningsHref, showTime, type Show } from "@/api/discovery";
import { SeatPicker, type SeatAccess } from "@/SeatPicker";

export function Screening({ query, access }: {
  query: URLSearchParams;
  access: SeatAccess;
}) {
  const id = Number(query.get("screening"));
  const movie = Number(query.get("movie"));
  const cinema = Number(query.get("venue"));
  const date = query.get("screening_date") ?? "";
  const back = screeningsHref(query);
  const [result, setResult] = useState<{ show: Show } | { error: string }>();

  useEffect(() => {
    const controller = new AbortController();

    async function findScreening() {
      if (![id, movie, cinema].every((value) => Number.isSafeInteger(value) && value > 0)
        || !/^\d{4}-\d{2}-\d{2}$/.test(date)) {
        return { error: "This screening link is unavailable." };
      }
      let offset = 0;
      while (!controller.signal.aborted) {
        const response = await discoveryApi.shows({
          query: { movie_id: movie, cinema_id: cinema, date, limit: 100, offset },
          fetchOptions: { signal: controller.signal },
        });
        if (response.status !== 200) throw new Error();
        const show = response.body.items.find((item) => item.id === id);
        if (show) return { show };
        const page = response.body.pagination;
        if (!page.has_more || page.limit <= 0 || page.offset + page.limit <= offset) break;
        offset = page.offset + page.limit;
      }
      return { error: "This screening is no longer listed." };
    }

    void findScreening().then((next) => {
      if (!controller.signal.aborted) setResult(next);
    }).catch(() => {
      if (!controller.signal.aborted) setResult({ error: "Could not load this screening. Try again." });
    });
    return () => controller.abort();
  }, [id, movie, cinema, date]);

  const show = result && "show" in result ? result.show : undefined;

  return (
    <div className="screening">
      <a className="back-link" href={back}><ArrowLeft size={16} aria-hidden="true" /> All showtimes</a>
      <div className="screening-heading">
        <h1>{show?.title ?? "Screening"}</h1>
        {show && <p>{showTime(show, { dateStyle: "full", timeStyle: "short" })} · {show.cinema} · {show.city} · {show.screen}</p>}
      </div>
      {!result && <p role="status">Loading screening…</p>}
      {result && "error" in result && <div className="flow-message">
        <p role="alert">{result.error}</p>
        <a className="secondary-action" href={window.location.href}>Reload screening</a>
      </div>}
      {show && <SeatPicker
        key={access.mode === "member" ? `${show.id}:${access.accountId}` : show.id}
        show={show}
        access={access}
      />}
    </div>
  );
}
