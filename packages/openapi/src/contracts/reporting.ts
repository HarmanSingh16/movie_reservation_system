import { initContract } from "@ts-rest/core";
import { z } from "zod";

const c = initContract();
const date = z.string().regex(/^\d{4}-\d{2}-\d{2}$/);
const query = z.object({ from: date, to: date }).describe("Inclusive start and exclusive end in the reporting timezone.");
const amount = z.string().regex(/^-?\d+$/).describe("Exact amount in minor currency units.");
const count = z.number().int().nonnegative();
const error = z.object({ status: z.number().int(), code: z.string(), message: z.string(), request_id: z.string() });
const report = z.object({
  timezone: z.string(),
  attendance: z.object({ capacity_seats: count, booked_seats: count, admitted_seats: count }),
  collections: z.array(z.object({
    currency: z.string(), confirmed_sales: count, sales_total: amount,
    collected: amount, refunded: amount, net: amount,
    outstanding_refunds: amount, outstanding_refund_count: count,
  })),
});
const responses = { 200: report, 401: error, 403: error, 422: error, 429: error, 500: error, 503: error };

export const reportingContract = c.router({
  cinemaReport: {
    method: "GET", path: "/api/v1/owner/cinemas/:id/reports",
    pathParams: z.object({ id: z.string().regex(/^[1-9][0-9]{0,18}$/) }),
    query, responses,
  },
  platformReport: { method: "GET", path: "/api/v1/admin/reports", query, responses },
}, { metadata: { openApiSecurity: [{ bearerAuth: [] }] } });
