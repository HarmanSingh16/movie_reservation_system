export const bookingHistoryUrl = "/?bookings";
export const upcomingTicketsUrl = "/?bookings=upcoming";

export function ticketUrl(id: string) {
  return `/?booking=${encodeURIComponent(id)}`;
}
