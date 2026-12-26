import type { ClientInferResponses } from "@ts-rest/core";
import { commerceContract } from "@mrs/openapi/contracts";
import { useEffect, useState } from "react";
import { formatMoney, refreshUpcomingTickets, useCommerce } from "@/api/commerce";
import type { SeatMap } from "@/api/discovery";

type CheckoutResult = ClientInferResponses<typeof commerceContract.startPayment, 200>["body"];
type Hold = ClientInferResponses<typeof commerceContract.reserve, 200>["body"];
type Status = ClientInferResponses<typeof commerceContract.status, 200>["body"];
type RazorpayOptions = {
  key: string;
  order_id: string;
  amount: number;
  currency: string;
  name: string;
  handler: () => void;
  modal: { ondismiss: () => void };
};
type RazorpayConstructor = new (options: RazorpayOptions) => { open: () => void };
const razorpayWindow = window as Window & { Razorpay?: RazorpayConstructor };
let checkoutScript: Promise<RazorpayConstructor> | undefined;

function loadRazorpay(): Promise<RazorpayConstructor> {
  if (razorpayWindow.Razorpay) return Promise.resolve(razorpayWindow.Razorpay);
  checkoutScript ??= new Promise<RazorpayConstructor>((resolve, reject) => {
    const script = document.createElement("script");
    script.src = "https://checkout.razorpay.com/v1/checkout.js";
    script.onload = () => razorpayWindow.Razorpay ? resolve(razorpayWindow.Razorpay) : reject(new Error());
    script.onerror = () => reject(new Error());
    document.head.appendChild(script);
  }).catch((error: unknown) => {
    checkoutScript = undefined;
    throw error;
  });
  return checkoutScript;
}

function checkoutLink(id: string) {
  const query = new URLSearchParams(window.location.search);
  query.set("reservation", id);
  return '?' + query.toString();
}

function resumeLink() {
  const query = new URLSearchParams(window.location.search);
  query.delete("reservation");
  return query.has("screening") ? '?' + query.toString() : window.location.pathname;
}

export function CheckoutStatus({ id, inline = false, onStatus }: {
  id: string;
  inline?: boolean;
  onStatus?: (status: Status) => void;
}) {
  const api = useCommerce();
  const [status, setStatus] = useState<Status>();
  const [pending, setPending] = useState(false);
  const [unavailable, setUnavailable] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    const start = performance.now();
    let timer: number | undefined;
    const deadline = window.setTimeout(() => {
      controller.abort();
      window.clearTimeout(timer);
      setPending(true);
    }, 30_000);
    function schedule() {
      const elapsed = performance.now() - start;
      if (elapsed >= 30_000) setPending(true);
      else timer = window.setTimeout(() => void read(), Math.min(30_000 - elapsed, elapsed < 10_000 ? 2_000 : 5_000));
    }
    async function read() {
      try {
        const result = await api.status({ params: { id }, fetchOptions: { signal: controller.signal } });
        if (controller.signal.aborted) return;
        if (result.status === 404 || result.status === 401 || result.status === 403) {
          setUnavailable(true);
          window.clearTimeout(deadline);
          return;
        }
        if (result.status === 200) {
          setStatus(result.body);
          onStatus?.(result.body);
          if (result.body.booking_id) refreshUpcomingTickets();
          if (["CONVERTED", "EXPIRED", "RELEASED", "HELD"].includes(result.body.state)) {
            window.clearTimeout(deadline);
            return;
          }
        }
      } catch {
        if (controller.signal.aborted) return;
      }
      schedule();
    }
    timer = window.setTimeout(() => {
      setStatus(undefined);
      setPending(false);
      setUnavailable(false);
      void read();
    });
    return () => {
      controller.abort();
      window.clearTimeout(timer);
      window.clearTimeout(deadline);
    };
  }, [api, id, onStatus]);

  const title = status?.booking_id ? "Booking confirmed" : "Checkout status";
  const Heading = inline ? "h3" : "h1";

  return <section className={inline ? "status-inline" : "status-panel"} aria-label={title}>
    <div aria-live="polite">
      <Heading>{title}</Heading>
      {unavailable ? <p>Checkout is unavailable for this account.</p>
      : status?.booking_id ? <p>Your seats are booked.</p>
      : status?.state === "HELD" ? <p>Payment is incomplete. You can reopen payment while your hold is active.</p>
      : status && ["EXPIRED", "RELEASED"].includes(status.state)
        ? <p>The seat hold ended. {status.payment_state === "PAID" ? "Any collected payment is being reconciled." : "Check this status again if you were charged."}</p>
        : pending ? <p>Payment is pending.</p> : <p>Checking payment status…</p>}
      {status?.refunds.map((refund, index) => <p key={index}>
        Refund {formatMoney(refund.amount, refund.currency)} · {refund.state.toLowerCase()}
      </p>)}
    </div>
    <div className="status-actions">
      {status?.booking_id && <a className="primary-action" href={`?booking=${encodeURIComponent(status.booking_id)}`}>View ticket</a>}
      {pending && !status?.booking_id && <a className="secondary-action" href={checkoutLink(id)}>Check payment status again</a>}
      {((!inline && status?.state === "HELD") || status?.state === "EXPIRED" || status?.state === "RELEASED") &&
        <a className="secondary-action" href={resumeLink()}>{new URLSearchParams(window.location.search).has("screening")
          ? status.state === "HELD" ? "Return to checkout" : "Choose seats again"
          : "Browse screenings"}</a>}
    </div>
  </section>;
}

export function SeatCheckout({ show, seats, map, refresh, selectionUnavailable, onSelectionLock, onHeldSeats }: {
  show: number;
  seats: SeatMap["seats"];
  map: SeatMap;
  refresh: () => void;
  selectionUnavailable: boolean;
  onSelectionLock: (locked: boolean) => void;
  onHeldSeats: (ids: string[]) => void;
}) {
  const api = useCommerce();
  const [hold, setHold] = useState<Hold>();
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [poll, setPoll] = useState(0);
  const [checkingHold, setCheckingHold] = useState(true);
  const [paymentStatus, setPaymentStatus] = useState<Status>();

  useEffect(() => {
    const controller = new AbortController();
    void api.activeHold({ query: { show_id: String(show) }, fetchOptions: { signal: controller.signal } })
      .then((result) => {
        if (controller.signal.aborted) return;
        if (result.status === 200) {
          onSelectionLock(true);
          setHold(result.body);
          onHeldSeats(result.body.seats.map((seat) => seat.seat_id));
          if (result.body.state !== "HELD") setPoll((value) => value + 1);
        }
      })
      .catch(() => {
        // Reserving also checks for an existing hold.
      })
      .finally(() => {
        if (!controller.signal.aborted) setCheckingHold(false);
      });
    return () => controller.abort();
  }, [api, show, onSelectionLock, onHeldSeats]);

  async function reserve() {
    setBusy(true);
    onSelectionLock(true);
    setMessage("");
    let reserved = false;
    try {
      const result = await api.reserve({
        body: { show_id: String(show), seats: seats.map(({ id, amount }) => ({ seat_id: String(id), amount })) },
      });
      if (result.status === 200) {
        setHold(result.body);
        onHeldSeats(result.body.seats.map((seat) => seat.seat_id));
        reserved = true;
      }
      else if (result.status === 409 && result.body.code === "ACTIVE_RESERVATION") {
        const existing = await api.activeHold({ query: { show_id: String(show) } });
        if (existing.status === 200) {
          setHold(existing.body);
          onHeldSeats(existing.body.seats.map((seat) => seat.seat_id));
          if (existing.body.state !== "HELD") setPoll((value) => value + 1);
          reserved = true;
        }
        else setMessage("Could not retrieve the existing hold.");
      } else if (result.status === 409 && result.body.code === "INVENTORY_CONFLICT") {
        setMessage("Some seats are unavailable. Review your remaining selections.");
        refresh();
      } else if (result.status === 503 && result.body.code === "RESERVATION_BUSY") {
        setMessage("Seat reservation is busy. Try again in a moment.");
      } else setMessage("Could not reserve these seats.");
    } catch {
      setMessage("Could not reserve these seats.");
    } finally {
      setBusy(false);
      if (!reserved) onSelectionLock(false);
    }
  }

  function open(constructor: RazorpayConstructor, order: CheckoutResult) {
    if (!order.key?.startsWith("rzp_test_") || !order.order_id) {
      setPoll((value) => value + 1);
      return;
    }
    const completed = () => {
      setBusy(false);
      setPoll((value) => value + 1);
    };
    new constructor({
      key: order.key, order_id: order.order_id, amount: order.amount, currency: order.currency,
      name: "Movie Reservation System", handler: completed, modal: { ondismiss: completed },
    }).open();
  }

  async function pay() {
    if (!hold) return;
    setBusy(true);
    setMessage("");
    try {
      const constructor = await loadRazorpay();
      const result = await api.startPayment({ params: { id: hold.id } });
      if (result.status === 200 && result.body.order_id && result.body.key?.startsWith("rzp_test_")) {
        open(constructor, result.body);
        return;
      }
      if (result.status === 200) setMessage("Order is pending. Check again to reopen checkout when it is ready.");
      else setMessage("Checkout is unavailable. Check your payment status before trying again.");
      setPoll((value) => value + 1);
    } catch {
      setMessage("Could not open Razorpay. Check your payment status before trying again.");
      setPoll((value) => value + 1);
    }
    setBusy(false);
  }

  const terminal = paymentStatus?.booking_id || ["CONVERTED", "EXPIRED", "RELEASED"].includes(paymentStatus?.state ?? "");
  const names = hold ? hold.seats.map(({ seat_id }) => map.seats.find(({ id }) => String(id) === seat_id))
    .filter((seat) => seat !== undefined) : seats;
  const count = hold?.seats.length ?? seats.length;
  const total = hold?.total ?? seats.reduce((sum, seat) => sum + seat.amount, 0);
  const currency = hold?.currency ?? map.currency;
  return <section className="booking-summary" aria-labelledby="booking-summary-title">
    <h2 id="booking-summary-title">Booking summary</h2>
    <div aria-live="polite" className="booking-selection">
      <p>{count ? `${count} ${count === 1 ? "seat" : "seats"}${hold && !terminal ? " on hold" : ""}` : "No seats selected"}</p>
      {names.length > 0 && <p>{names.map((seat) => seat.row + seat.label).join(", ")}</p>}
      {count > 0 && <div className="booking-total">
        <span>{hold ? "Total" : "Estimated total"}</span>
        <strong>{formatMoney(total, currency)}</strong>
      </div>}
    </div>
    {!hold ? <>
      <p>{checkingHold ? "Checking for an active hold…" : "Reserve your seats to hold them before payment."}</p>
      <button className="primary-action" type="button"
        disabled={checkingHold || busy || selectionUnavailable || seats.length === 0}
        onClick={() => void reserve()}>{busy ? "Reserving…" : "Reserve selected seats"}</button>
    </> : <>
      {!terminal && <>
        <p>Hold until {new Date(hold.hold_until).toLocaleTimeString([], { hour: "numeric", minute: "2-digit" })}</p>
        {hold.price_changed && <p role="status">Prices changed since selection. Review the reserved total before paying.</p>}
        <button className="primary-action" type="button" disabled={busy} onClick={() => void pay()}>
          {busy ? "Opening payment…" : `Pay ${formatMoney(total, currency)}`}
        </button>
      </>}
      {poll === 0 && <a className="text-action" href={checkoutLink(hold.id)}>Check reservation status</a>}
      {poll > 0 && <CheckoutStatus key={poll} id={hold.id} inline onStatus={setPaymentStatus} />}
    </>}
    {message && !terminal && <p role="status">{message}</p>}
  </section>;
}
