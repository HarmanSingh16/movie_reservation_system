import { initContract } from "@ts-rest/core";
import { z } from "zod";

const c = initContract();
const id = z.number().int().positive().max(Number.MAX_SAFE_INTEGER);
const amount = z.number().int().nonnegative().max(Number.MAX_SAFE_INTEGER);
const queryId = z.coerce.number().int().positive().max(Number.MAX_SAFE_INTEGER);
const date = z.string().regex(/^\d{4}-\d{2}-\d{2}$/);
const timestamp = z.string().datetime({ offset: true });
const time = z.string().regex(/^(?:[01]\d|2[0-3]):[0-5]\d$/);
const paging = z.object({
  limit: z.coerce.number().int().min(1).max(100).optional(),
  offset: z.coerce.number().int().nonnegative().max(Number.MAX_SAFE_INTEGER).optional(),
});
const page = <T extends z.ZodTypeAny>(schema: T) => z.object({
  items: z.array(schema),
  pagination: z.object({
    limit: z.number().int().min(1).max(100),
    offset: z.number().int().nonnegative(),
    has_more: z.boolean(),
  }),
});
const error = z.object({
  status: z.number().int(),
  code: z.string(),
  message: z.string(),
  request_id: z.string(),
});
const errors = { 422: error, 429: error, 500: error, 503: error };
const movie = z.object({
  id,
  title: z.string(),
  overview: z.string(),
  release_date: date.nullable(),
  runtime_minutes: z.number().int().positive().nullable(),
});
const cinema = z.object({
  id, name: z.string(), city: z.string(), timezone: z.string(),
});
const show = z.object({
  id, movie_id: id, title: z.string(), cinema_id: id, cinema: z.string(),
  city: z.string(), screen: z.string(), timezone: z.string(),
  starts_at: timestamp, ends_at: timestamp, as_of: timestamp,
  available_seats: z.number().int().nonnegative(), starting_price: amount,
  currency: z.string().length(3),
});
const seat = z.object({
  id, row: z.string(), label: z.string(), category: z.string(),
  row_position: z.number().int().positive(), column_position: z.number().int().positive(),
  amount, available: z.boolean(),
});
export const discoveryContract = c.router({
  movies: {
    method: "GET", path: "/api/v1/movies",
    query: paging.extend({ title: z.string().optional() }),
    responses: { 200: page(movie), ...errors },
  },
  cinemas: {
    method: "GET", path: "/api/v1/cinemas",
    query: paging.extend({ city: z.string().optional() }),
    responses: { 200: page(cinema), ...errors },
  },
  shows: {
    method: "GET", path: "/api/v1/shows",
    query: paging.extend({
      title: z.string().optional(), city: z.string().optional(),
      cinema: z.string().optional(),
      cinema_id: queryId.optional(),
      movie_id: queryId.optional(),
      genre: z.string().optional(), language: z.string().optional(),
      date: date.optional(), from_time: time.optional(), until_time: time.optional(),
      max_price: z.coerce.number().int().nonnegative().max(Number.MAX_SAFE_INTEGER).optional(),
      min_seats: z.coerce.number().int().min(0).max(5000).optional(),
      sort: z.enum(["start", "price", "release_date", "popularity"]).optional(),
    }),
    responses: { 200: page(show), ...errors },
  },
  seats: {
    method: "GET", path: "/api/v1/shows/:id/seats",
    pathParams: z.object({ id: queryId }),
    responses: {
      200: z.object({ show_id: id, as_of: timestamp, currency: z.string().length(3), seats: z.array(seat) }),
      404: error, ...errors,
    },
  },
});
