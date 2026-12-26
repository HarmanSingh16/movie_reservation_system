import { useState, type FormEvent } from "react";
import { refreshUpcomingTickets, useCommerce } from "@/api/commerce";

export function TicketAdmission() {
  const api = useCommerce();
  const [status, setStatus] = useState("");
  const [busy, setBusy] = useState(false);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const fields = new FormData(form);
    setBusy(true);
    try {
      const result = await api.redeem({ body: {
        cinema_id: String(fields.get("cinema")), show_id: String(fields.get("show")),
        token: String(fields.get("ticket") ?? "").trim(),
      } });
      if (result.status === 200) refreshUpcomingTickets();
      setStatus(result.status === 200 ? "Group admitted." : "Admission could not be verified.");
    } catch {
      setStatus("Admission status is unavailable.");
    } finally {
      const ticket = form.elements.namedItem("ticket");
      if (ticket instanceof HTMLInputElement) ticket.value = "";
      setBusy(false);
    }
  }
  return <section className="management-panel" aria-labelledby="admission-title">
    <h1 id="admission-title">Verify admission</h1>
    <form onSubmit={(event) => void submit(event)}>
      <label>Cinema ID<input name="cinema" inputMode="numeric" pattern="[1-9][0-9]*" required /></label>
      <label>Show ID<input name="show" inputMode="numeric" pattern="[1-9][0-9]*" required /></label>
      <label>Scan group QR code<input name="ticket" type="password" autoComplete="off" required /></label>
      <button className="primary-action" type="submit" disabled={busy}>Verify and admit</button>
    </form>
    {status && <p role="status">{status}</p>}
  </section>;
}
