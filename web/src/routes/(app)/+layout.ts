import { redirect } from '@sveltejs/kit';
import { loadSession } from '#lib/auth/session.svelte.js';
import type { LayoutLoad } from './$types';

// Every page in this group needs a signed-in user.
export const load: LayoutLoad = async ({ fetch, url }) => {
	const result = await loadSession(fetch, url.pathname + url.search);
	if ('redirect' in result) redirect(307, result.redirect);
	return { user: result.user };
};
