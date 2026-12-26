import {
  ClerkFailed,
  ClerkLoading,
  ClerkProvider,
  SignUpButton,
  UserButton,
  useClerk,
  useUser,
} from "@clerk/react";
import type { ReactNode } from "react";
import { CLERK_PUBLISHABLE_KEY } from "@/config/env";
import { Discovery } from "@/Discovery";
import { Screening } from "@/Screening";
import type { SeatAccess } from "@/SeatPicker";
import { BookingTicket, Bookings } from "@/Bookings";
import { CheckoutStatus } from "@/Checkout";
import { TicketAdmission } from "@/TicketAdmission";
import { ShowCancellations } from "@/ShowCancellations";
import { AdminDashboard } from "@/operations/AdminDashboard";
import { OwnerDashboard } from "@/operations/OwnerDashboard";
import { OwnerApplication } from "@/operations/OwnerApplications";
import "./discovery.css";
import "./operations/operations.css";

const home = "/";
const ownershipPage = "/account/owner-application";

function resolveDestination(pathname: string, query: URLSearchParams) {
  const path = pathname.replace(/\/$/, "");
  if (path === "/admin") return { kind: "admin", accessTitle: "Dashboard access" } as const;
  if (path === "/owner") return { kind: "owner", accessTitle: "Dashboard access" } as const;
  if (path === ownershipPage) return { kind: "application", accessTitle: "Cinema ownership" } as const;
  const reservation = query.get("reservation");
  const booking = query.get("booking");
  if (reservation) return { kind: "reservation", id: reservation, accessTitle: "Booking access" } as const;
  if (booking) return { kind: "ticket", id: booking, accessTitle: "Booking access" } as const;
  if (query.has("bookings")) return { kind: "bookings", accessTitle: "Booking access" } as const;
  if (query.has("admission")) return { kind: "admission", accessTitle: "Admission access" } as const;
  if (query.has("show-cancellations")) return { kind: "cancellations", accessTitle: "Screening cancellation access" } as const;
  if (query.has("screening")) return { kind: "screening" } as const;
  return { kind: "discovery" } as const;
}

type JourneyProps = {
  destination: ReturnType<typeof resolveDestination>;
  query: URLSearchParams;
  returnUrl: string;
};

const unavailable = "Sign-in is currently unavailable.";

function AccountStatus() {
  return (
    <>
      <ClerkLoading><p role="status">Checking your account…</p></ClerkLoading>
      <ClerkFailed><p role="status">{unavailable}</p></ClerkFailed>
    </>
  );
}

function Shell({ account, links, light = false, children }: {
  account?: ReactNode;
  links?: ReactNode;
  light?: boolean;
  children: ReactNode;
}) {
  return (
    <div className={light ? "cinema-app cinema-light" : "cinema-app"}>
      <a className="skip-link" href="#main-content">Skip to content</a>
      <header className="cinema-header">
        <div className="cinema-width header-inner">
          <a className="wordmark" href={home}>Movie reservations</a>
          <nav aria-label="Main navigation">
            <a href={home}>Screenings</a>
            {links}
          </nav>
          {account && <div className="account-actions">{account}</div>}
        </div>
      </header>
      <main className="cinema-width cinema-main" id="main-content" tabIndex={-1}>
        {children}
      </main>
    </div>
  );
}

function Journey({ destination, query, access }: Omit<JourneyProps, "returnUrl"> & { access: SeatAccess }) {
  if ("accessTitle" in destination && access.mode !== "member") {
    return (
      <section className="flow-message">
        <h1>{destination.accessTitle}</h1>
        {access.mode === "guest"
          ? <button className="primary-action" type="button" onClick={access.signIn}>Sign in to continue</button>
          : access.status}
      </section>
    );
  }
  switch (destination.kind) {
    case "admin": return <AdminDashboard />;
    case "owner": return <OwnerDashboard />;
    case "application": return <OwnerApplication />;
    case "reservation": return <CheckoutStatus key={destination.id} id={destination.id} />;
    case "ticket": return <BookingTicket key={destination.id} id={destination.id} />;
    case "bookings": return <Bookings />;
    case "admission": return <TicketAdmission />;
    case "cancellations": return <ShowCancellations />;
    case "screening": return <Screening query={query} access={access} />;
    case "discovery": return <Discovery query={query} />;
  }
}

function WithAccount({ destination, query, returnUrl }: JourneyProps) {
  const { isLoaded, isSignedIn, user } = useUser();
  const clerk = useClerk();
  const roles = user?.publicMetadata.roles;
  const hasRole = (role: string) => Array.isArray(roles) && roles.includes(role);
  const openSignIn = () => clerk.openSignIn({
    forceRedirectUrl: returnUrl,
    signUpForceRedirectUrl: returnUrl,
  });
  const access: SeatAccess = isSignedIn ? { mode: "member", accountId: user.id }
    : isLoaded ? { mode: "guest", signIn: openSignIn }
    : { mode: "preview", status: <AccountStatus /> };

  return (
    <Shell
      light={"accessTitle" in destination}
      account={isSignedIn ? <UserButton /> : isLoaded && <>
        <SignUpButton mode="modal" forceRedirectUrl={returnUrl} signInForceRedirectUrl={returnUrl}>
          <button type="button" className="text-action">Sign up</button>
        </SignUpButton>
        <button className="primary-action" type="button" onClick={openSignIn}>Sign in</button>
      </>}
      links={isSignedIn && <>
        <a href="/?bookings">Booking history</a>
        <a href={ownershipPage}>Cinema ownership</a>
        {hasRole("VERIFIER") && <a href="/?admission">Verify admission</a>}
        {hasRole("OWNER") && <>
          <a href="/owner">Owner dashboard</a>
          <a href="/?show-cancellations">Screening cancellations</a>
        </>}
        {(hasRole("ADMIN") || hasRole("SUPER_ADMIN")) && <a href="/admin">Admin dashboard</a>}
      </>}
    >
      <Journey destination={destination} query={query} access={access} />
    </Shell>
  );
}

export default function App() {
  const { origin, pathname, search } = window.location;
  const query = new URLSearchParams(search);
  const destination = resolveDestination(pathname, query);
  const returnUrl = origin + pathname + search;
  return CLERK_PUBLISHABLE_KEY ? (
    <ClerkProvider publishableKey={CLERK_PUBLISHABLE_KEY}>
      <WithAccount destination={destination} query={query} returnUrl={returnUrl} />
    </ClerkProvider>
  ) : (
    <Shell light={"accessTitle" in destination}>
      <Journey destination={destination} query={query} access={{ mode: "preview", status: <p>{unavailable}</p> }} />
    </Shell>
  );
}
