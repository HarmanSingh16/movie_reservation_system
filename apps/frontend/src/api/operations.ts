import { useAuth } from "@clerk/react";
import { operationsContract } from "@mrs/openapi/contracts";
import { initClient, tsRestFetchApi } from "@ts-rest/core";
import { useMemo } from "react";
import { API_URL } from "@/config/env";

export function useOperations() {
  const { getToken } = useAuth();
  return useMemo(() => initClient(operationsContract, {
    baseUrl: API_URL,
    baseHeaders: {},
    api: async (args) => {
      const token = await getToken();
      return tsRestFetchApi({ ...args, headers: {
        ...args.headers, ...(token ? { authorization: `Bearer ${token}` } : {}),
      } });
    },
  }), [getToken]);
}

export function operationError(body: unknown, fallback = "The request could not be completed.") {
  if (body && typeof body === "object" && "message" in body && typeof body.message === "string") {
    return body.message;
  }
  return fallback;
}
