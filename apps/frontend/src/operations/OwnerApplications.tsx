import { useEffect, useState } from "react";
import type { operationsContract } from "@mrs/openapi/contracts";
import type { ClientInferResponses } from "@ts-rest/core";
import { operationError, useOperations } from "@/api/operations";

type ApplicationStatus = ClientInferResponses<typeof operationsContract.ownerApplication, 200>["body"];
type ApplicationPage = ClientInferResponses<typeof operationsContract.pendingOwnerApplications, 200>["body"];
type Application = ApplicationPage["items"][number];
type ReviewDecision = "APPROVED" | "REJECTED";

export function OwnerApplication() {
  const api = useOperations();
  const [status, setStatus] = useState<ApplicationStatus>();
  const [revision, setRevision] = useState(0);
  const [loadError, setLoadError] = useState("");
  const [submitError, setSubmitError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    void api.ownerApplication({ fetchOptions: { signal: controller.signal } }).then((result) => {
      if (controller.signal.aborted) return;
      if (result.status === 200) setStatus(result.body);
      else setLoadError(operationError(result.body, "Could not load your application."));
    }).catch(() => {
      if (!controller.signal.aborted) setLoadError("Could not load your application.");
    });
    return () => controller.abort();
  }, [api, revision]);

  function refresh() {
    setStatus(undefined);
    setLoadError("");
    setRevision((value) => value + 1);
  }

  async function apply() {
    setSubmitError("");
    setSubmitting(true);
    try {
      const result = await api.applyForOwnership();
      if (result.status !== 201 && result.status !== 409) {
        setSubmitError(operationError(result.body, "Could not submit your application."));
      }
    } catch {
      setSubmitError("Could not confirm submission. Check your application status before trying again.");
    } finally {
      refresh();
      setSubmitting(false);
    }
  }

  const application = status?.application;
  return (
    <div className="operations">
      <header className="operations-title"><h1>Cinema ownership</h1></header>
      <section className="operations-panel" aria-labelledby="owner-application-heading">
        <h2 id="owner-application-heading">Your application</h2>
        {loadError && <p role="alert">{loadError}</p>}
        {submitError && <p role="alert">{submitError}</p>}
        {!status && !loadError && <p role="status">Checking your application status…</p>}
        {status?.is_owner && <>
          <p role="status">Cinema owner access is active. An admin can assign a cinema to your account.</p>
          <a className="primary-action" href="/owner">Open owner dashboard</a>
        </>}
        {status && !status.is_owner && <>
          {application?.status === "PENDING" && <p role="status">Application submitted. An admin needs to review it.</p>}
          {application?.status === "SUSPENDED" && <p role="status">Cinema owner access is suspended.</p>}
          {application?.status === "APPROVED" && <p role="status">Your application was approved. Cinema owner access is currently unavailable.</p>}
          {application?.status === "REJECTED" && <p role="status">Your application was declined. You can apply again.</p>}
          {!application && <p>Apply to manage a cinema and publish screenings once an admin grants you access.</p>}
          {(!application || application.status === "REJECTED") && (
            <button className="primary-action" type="button" disabled={submitting} onClick={() => void apply()}>
              {submitting ? "Submitting…" : application ? "Apply again" : "Apply for ownership"}
            </button>
          )}
        </>}
        {(loadError || application?.status === "PENDING") && (
          <button className="secondary-action" type="button" onClick={refresh}>Refresh status</button>
        )}
      </section>
    </div>
  );
}

export function OwnerApplicationQueue({ onApproved }: { onApproved: () => void }) {
  const api = useOperations();
  const [page, setPage] = useState<ApplicationPage>();
  const [offset, setOffset] = useState(0);
  const [revision, setRevision] = useState(0);
  const [loadError, setLoadError] = useState("");
  const [feedback, setFeedback] = useState<{ text: string; error: boolean }>();
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    void api.pendingOwnerApplications({ query: { offset }, fetchOptions: { signal: controller.signal } }).then((result) => {
      if (controller.signal.aborted) return;
      if (result.status === 200) setPage(result.body);
      else setLoadError(operationError(result.body, "Could not load applications."));
    }).catch(() => {
      if (!controller.signal.aborted) setLoadError("Could not load applications.");
    });
    return () => controller.abort();
  }, [api, offset, revision]);

  function loadPage(next: number) {
    setPage(undefined);
    setLoadError("");
    setOffset(next);
    setRevision((value) => value + 1);
  }

  async function review(application: Application, decision: ReviewDecision) {
    setBusy(true);
    setFeedback(undefined);
    try {
      const result = await api.reviewOwnerApplication({ params: { id: application.id }, body: { decision } });
      if (result.status === 200) {
        const name = application.name || `User ${application.user_id}`;
        setFeedback({ text: decision === "APPROVED" ? `${name} is now a cinema owner.` : `Application from ${name} declined.`, error: false });
        if (decision === "APPROVED") onApproved();
      } else {
        setFeedback({ text: operationError(result.body, "Could not review the application."), error: true });
      }
    } catch {
      setFeedback({ text: "Could not confirm the decision. Check the refreshed queue.", error: true });
    } finally {
      loadPage(0);
      setBusy(false);
    }
  }

  return (
    <section className="operations-panel" aria-labelledby="owner-applications-heading">
      <h2 id="owner-applications-heading">Owner applications</h2>
      {feedback && <p role={feedback.error ? "alert" : "status"}>{feedback.text}</p>}
      {loadError && <p role="alert">{loadError}</p>}
      {!page && !loadError && <p role="status">Loading applications…</p>}
      {page && !page.items.length && <p>{offset ? "No applications on this page." : "No applications awaiting review."}</p>}
      {page && page.items.length > 0 && (
        <ul className="operations-list">{page.items.map((application) => (
          <li key={application.id} className="application-row">
            <div>
              <strong>{application.name || `User ${application.user_id}`}</strong>
              <p>User {application.user_id} · <time dateTime={application.created_at}>
                {new Date(application.created_at).toLocaleDateString()}
              </time></p>
            </div>
            {application.can_review ? (
              <div className="operations-actions">
                <button className="primary-action" type="button" disabled={busy}
                  aria-label={`Approve application from ${application.name || `user ${application.user_id}`}`}
                  onClick={() => void review(application, "APPROVED")}>Approve</button>
                <button className="secondary-action" type="button" disabled={busy}
                  aria-label={`Decline application from ${application.name || `user ${application.user_id}`}`}
                  onClick={() => void review(application, "REJECTED")}>Decline</button>
              </div>
            ) : <p>Another admin must review your application.</p>}
          </li>
        ))}</ul>
      )}
      <div className="operations-actions">
        {offset > 0 && <button className="secondary-action" type="button" disabled={busy}
          onClick={() => loadPage(Math.max(0, offset - (page?.pagination.limit ?? 20)))}>Previous</button>}
        {page?.pagination.has_more && <button className="secondary-action" type="button" disabled={busy}
          onClick={() => loadPage(offset + page.pagination.limit)}>Next</button>}
        <button className="secondary-action" type="button" disabled={busy || (!page && !loadError)}
          onClick={() => loadPage(offset)}>Refresh applications</button>
      </div>
    </section>
  );
}
