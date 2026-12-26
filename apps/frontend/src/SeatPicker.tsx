import { useEffect, useState, type ReactNode } from "react";
import { discoveryApi, type SeatMap, type Show } from "@/api/discovery";
import { formatMoney } from "@/api/commerce";
import { SeatCheckout } from "@/Checkout";

const maxSeats = 6;

export type SeatAccess =
  | { mode: "member"; accountId: string }
  | { mode: "guest"; signIn: () => void }
  | { mode: "preview"; status: ReactNode };

export function SeatPicker({ show, access }: { show: Show; access: SeatAccess }) {
  const [map, setMap] = useState<SeatMap>();
  const [selected, setSelected] = useState<number[]>([]);
  const [refresh, setRefresh] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [locked, setLocked] = useState(false);
  const [heldSeatIds, setHeldSeatIds] = useState<string[]>([]);

  function refreshSeats() {
    setLoading(true);
    setError("");
    setRefresh((value) => value + 1);
  }

  useEffect(() => {
    const controller = new AbortController();
    void discoveryApi.seats({
      params: { id: show.id },
      fetchOptions: { signal: controller.signal, cache: "no-store" },
    })
      .then((result) => {
        if (controller.signal.aborted) return;
        if (result.status !== 200) throw new Error();
        const available = new Set(result.body.seats.filter((seat) => seat.available).map((seat) => seat.id));
        setMap(result.body);
        setSelected((current) => current.filter((id) => available.has(id)));
      })
      .catch(() => {
        if (!controller.signal.aborted) setError("Could not load current seats. Refresh to try again.");
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [show.id, refresh]);

  const seats = map?.seats ?? [];
  const chosen = seats.filter((seat) => selected.includes(seat.id));
  const orderedSeats = [...seats].sort((a, b) => a.row_position - b.row_position || a.column_position - b.column_position);
  const canSelect = access.mode === "member";

  function activateSeat(id: number) {
    if (access.mode === "guest") {
      access.signIn();
    } else if (access.mode === "member") {
      setSelected((current) => current.includes(id)
        ? current.filter((seatId) => seatId !== id)
        : current.length < maxSeats ? [...current, id] : current);
    }
  }

  return (
    <div className={canSelect ? "seat-layout" : "seat-layout seat-layout-preview"}>
      <section className="seat-picker" aria-labelledby="seat-picker-title">
        <div className="seat-picker-heading">
          <div>
            <h2 id="seat-picker-title">Choose your seats</h2>
            {canSelect && <p>Select up to {maxSeats} seats.</p>}
            {access.mode === "guest" && seats.some((seat) => seat.available) &&
              <p>Choose an available seat to sign in and start booking.</p>}
            {access.mode === "preview" && access.status}
          </div>
          <button className="secondary-action" type="button" disabled={loading || locked} onClick={refreshSeats}>Refresh seats</button>
        </div>
        {loading && <p role="status">Checking availability…</p>}
        {error && <p role="alert">{error}</p>}
        {map && (
          <>
            {orderedSeats.length > 0 && (
              <div className="seat-scroll" tabIndex={0} role="region" aria-label="Screen and seat map">
                <div className="seat-chart">
                  <p className="screen-line">Screen</p>
                  <div className="seat-grid">
                    {orderedSeats.map((seat) => {
                      const held = heldSeatIds.includes(String(seat.id));
                      const pressed = heldSeatIds.length > 0 ? held : selected.includes(seat.id);
                      const price = formatMoney(seat.amount, map.currency);
                      return (
                        <button type="button" key={seat.id}
                          style={{ gridColumn: seat.column_position, gridRow: seat.row_position }}
                          data-unavailable={!seat.available && !held}
                          disabled={!seat.available || loading || locked || Boolean(error) || access.mode === "preview" || (selected.length >= maxSeats && !pressed)}
                          aria-pressed={canSelect ? pressed : undefined}
                          aria-label={`Row ${seat.row}, seat ${seat.label}, ${seat.category}, ${price}${held ? ", held" : seat.available ? "" : ", unavailable"}`}
                          onClick={() => activateSeat(seat.id)}
                        >
                          {seat.row}{seat.label}
                          {!canSelect && <span className="seat-price">{price}</span>}
                        </button>
                      );
                    })}
                  </div>
                </div>
              </div>
            )}
            {!loading && !error && !seats.some((seat) => seat.available) && <p role="status">No seats are currently available.</p>}
            <div className="seat-map-footer">
              {orderedSeats.length > 0 && <ul className="seat-legend" aria-label="Seat status legend">
                <li><span aria-hidden="true" /> Available</li>
                {canSelect && <li><span className="legend-selected" aria-hidden="true" /> Selected</li>}
                <li><span className="legend-unavailable" aria-hidden="true" /> Unavailable</li>
              </ul>}
              <p>Checked at {new Date(map.as_of).toLocaleTimeString([], { hour: "numeric", minute: "2-digit" })}</p>
            </div>
          </>
        )}
      </section>
      {canSelect && map && (
        <SeatCheckout show={show.id} seats={chosen} map={map} refresh={refreshSeats}
          selectionUnavailable={loading || Boolean(error)} onSelectionLock={setLocked} onHeldSeats={setHeldSeatIds} />
      )}
    </div>
  );
}
