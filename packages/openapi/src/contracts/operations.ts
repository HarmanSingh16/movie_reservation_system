import { initContract } from "@ts-rest/core";
import { z } from "zod";

const c = initContract();
const id = z.string().regex(/^[1-9][0-9]{0,18}$/);
const resource = z.object({ id });
const label = z.string().trim().min(1).max(120);
const localTime = z.string().regex(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/);
const error = z.object({ status: z.number().int(), code: z.string(), message: z.string(), request_id: z.string() });
const errors = { 400: error, 401: error, 403: error, 404: error, 409: error, 422: error, 429: error, 500: error, 503: error };
const paging = z.object({
  limit: z.coerce.number().int().min(1).max(100).optional(),
  offset: z.coerce.number().int().min(0).max(Number.MAX_SAFE_INTEGER).optional(),
});

const layout = z.object({ id, version: z.number().int().positive(), categories: z.array(z.string()) });
const screen = z.object({ id, name: z.string(), layouts: z.array(layout) });
const cinema = z.object({ id, name: z.string(), city: z.string(), timezone: z.string(), screens: z.array(screen) });
const ownerApplication = z.object({
  id, status: z.enum(["PENDING", "APPROVED", "REJECTED", "SUSPENDED"]), created_at: z.string().datetime({ offset: true }),
});

export const operationsContract = c.router({
  ownerApplication: {
    method: "GET", path: "/api/v1/account/owner-application",
    responses: { ...errors, 200: z.object({ application: ownerApplication.nullable(), is_owner: z.boolean() }) },
  },
  applyForOwnership: {
    method: "POST", path: "/api/v1/account/owner-application", body: c.noBody(),
    responses: { ...errors, 201: resource },
  },
  pendingOwnerApplications: {
    method: "GET", path: "/api/v1/admin/owner-applications", query: paging,
    responses: { ...errors, 200: z.object({
      items: z.array(z.object({ id, user_id: id, name: z.string(), created_at: z.string().datetime({ offset: true }), can_review: z.boolean() })),
      pagination: z.object({ offset: z.number().int(), limit: z.number().int(), has_more: z.boolean() }),
    }) },
  },
  reviewOwnerApplication: {
    method: "POST", path: "/api/v1/admin/owner-applications/:id/review", pathParams: resource,
    body: z.object({ decision: z.enum(["APPROVED", "REJECTED"]) }),
    responses: { ...errors, 200: resource },
  },
  previewMovie: {
    method: "GET", path: "/api/v1/admin/movies/tmdb/:id", pathParams: resource,
    responses: {
      ...errors, 200: z.object({
        external_id: id, title: z.string(), overview: z.string(),
        release_date: z.string().nullable(), runtime_minutes: z.number().int().positive().nullable(),
        genres: z.array(z.string()), languages: z.array(z.string()),
      }),
    },
  },
  importMovie: {
    method: "POST", path: "/api/v1/admin/movies/import",
    body: z.object({ external_id: id }), responses: { ...errors, 200: resource },
  },
  approvedOwners: {
    method: "GET", path: "/api/v1/admin/owners", query: paging,
    responses: { ...errors, 200: z.object({
      items: z.array(z.object({ id, name: z.string() })),
      pagination: z.object({ offset: z.number().int(), limit: z.number().int(), has_more: z.boolean() }),
    }) },
  },
  createCinema: {
    method: "POST", path: "/api/v1/admin/cinemas",
    body: z.object({ owner_id: id, name: label, city: label, timezone: label }),
    responses: { ...errors, 200: resource },
  },
  ownerCinemas: {
    method: "GET", path: "/api/v1/owner/cinemas",
    responses: { ...errors, 200: z.object({ items: z.array(cinema) }) },
  },
  createScreen: {
    method: "POST", path: "/api/v1/owner/cinemas/:id/screens", pathParams: resource,
    body: z.object({ name: label }), responses: { ...errors, 200: resource },
  },
  publishLayout: {
    method: "POST", path: "/api/v1/owner/screens/:id/layouts", pathParams: resource,
    body: z.object({ seats: z.array(z.object({
      row: label, label, category: label,
      row_position: z.number().int().min(1).max(5000),
      column_position: z.number().int().min(1).max(5000),
    })).min(1).max(5000) }),
    responses: { ...errors, 200: resource },
  },
  publishShow: {
    method: "POST", path: "/api/v1/owner/screens/:id/shows", pathParams: resource,
    body: z.object({
      movie_id: id, layout_id: id, starts_local: localTime, ends_local: localTime,
      currency: z.string().regex(/^[A-Z]{3}$/),
      prices: z.record(z.number().int().min(0).max(1501199875790165)),
    }),
    responses: { ...errors, 200: resource },
  },
}, { metadata: { openApiSecurity: [{ bearerAuth: [] }] } });
