import { initContract } from "@ts-rest/core";
import { z } from "zod";
import { ZHealthResponse } from "@boilerplate/zod";

const c = initContract();
const responses = { 200: ZHealthResponse, 503: ZHealthResponse };
export const healthContract = c.router({
  getHealth: { method: "GET", path: "/status", responses },
  ready: { method: "GET", path: "/health/ready", responses },
  live: {
    method: "GET",
    path: "/health/live",
    responses: { 200: z.object({ status: z.literal("healthy") }) },
  },
});
