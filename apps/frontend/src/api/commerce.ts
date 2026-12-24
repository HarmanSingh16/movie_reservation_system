import { useAuth } from "@clerk/react";
import { initClient, tsRestFetchApi } from "@ts-rest/core";
import { commerceContract } from "@mrs/openapi/contracts";
import { useMemo } from "react";
import { API_URL } from "@/config/env";

export function useCommerce() {
  const { getToken } = useAuth();
  return useMemo(() => initClient(commerceContract, {
    baseUrl: API_URL,
    baseHeaders: {},
    api: async (args) => {
      const token = await getToken({ template: "custom" });
      return tsRestFetchApi({ ...args, headers: {
        ...args.headers, ...(token ? { authorization: `Bearer ${token}` } : {}),
      } });
    },
  }), [getToken]);
}

export function formatMoney(amount: number, currency: string) {
  const format = new Intl.NumberFormat(undefined, { style: "currency", currency });
  return format.format(amount / 10 ** (format.resolvedOptions().maximumFractionDigits ?? 2));
}
