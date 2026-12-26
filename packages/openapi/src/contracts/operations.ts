import { initContract } from "@ts-rest/core";
import { z } from "zod";

const c = initContract();
const error = z.object({ status: z.number().int(), code: z.string(), message: z.string(), request_id: z.string() });

export const operationsContract = c.router({
  workspaces: {
    method: "GET", path: "/api/v1/account/workspaces",
    responses: {
      200: z.object({
        workspaces: z.array(z.enum(["owner", "verifier", "admin"])),
        can_manage_admins: z.boolean(),
      }),
      401: error, 403: error, 409: error, 429: error, 503: error,
    },
  },
}, { metadata: { openApiSecurity: [{ bearerAuth: [] }] } });
