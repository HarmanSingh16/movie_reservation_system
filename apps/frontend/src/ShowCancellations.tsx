import { useState, type FormEvent } from "react";
import type { ClientInferResponses } from "@ts-rest/core";
import { commerceContract } from "@mrs/openapi/contracts";
import { refreshUpcomingTickets, useCommerce } from "@/api/commerce";

type Progress = ClientInferResponses<typeof commerceContract.cancellationStatus, 200>["body"];

export function ShowCancellations() {
  const api = useCommerce();
  const [id, setId] = useState("");
  const [confirm, setConfirm] = useState(false);
  const [busy, setBusy] = useState(false);
  const [progress, setProgress] = useState<Progress>();
  const [message, setMessage] = useState("");

  async function check(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setMessage("");
    try {
      if (confirm) {
        const result = await api.cancelShow({ params: { id } });
        setConfirm(false);
        if (result.status !== 202) {
          setMessage("The screening could not be cancelled.");
          return;
        }
        refreshUpcomingTickets();
      }
      const result = await api.cancellationStatus({ params: { id } });
      if (result.status === 200) setProgress(result.body);
      else setMessage("No cancellation progress is available for this screening.");
    } catch {
      setMessage("Could not verify the screening status.");
    } finally {
      setBusy(false);
    }
  }
  return <section className="management-panel" aria-labelledby="show-cancellation-title">
    <h1 id="show-cancellation-title">Screening cancellation</h1>
    <form onSubmit={(event) => void check(event)}>
      <label>Show ID<input value={id} inputMode="numeric" pattern="[1-9][0-9]*" required
        onChange={(event) => { setId(event.target.value); setProgress(undefined); setConfirm(false); }} /></label>
      {confirm ? <>
        <p>Cancel this screening and close admission? Paid bookings will be refunded.</p>
        <button className="primary-action" type="submit" disabled={busy}>Confirm screening cancellation</button>
        <button className="secondary-action" type="button" disabled={busy} onClick={() => setConfirm(false)}>Back</button>
      </> : <>
        <button className="secondary-action" type="submit" disabled={busy}>Check cancellation progress</button>
        <button className="secondary-action" type="button" disabled={busy || !id} onClick={() => setConfirm(true)}>Cancel screening</button>
      </>}
    </form>
    {message && <p role="status">{message}</p>}
    {progress && <dl aria-live="polite">
      <dt>Processing stage</dt><dd>{progress.phase}</dd>
      <dt>Holds released</dt><dd>{progress.processed_holds}</dd>
      <dt>Bookings cancelled</dt><dd>{progress.processed_bookings}</dd>
      <dt>Unresolved payment attempts</dt><dd>{progress.unresolved_attempts}</dd>
      <dt>Refunds pending</dt><dd>{progress.pending_refunds}</dd>
      <dt>Refunds completed</dt><dd>{progress.completed_refunds}</dd>
      <dt>Cases needing review</dt><dd>{progress.exceptions}</dd>
    </dl>}
  </section>;
}
