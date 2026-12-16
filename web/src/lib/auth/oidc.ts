import { m } from '#lib/paraglide/messages.js';
import { safeNext } from './session.svelte.js';

/** The address that starts a sign-in with the OpenID Connect provider. */
export function oidcStartUrl(next: string | null): string {
	return `/api/v1/auth/oidc/start?redirect=${encodeURIComponent(safeNext(next))}`;
}

/** The sentence for a failed sign-in at the provider, or "" for no error. */
export function oidcErrorMessage(code: string | null, provider: string): string {
	switch (code) {
		case null:
		case '':
			return '';
		case 'oidc_state':
			return m.login_oidc_state();
		case 'oidc_claims':
			return m.login_oidc_claims({ provider });
		case 'oidc_denied':
			return m.login_oidc_denied({ provider });
		case 'oidc_no_account':
			return m.login_oidc_no_account();
		case 'oidc_no_household':
			return m.login_oidc_no_household();
		default:
			return m.login_oidc_failed({ provider });
	}
}
