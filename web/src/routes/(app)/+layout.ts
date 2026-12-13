import { redirect } from '@sveltejs/kit';
import { loadSession } from '#lib/auth/session.svelte.js';
import type { LayoutLoad } from './$types';

// Every page in this group needs a signed-in user.
export const load: LayoutLoad = async ({ fetch, url, untrack }) => {
	// The address is only where to return after a sign-in. Without untrack,
	// every change of the address would load the session again.
	const result = await loadSession(
		fetch,
		untrack(() => url.pathname + url.search)
	);
	if ('redirect' in result) redirect(307, result.redirect);
	return { user: result.user };
};
