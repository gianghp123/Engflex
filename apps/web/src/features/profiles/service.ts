import type {
	Preferences,
	Profile,
	UpdateUserSettings,
	UserSettings,
} from "@engflex/contracts";
import {
	MaxMaximumInterval,
	MaxNewPerDay,
	MaxRequestRetention,
	MaxReviewsPerDay,
	MinMaximumInterval,
	MinNewPerDay,
	MinRequestRetention,
	MinReviewsPerDay,
} from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { api } from "#/lib/api/api";

/** The caller's profile, or an ApiError(404) before onboarding. */
export function getProfile(): Promise<Profile> {
	return api<Profile>(API_ROUTES.PROFILES.ME, undefined, {
		withCredentials: true,
	});
}

/** Complete onboarding / update preferences (PUT /profiles/me). */
export function updateProfile(preferences: Preferences): Promise<Profile> {
	return api<Profile>(
		API_ROUTES.PROFILES.ME,
		{
			method: "PUT",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify(preferences),
		},
		{ withCredentials: true },
	);
}
/** The caller's app settings; the server answers defaults when unset. */
export function getUserSettings(): Promise<UserSettings> {
	return api<UserSettings>(API_ROUTES.PROFILES.SETTINGS, undefined, {
		withCredentials: true,
	});
}

/** Update the central app settings (PUT /profiles/settings): daily caps plus
 *  the FSRS scheduling knobs. The bounds are the server's generated
 *  constants, so a client clamp can never drift from the DB CHECK / binding
 *  tags. */
export function updateUserSettings(
	settings: UpdateUserSettings,
): Promise<UserSettings> {
	const clamped: UpdateUserSettings = {
		newPerDay: Math.min(
			Math.max(Math.round(settings.newPerDay), MinNewPerDay),
			MaxNewPerDay,
		),
		reviewsPerDay: Math.min(
			Math.max(Math.round(settings.reviewsPerDay), MinReviewsPerDay),
			MaxReviewsPerDay,
		),
		requestRetention: Math.min(
			Math.max(
				Math.round(settings.requestRetention * 100) / 100,
				MinRequestRetention,
			),
			MaxRequestRetention,
		),
		maximumInterval: Math.min(
			Math.max(Math.round(settings.maximumInterval), MinMaximumInterval),
			MaxMaximumInterval,
		),
	};
	return api<UserSettings>(
		API_ROUTES.PROFILES.SETTINGS,
		{
			method: "PUT",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify(clamped),
		},
		{ withCredentials: true },
	);
}
