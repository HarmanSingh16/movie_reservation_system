import { useEffect, useState, type FormEvent } from "react";
import { operationsContract } from "@mrs/openapi/contracts";
import type { ClientInferResponses } from "@ts-rest/core";
import { operationError, useOperations } from "@/api/operations";
import { OwnerApplicationQueue } from "@/operations/OwnerApplications";

type Movie = ClientInferResponses<typeof operationsContract.previewMovie, 200>["body"];
type OwnerPage = ClientInferResponses<typeof operationsContract.approvedOwners, 200>["body"];
type Feedback = { text: string; error: boolean };

export function AdminDashboard() {
  const api = useOperations();
  const [tmdbId, setTmdbId] = useState("");
  const [preview, setPreview] = useState<Movie>();
  const [imported, setImported] = useState(false);
  const [busy, setBusy] = useState<"preview" | "import">();
  const [feedback, setFeedback] = useState<Feedback>();
  const [ownersRevision, setOwnersRevision] = useState(0);

  async function previewMovie(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy("preview");
    setPreview(undefined);
    setFeedback(undefined);
    try {
      const result = await api.previewMovie({ params: { id: tmdbId.trim() } });
      if (result.status === 200) setPreview(result.body);
      else setFeedback({ error: true, text: operationError(result.body) });
    } catch {
      setFeedback({ error: true, text: "Could not preview the movie. Try again." });
    } finally {
      setBusy(undefined);
    }
  }

  async function importMovie() {
    if (!preview) return;
    setBusy("import");
    setFeedback(undefined);
    try {
      const result = await api.importMovie({ body: { external_id: preview.external_id } });
      if (result.status === 200) {
        setImported(true);
        setFeedback({ error: false, text: `${preview.title} is in the catalogue and ready to schedule.` });
      } else setFeedback({ error: true, text: operationError(result.body) });
    } catch {
      setFeedback({ error: true, text: "Could not confirm the import. You can safely retry." });
    } finally {
      setBusy(undefined);
    }
  }

  return (
    <div className="operations">
      <header className="operations-title"><h1>Admin dashboard</h1></header>
      <OwnerApplicationQueue onApproved={() => setOwnersRevision((value) => value + 1)} />
      <section className="operations-panel" aria-labelledby="import-heading">
        <h2 id="import-heading">Import a movie</h2>
        <form className="operations-inline" onSubmit={(event) => void previewMovie(event)}>
          <label>TMDB movie ID
            <input required type="text" inputMode="numeric" pattern="[1-9][0-9]{0,18}" value={tmdbId}
              disabled={Boolean(busy)} onChange={(event) => {
                setTmdbId(event.target.value);
                setPreview(undefined);
                setImported(false);
                setFeedback(undefined);
              }} />
          </label>
          <button className="secondary-action" disabled={Boolean(busy) || imported}>
            {busy === "preview" ? "Loading preview…" : "Preview movie"}
          </button>
        </form>
        {preview && <div className="movie-preview">
          <h3>{preview.title}</h3>
          <div className="movie-meta">
            {preview.release_date && <time dateTime={preview.release_date}>{preview.release_date}</time>}
            {preview.runtime_minutes && <span>{preview.runtime_minutes} min</span>}
            {preview.genres.length > 0 && <span>{preview.genres.join(", ")}</span>}
          </div>
          {preview.overview && <p>{preview.overview}</p>}
          <button type="button" className="primary-action" disabled={Boolean(busy) || imported}
            onClick={() => void importMovie()}>{busy === "import" ? "Importing…" : imported ? "In catalogue" : "Import movie"}</button>
        </div>}
        {feedback && <p role={feedback.error ? "alert" : "status"}>{feedback.text}</p>}
      </section>
      <CinemaSetup ownersRevision={ownersRevision} />
    </div>
  );
}

function CinemaSetup({ ownersRevision }: { ownersRevision: number }) {
  const api = useOperations();
  const [open, setOpen] = useState(false);
  const [page, setPage] = useState<OwnerPage>();
  const [offset, setOffset] = useState(0);
  const [loadError, setLoadError] = useState("");
  const [busy, setBusy] = useState(false);
  const [feedback, setFeedback] = useState<Feedback>();
  useEffect(() => {
    if (!open) return;
    const controller = new AbortController();
    void api.approvedOwners({ query: { offset }, fetchOptions: { signal: controller.signal } })
      .then((result) => {
        if (controller.signal.aborted) return;
        if (result.status === 200) {
          setPage(result.body);
          setLoadError("");
        }
        else setLoadError(operationError(result.body));
      }).catch(() => {
        if (!controller.signal.aborted) setLoadError("Could not load approved owners.");
      });
    return () => controller.abort();
  }, [api, offset, open, ownersRevision]);

  async function createCinema(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const fields = new FormData(form);
    setBusy(true);
    setFeedback(undefined);
    try {
      const result = await api.createCinema({ body: {
        owner_id: String(fields.get("owner")), name: String(fields.get("name")).trim(),
        city: String(fields.get("city")).trim(), timezone: String(fields.get("timezone")).trim(),
      } });
      if (result.status === 200) {
        form.reset();
        setFeedback({ error: false, text: "Cinema created. The assigned owner can now set up a screen." });
      } else setFeedback({ error: true, text: operationError(result.body) });
    } catch {
      setFeedback({ error: true, text: "Could not confirm cinema creation. Check with the owner before retrying." });
    } finally {
      setBusy(false);
    }
  }

  function changePage(next: number) {
    setPage(undefined);
    setLoadError("");
    setOffset(next);
  }

  return (
    <details className="operations-panel operations-details" onToggle={(event) => setOpen(event.currentTarget.open)}>
      <summary>Set up a cinema</summary>
      {loadError && <p role="alert">{loadError}</p>}
      {open && !page && !loadError && <p role="status">Loading approved owners…</p>}
      {page && !page.items.length && <p>No approved cinema owners are available.</p>}
      {page && page.items.length > 0 && (
        <form className="operations-form" onSubmit={(event) => void createCinema(event)}>
          <label>Approved owner<select name="owner" required defaultValue="">
            <option value="">Choose an owner</option>
            {page.items.map((owner) => <option key={owner.id} value={owner.id}>{owner.name || `Owner ${owner.id}`} · {owner.id}</option>)}
          </select></label>
          <div className="operations-actions">
            {offset > 0 && <button type="button" className="secondary-action" onClick={() => changePage(Math.max(0, offset - page.pagination.limit))}>Previous owners</button>}
            {page.pagination.has_more && <button type="button" className="secondary-action" onClick={() => changePage(offset + page.pagination.limit)}>More owners</button>}
          </div>
          <div className="operations-fields">
            <label>Cinema name<input name="name" maxLength={120} required /></label>
            <label>City<input name="city" maxLength={120} required /></label>
            <label>Time zone<input name="timezone" maxLength={120} placeholder="Asia/Kolkata" required /></label>
          </div>
          <button className="primary-action" disabled={busy}>{busy ? "Creating…" : "Create cinema"}</button>
        </form>
      )}
      {feedback && <p role={feedback.error ? "alert" : "status"}>{feedback.text}</p>}
    </details>
  );
}
