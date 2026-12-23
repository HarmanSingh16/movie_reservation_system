import {
  ClerkProvider,
  Show,
  SignInButton,
  SignUpButton,
  UserButton,
} from "@clerk/react";
import { CLERK_PUBLISHABLE_KEY } from "@/config/env";
import { Discovery } from "@/Discovery";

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
          </Show>
        </ClerkProvider>
      ) : (
        <p>Sign-in is unavailable.</p>
      )}
      <Discovery />
    </main>
  );
}
