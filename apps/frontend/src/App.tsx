import {
  ClerkProvider,
  Show,
  SignInButton,
  SignUpButton,
  UserButton,
} from "@clerk/react";
import { CLERK_PUBLISHABLE_KEY } from "@/config/env";
import { Discovery } from "@/Discovery";
import { BookingTicket, Bookings } from "@/Bookings";
import { CheckoutStatus } from "@/Checkout";
import { TicketAdmission } from "@/TicketAdmission";
import { ShowCancellations } from "@/ShowCancellations";

// Decision 6.5 blocks authenticated commerce and checkout remains closed until settlement verification passes.
const commerceEnabled = false;

function Commerce() {
  const query = new URLSearchParams(window.location.search);
  const reservation = query.get("reservation");
  const booking = query.get("booking");
  if (reservation) return <CheckoutStatus key={reservation} id={reservation} />;
  if (booking) return <BookingTicket key={booking} id={booking} />;
  if (query.has("bookings")) return <Bookings />;
  if (query.has("admission")) return <TicketAdmission />;
  if (query.has("show-cancellations")) return <ShowCancellations />;
  return <><a href="?bookings">Booking history</a><Discovery checkout /></>;
}

export default function App() {
  return (
    <main>
      <h1>Movie reservations</h1>
      {CLERK_PUBLISHABLE_KEY ? (
        <ClerkProvider publishableKey={CLERK_PUBLISHABLE_KEY}>
          <Show when="signed-out">
            <SignInButton mode="modal" />
            <SignUpButton mode="modal" />
          </Show>
          <Show when="signed-in">
            <UserButton />
            {commerceEnabled && <Commerce />}
          </Show>
        </ClerkProvider>
      ) : (
        <p>Sign-in is unavailable.</p>
      )}
      {!commerceEnabled && <Discovery />}
    </main>
  );
}
