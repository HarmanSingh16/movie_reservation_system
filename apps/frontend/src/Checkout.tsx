import type { ClientInferResponses } from "@ts-rest/core";
import { commerceContract } from "@mrs/openapi/contracts";
import { useEffect, useState } from "react";
import { formatMoney, useCommerce } from "@/api/commerce";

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
  return `?reservation=${encodeURIComponent(id)}`;
}

export function CheckoutStatus({ id }: { id: string }) {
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
  }, [api, id]);

  return <section aria-label="Checkout status" aria-live="polite">
    {unavailable ? <p>Checkout is unavailable for this account.</p>
      : status?.booking_id ? <p>Booking confirmed. <a href={`?booking=${status.booking_id}`}>View ticket</a></p>
      : status?.state === "HELD" ? <p>Payment is incomplete. Return to checkout to try again.</p>
      : status && ["EXPIRED", "RELEASED"].includes(status.state)
        ? <p>The seat hold ended. {status.payment_state === "PAID" ? "Any collected payment is being reconciled." : "Check this status again if you were charged."}</p>
        : pending ? <p>Payment is pending. <a href={checkoutLink(id)}>Revisit checkout status</a></p>
        : <p>Checking payment status…</p>}
    {status?.refunds.map((refund, index) => <p key={index}>
      Refund {formatMoney(refund.amount, refund.currency)} · {refund.state.toLowerCase()}
    </p>)}
  </section>;
}

export function SeatCheckout({ show, seats, refresh }: {
  show: number;
  seats: { id: number; amount: number }[];
  refresh: () => void;
}) {
  const api = useCommerce();
  const [hold, setHold] = useState<Hold>();
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [poll, setPoll] = useState(0);

  async function reserve() {
    setBusy(true);
    setMessage("");
    try {
      const result = await api.reserve({
        body: { show_id: String(show), seats: seats.map(({ id, amount }) => ({ seat_id: String(id), amount })) },
      });
      if (result.status === 200) setHold(result.body);
      else if (result.status === 409 && result.body.code === "ACTIVE_RESERVATION") {
        const existing = await api.activeHold({ query: { show_id: String(show) } });
        if (existing.status === 200) setHold(existing.body);
        else setMessage("Could not retrieve the existing hold.");
      } else if (result.status === 409 && result.body.code === "INVENTORY_CONFLICT") {
        setMessage("Some seats are unavailable. Review your remaining selections.");
        refresh();
      } else setMessage("Could not reserve these seats.");
    } catch {
      setMessage("Could not reserve these seats.");
    } finally {
      setBusy(false);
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

  return <section aria-label="Checkout">
    {!hold ? <button type="button" disabled={busy || seats.length === 0} onClick={() => void reserve()}>Reserve selected seats</button>
      : <>
        <p>{hold.seats.length} seats reserved · {formatMoney(hold.total, hold.currency)}</p>
        {hold.price_changed && <p>Prices changed since selection. Review the reserved total before paying.</p>}
        <button type="button" disabled={busy} onClick={() => void pay()}>Pay {formatMoney(hold.total, hold.currency)}</button>
        <p><a href={checkoutLink(hold.id)}>Checkout status</a></p>
        {poll > 0 && <CheckoutStatus key={poll} id={hold.id} />}
      </>}
    {message && <p role="status">{message}</p>}
  </section>;
}
