import { initContract } from "@ts-rest/core";
import { z } from "zod";

const c = initContract();
const id = z.string().regex(/^[1-9][0-9]{0,18}$/);
const resource = z.object({ id });
const seat = z.object({ seat_id: id, amount: z.number().int().nonnegative().safe() });
const hold = z.object({
  id, show_id: id, state: z.string(), hold_until: z.string().datetime(),
  protection_until: z.string().datetime(), total: seat.shape.amount,
  currency: z.string(), price_changed: z.boolean(), seats: z.array(seat),
});
const error = z.object({ status: z.number().int(), code: z.string(), message: z.string(), request_id: z.string() });
const errors = { 400: error, 401: error, 403: error, 404: error, 409: error, 422: error, 429: error, 503: error };

export const commerceContract = c.router({
  reserve: {
    method: "POST", path: "/api/v1/reservations",
    body: z.object({ show_id: id, seats: z.array(seat).min(1).max(6) }),
    responses: {
      ...errors, 200: hold, 409: error.extend({ conflicting_seats: z.array(id).optional(),
        availability: z.array(seat.extend({ available: z.boolean() })).optional() }),
    },
  },
  activeHold: {
    method: "GET", path: "/api/v1/reservations", query: z.object({ show_id: id }), responses: { ...errors, 200: hold },
  },
  startPayment: {
    method: "POST", path: "/api/v1/reservations/:id/payments", pathParams: resource, body: c.noBody(),
    responses: { ...errors, 200: z.object({
      attempt_id: id, order_id: z.string().optional(), key: z.string().optional(), amount: seat.shape.amount, currency: z.string(),
    }) },
  },
  status: {
    method: "GET", path: "/api/v1/reservations/:id/status", pathParams: resource,
    responses: { ...errors, 200: z.object({ id, state: z.string(), payment_state: z.string().optional(), booking_id: id.optional(),
      refunds: z.array(z.object({ amount: seat.shape.amount, currency: z.string(), state: z.string() })) }) },
  },
  bookings: {
    method: "GET", path: "/api/v1/bookings",
    query: z.object({ cursor: z.string().optional(), limit: z.coerce.number().int().min(1).max(100).optional() }),
    responses: { ...errors, 200: z.object({
      items: z.array(z.object({
        id, show_id: id, reservation_id: id, title: z.string(), starts_at: z.string().datetime(), state: z.string(),
        payment_state: z.string(), refund_state: z.string().optional(), total: seat.shape.amount,
        currency: z.string(), seats: z.array(seat),
      })),
      pagination: z.object({ next_cursor: z.string().optional() }),
    }) },
  },
  upcomingTickets: {
    method: "GET", path: "/api/v1/bookings/upcoming",
    query: z.object({ cursor: z.string().optional(), limit: z.coerce.number().int().min(1).max(100).optional() }),
    responses: { 401: error, 403: error, 409: error, 422: error, 429: error, 500: error, 503: error, 200: z.object({
      items: z.array(z.object({
        booking_id: id, show_id: id, title: z.string(), cinema_name: z.string(),
        starts_at: z.string().datetime(), admission_closes_at: z.string().datetime(),
      })),
      server_time: z.string().datetime(),
      pagination: z.object({ next_cursor: z.string().optional() }),
    }) },
  },
  ticket: {
    method: "GET", path: "/api/v1/bookings/:id/ticket", pathParams: resource,
    responses: { ...errors, 200: z.object({ token: z.string().length(43) }) },
  },
  cancelBooking: {
    method: "POST", path: "/api/v1/bookings/:id/cancel", pathParams: resource, body: c.noBody(),
    responses: { ...errors, 200: z.object({ cancelled: z.literal(true) }) },
  },
  redeem: {
    method: "POST", path: "/api/v1/tickets/redeem",
    body: z.object({ show_id: id, cinema_id: id, token: z.string().length(43) }),
    responses: { ...errors, 200: z.object({ admitted: z.literal(true), booking_id: id }) },
  },
  cancelShow: {
    method: "POST", path: "/api/v1/shows/:id/cancel", pathParams: resource, body: c.noBody(),
    responses: { ...errors, 202: z.object({ accepted: z.literal(true) }) },
  },
  cancellationStatus: {
    method: "GET", path: "/api/v1/shows/:id/cancellation-status", pathParams: resource,
    responses: { ...errors, 200: z.object({
      phase: z.enum(["holds", "attempts", "bookings", "complete"]),
      processed_holds: z.number().int(), processed_attempts: z.number().int(), processed_bookings: z.number().int(),
      unresolved_attempts: z.number().int(), pending_refunds: z.number().int(),
      completed_refunds: z.number().int(), exceptions: z.number().int(),
    }) },
  },
}, { metadata: { openApiSecurity: [{ bearerAuth: [] }] } });
