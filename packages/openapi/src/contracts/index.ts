import { initContract } from "@ts-rest/core";
import { healthContract } from "./health.js";
import { discoveryContract } from "./discovery.js";
import { commerceContract } from "./commerce.js";
import { operationsContract } from "./operations.js";

import { z } from "zod";

const error = z.object({
  status: z.number().int(),
  code: z.string(),
  message: z.string(),
  request_id: z.string(),
});

const c = initContract();

export { commerceContract } from "./commerce.js";
export { operationsContract } from "./operations.js";

export const apiContract = c.router({
  Health: healthContract,
  Discovery: discoveryContract,
  Commerce: commerceContract,
  Operations: operationsContract,
  razorpayWebhook: {
    method: "POST",
    path: "/api/v1/webhooks/razorpay",
    headers: z.object({
      "x-razorpay-event-id": z.string().min(1).max(200),
      "x-razorpay-signature": z.string(),
    }),
    body: z.object({ event: z.string().min(1) }).passthrough(),
    responses: { 200: z.object({ accepted: z.literal(true) }), 400: error, 401: error, 429: error, 503: error },
  },
  clerkWebhook: {
    method: "POST",
    path: "/api/v1/webhooks/clerk",
    headers: z.object({
      "svix-id": z.string(),
      "svix-timestamp": z.string(),
      "svix-signature": z.string(),
    }),
    body: z.object({
      type: z.enum(["user.created", "user.updated", "user.deleted"]),
      timestamp: z.number().int().positive(),
      data: z.object({ id: z.string().min(1) }).passthrough(),
    }).passthrough(),
    responses: {
      200: z.object({ accepted: z.literal(true) }),
      400: error, 401: error, 429: error, 503: error,
    },
  },
});
