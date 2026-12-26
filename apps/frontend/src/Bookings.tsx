import { QRCodeCanvas } from "qrcode.react";
import { useEffect, useRef, useState } from "react";
import type { ClientInferResponses } from "@ts-rest/core";
import { commerceContract } from "@mrs/openapi/contracts";
import { formatMoney, refreshUpcomingTickets, useCommerce, useUpcomingTickets } from "@/api/commerce";
import { bookingHistoryUrl, ticketUrl } from "@/bookingRoutes";

type Page = ClientInferResponses<typeof commerceContract.bookings, 200>["body"];

export function BookingTicket({ id }: { id: string }) {
  const api = useCommerce();
  const [ticket, setTicket] = useState<string>();
  const [message, setMessage] = useState("Loading ticket…");
  useEffect(() => {
    const controller = new AbortController();
    void api.ticket({ params: { id }, fetchOptions: { signal: controller.signal, cache: "no-store" } })
      .then((result) => {
        if (controller.signal.aborted) return;
        if (result.status === 200) setTicket(result.body.token);
        else {
          setMessage("Ticket is unavailable.");
          refreshUpcomingTickets();
        }
      })
      .catch(() => { if (!controller.signal.aborted) setMessage("Could not load ticket."); });
    return () => controller.abort();
  }, [api, id]);
  return <section className="ticket-stub" aria-labelledby="ticket-title">
    <header><h1 id="ticket-title">Group admission ticket</h1></header>
    <div className="ticket-body">
      {ticket ? <><QRCodeCanvas value={ticket} size={256} marginSize={4} title="Group admission QR code" />
        <p>Present this code at the cinema to admit your group.</p></> : <p role="status">{message}</p>}
    </div>
    <footer><a className="secondary-action" href={bookingHistoryUrl}>Booking history</a></footer>
  </section>;
}

export function UpcomingTickets() {
  const [cursor, setCursor] = useState<string>();
  const [revision, setRevision] = useState(0);
  const heading = useRef<HTMLHeadingElement>(null);

  function loadPage(next?: string) {
    heading.current?.focus();
    setCursor(next);
    setRevision((value) => value + 1);
  }

  return <section className="management-panel" aria-labelledby="upcoming-tickets-title">
    <h1 id="upcoming-tickets-title" tabIndex={-1} ref={heading}>Upcoming tickets</h1>
    <a className="text-action" href={bookingHistoryUrl}>Booking history</a>
    <UpcomingTicketPage key={revision} cursor={cursor} loadPage={loadPage} />
  </section>;
}

function UpcomingTicketPage({ cursor, loadPage }: { cursor?: string; loadPage: (next?: string) => void }) {
  const { page, failed } = useUpcomingTickets(20, cursor);
  const next = page?.pagination.next_cursor;
  return <>
    <p role="status">
      {failed ? "Could not load upcoming tickets." : !page ? "Checking upcoming tickets…"
        : page.items.length === 0 ? cursor ? "No more upcoming tickets." : "You have no upcoming tickets." : null}
    </p>
    {!!page?.items.length && <ul className="management-list">{page.items.map((ticket) => <li key={ticket.booking_id}>
      <h2>{ticket.title}</h2>
      <p>{ticket.cinema_name} · <time dateTime={ticket.starts_at}>{new Date(ticket.starts_at).toLocaleString()}</time></p>
      <a className="primary-action" href={ticketUrl(ticket.booking_id)}>View ticket</a>
    </li>)}</ul>}
    {(cursor || next || failed) && <div className="status-actions">
      {cursor && <button className="secondary-action" type="button" onClick={() => loadPage()}>First page</button>}
      {next && <button className="secondary-action" type="button" onClick={() => loadPage(next)}>Next page</button>}
      {failed && <button className="secondary-action" type="button" onClick={() => loadPage(cursor)}>Try again</button>}
    </div>}
  </>;
}

export function Bookings() {
  const api = useCommerce();
  const [page, setPage] = useState<Page>();
  const [cursor, setCursor] = useState<string>();
  const [refresh, setRefresh] = useState(0);
  const [message, setMessage] = useState("");
  const [cancelling, setCancelling] = useState<string>();
  useEffect(() => {
    const controller = new AbortController();
    void api.bookings({ query: { cursor }, fetchOptions: { signal: controller.signal } })
      .then((result) => {
        if (controller.signal.aborted) return;
        if (result.status === 200) setPage(result.body);
        else setMessage("Booking history is unavailable.");
      })
      .catch(() => { if (!controller.signal.aborted) setMessage("Could not load booking history."); });
    return () => controller.abort();
  }, [api, cursor, refresh]);

  async function cancel(id: string) {
    setMessage("");
    try {
      const result = await api.cancelBooking({ params: { id } });
      if (result.status === 200) {
        setRefresh((value) => value + 1);
        refreshUpcomingTickets();
      }
      else setMessage("This booking could not be cancelled.");
    } catch {
      setMessage("Cancellation status is uncertain. Refresh your booking history.");
    }
    setCancelling(undefined);
  }

  return <section className="management-panel" aria-labelledby="booking-history-title">
    <h1 id="booking-history-title">Booking history</h1>
    {message && <p role="status">{message}</p>}
    {page?.items.length === 0 && <p>No bookings yet.</p>}
    {page && <ul className="management-list">{page.items.map((booking) => <li key={booking.id}>
      <h3>{booking.title}</h3>
      <p>{new Date(booking.starts_at).toLocaleString()} · {booking.seats.length} seats · {formatMoney(booking.total, booking.currency)}</p>
      <p>{booking.state.toLowerCase()} · Payment {booking.payment_state.toLowerCase()}
        {booking.refund_state && ` · Refund ${booking.refund_state.toLowerCase()}`}</p>
      {booking.state === "CONFIRMED" && <div className="status-actions">
        <a className="primary-action" href={ticketUrl(booking.id)}>View ticket</a>
        {cancelling === booking.id
          ? <><button className="secondary-action" type="button" onClick={() => void cancel(booking.id)}>Confirm cancellation</button>
            <button className="secondary-action" type="button" onClick={() => setCancelling(undefined)}>Keep booking</button></>
          : <button className="secondary-action" type="button" onClick={() => setCancelling(booking.id)}>Cancel booking</button>}
      </div>}
    </li>)}</ul>}
    <div className="status-actions">
      {cursor && <button className="secondary-action" type="button" onClick={() => setCursor(undefined)}>Newest bookings</button>}
      {page?.pagination.next_cursor && <button className="secondary-action" type="button" onClick={() => setCursor(page.pagination.next_cursor)}>Older bookings</button>}
    </div>
  </section>;
}
