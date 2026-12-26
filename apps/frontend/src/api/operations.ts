import { useAuth } from "@clerk/react";
import { operationsContract } from "@mrs/openapi/contracts";
import { initClient, tsRestFetchApi, type ClientInferResponses } from "@ts-rest/core";
import { useEffect, useMemo, useState } from "react";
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

type ApplicationStatus = ClientInferResponses<typeof operationsContract.ownerApplication, 200>["body"];
const applicationChanged = "mrs:owner-application-changed";

export function refreshOwnerApplication() {
  window.dispatchEvent(new Event(applicationChanged));
}

export function useOwnerApplicationStatus() {
  const api = useOperations();
  const [read, setRead] = useState<{ status?: ApplicationStatus; error?: string }>({});
  useEffect(() => {
    let controller: AbortController | undefined;
    async function load() {
      controller?.abort();
      const request = new AbortController();
      controller = request;
      try {
        const result = await api.ownerApplication({ fetchOptions: { signal: request.signal, cache: "no-store" } });
        if (request.signal.aborted) return;
        if (result.status === 200) setRead({ status: result.body });
        else setRead({ error: operationError(result.body, "Could not load your application.") });
      } catch {
        if (!request.signal.aborted) setRead({ error: "Could not load your application." });
      }
    }
    function revalidate() {
      void load();
    }
    function invalidate() {
      setRead({});
      void load();
    }
    function onPageShow(event: PageTransitionEvent) {
      if (event.persisted) invalidate();
    }
    void load();
    window.addEventListener("focus", revalidate);
    window.addEventListener("pageshow", onPageShow);
    window.addEventListener(applicationChanged, invalidate);
    return () => {
      controller?.abort();
      window.removeEventListener("focus", revalidate);
      window.removeEventListener("pageshow", onPageShow);
      window.removeEventListener(applicationChanged, invalidate);
    };
  }, [api]);
  return read;
}

export function operationError(body: unknown, fallback = "The request could not be completed.") {
  if (body && typeof body === "object" && "message" in body && typeof body.message === "string") {
    return body.message;
  }
  return fallback;
}
