import * as Sentry from "@sentry/tanstackstart-react";
import { Link } from "@tanstack/react-router";
import { useEffect } from "react";
import { APP_ROUTES } from "#/app/app-route";
import { ErrorComponent } from "#/components/common/error-component";
import { RetryButton } from "#/components/common/retry-button";
import { Button } from "#/components/ui/button";
import { ApiError } from "#/lib/api";
import { m } from "#/paraglide/messages";

/** Global 404 (root notFoundComponent + thrown notFound() fallbacks). */
export function RouteNotFound() {
	return (
		<ErrorComponent
			badge={m["errors.notFound.badge"]()}
			mascot="confused"
			caption={m["errors.notFound.caption"]()}
			title={m["errors.notFound.title"]()}
			body={m["errors.notFound.body"]()}
			primaryLabel={m["errors.notFound.primary"]()}
		/>
	);
}

/** Route error boundary fallback (unexpected render/query failures). A 403
 *  from the API is never a crash — it's a learner hitting a conversation
 *  with no active session — so it gets its own start-a-session copy instead
 *  of the generic retry page, and is never reported to Sentry as an
 *  exception. Quota denials (429 with an insufficient_credits/quota_exceeded
 *  code) get their own reset-date copy for the same reason. */
export function RouteErrorFallback({ error }: { error: unknown }) {
	const sessionRequired =
		error instanceof ApiError &&
		error.status === 403 &&
		error.code === "session_required";
	const quotaReached =
		error instanceof ApiError &&
		(error.code === "insufficient_credits" || error.code === "quota_exceeded");

	useEffect(() => {
		if (!sessionRequired && !quotaReached) {
			Sentry.captureException(error);
		}
	}, [error, sessionRequired, quotaReached]);

	if (quotaReached) {
		const raw = error instanceof ApiError ? error.data?.resetAt : undefined;
		const reset =
			typeof raw === "string" && !Number.isNaN(new Date(raw).getTime())
				? new Date(raw).toLocaleDateString()
				: null;
		return (
			<ErrorComponent
				badge={m["errors.quota.badge"]()}
				mascot="cry"
				caption={m["errors.quota.caption"]()}
				title={m["errors.quota.title"]()}
				body={
					reset
						? m["errors.quota.body"]({ reset })
						: m["errors.quota.bodyNoDate"]()
				}
				primaryLabel={m["errors.quota.upgrade"]()}
				primaryTo={APP_ROUTES.PAYMENTS.PRICING}
				extraAction={<RetryButton />}
			/>
		);
	}

	if (sessionRequired) {
		return (
			<ErrorComponent
				badge={m["errors.sessionRequired.badge"]()}
				mascot="heart"
				caption={m["errors.sessionRequired.caption"]()}
				title={m["errors.sessionRequired.title"]()}
				body={m["errors.sessionRequired.body"]()}
				primaryLabel={m["errors.sessionRequired.primary"]()}
				primaryTo={APP_ROUTES.VOICE.LIST}
				extraAction={
					<Button asChild type="button" variant="outline">
						<Link to={APP_ROUTES.HOME}>{m["common.actions.backHome"]()}</Link>
					</Button>
				}
			/>
		);
	}

	return (
		<ErrorComponent
			badge={m["errors.server.badge"]()}
			mascot="sad"
			caption={m["errors.server.caption"]()}
			title={m["errors.server.title"]()}
			body={m["errors.server.body"]()}
			primaryLabel={m["common.actions.backHome"]()}
			extraAction={<RetryButton />}
		/>
	);
}
