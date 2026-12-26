import { apiContract } from "@mrs/openapi/contracts";
import { initClient, type ClientInferRequest, type ClientInferResponses } from "@ts-rest/core";
import { API_URL } from "@/config/env";

export const discoveryApi = initClient(apiContract, { baseUrl: API_URL, baseHeaders: {} }).Discovery;
export type ScreeningFilters = NonNullable<ClientInferRequest<typeof apiContract.Discovery.shows>["query"]>;
export type ScreeningPage = ClientInferResponses<typeof apiContract.Discovery.shows, 200>["body"];
export type Show = ScreeningPage["items"][number];
export type SeatMap = ClientInferResponses<typeof apiContract.Discovery.seats, 200>["body"];

export function showTime(show: Show, options: Intl.DateTimeFormatOptions) {
  return new Intl.DateTimeFormat(undefined, { ...options, timeZone: show.timezone })
    .format(new Date(show.starts_at));
}

export function screeningHref(query: URLSearchParams, show: Show) {
  const params = new URLSearchParams(query);
  const parts = new Intl.DateTimeFormat("en-US", {
    year: "numeric", month: "2-digit", day: "2-digit", timeZone: show.timezone,
  }).formatToParts(new Date(show.starts_at));
  const part = (type: string) => parts.find((entry) => entry.type === type)?.value;

  params.set("screening", String(show.id));
  params.set("movie", String(show.movie_id));
  params.set("venue", String(show.cinema_id));
  params.set("screening_date", [part("year"), part("month"), part("day")].join("-"));
  return '?' + params.toString();
}

export function screeningsHref(query: URLSearchParams) {
  const params = new URLSearchParams(query);
  for (const key of ["screening", "movie", "venue", "screening_date"]) params.delete(key);
  return params.size ? '?' + params.toString() : window.location.pathname;
}
