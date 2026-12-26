import { useAuth } from "@clerk/react";
import { initClient, tsRestFetchApi, type ClientInferResponses } from "@ts-rest/core";
import { commerceContract } from "@mrs/openapi/contracts";
import { useEffect, useMemo, useState } from "react";
import { API_URL } from "@/config/env";

export function useCommerce() {
  const { getToken } = useAuth();
  return useMemo(() => initClient(commerceContract, {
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

type UpcomingPage = ClientInferResponses<typeof commerceContract.upcomingTickets, 200>["body"];
type UpcomingRead = { page?: UpcomingPage; failed?: boolean };
const ticketsChanged = "mrs:upcoming-tickets-changed";

export function refreshUpcomingTickets() {
  window.dispatchEvent(new Event(ticketsChanged));
}

export function useUpcomingTickets(limit: number, cursor?: string) {
  const api = useCommerce();
  const [read, setRead] = useState<UpcomingRead>({});

  useEffect(() => {
    let controller: AbortController | undefined;
    let timer: number | undefined;

    async function load() {
      controller?.abort();
      const request = new AbortController();
      controller = request;
      // The server sampled its clock during the request. Measuring from its
      // start can refresh a little early and never extends admission.
      const startedAt = performance.now();
      try {
        const result = await api.upcomingTickets({
          query: { limit, cursor },
          fetchOptions: { signal: request.signal, cache: "no-store" },
        });
        if (request.signal.aborted) return;
        window.clearTimeout(timer);
        if (result.status !== 200) {
          setRead({ failed: true });
          return;
        }
        const page = result.body;
        const closesAt = Math.min(...page.items.map((item) => Date.parse(item.admission_closes_at)));
        if (page.items.length) {
          const remaining = startedAt + closesAt - Date.parse(page.server_time) - performance.now();
          timer = window.setTimeout(invalidate, remaining <= 0 ? 250 : Math.min(remaining, 2_147_483_647));
          if (remaining <= 0) {
            setRead({});
            return;
          }
        }
        setRead({ page });
      } catch {
        if (request.signal.aborted) return;
        window.clearTimeout(timer);
        setRead({ failed: true });
      }
    }

    function invalidate() {
      window.clearTimeout(timer);
      setRead({});
      void load();
    }
    function revalidate() {
      void load();
    }
    function onPageShow(event: PageTransitionEvent) {
      if (event.persisted) invalidate();
    }

    void load();
    window.addEventListener("focus", revalidate);
    window.addEventListener("pageshow", onPageShow);
    window.addEventListener(ticketsChanged, invalidate);
    return () => {
      controller?.abort();
      window.clearTimeout(timer);
      window.removeEventListener("focus", revalidate);
      window.removeEventListener("pageshow", onPageShow);
      window.removeEventListener(ticketsChanged, invalidate);
    };
  }, [api, cursor, limit]);

  return read;
}

export function formatMoney(amount: number, currency: string) {
  const format = new Intl.NumberFormat(undefined, { style: "currency", currency });
  return format.format(amount / 10 ** (format.resolvedOptions().maximumFractionDigits ?? 2));
}
