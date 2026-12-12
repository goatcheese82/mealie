import { api } from '#lib/api/client.js';
import type { components } from '#lib/api/schema.js';

export type User = components['schemas']['UserOut'];

/** The signed-in user, shared by every page. */
export const session = $state<{ user: User | null }>({ user: null });

/**
 * Loads the signed-in user. Returns where to send the browser when nobody is
 * signed in: the setup page on a new instance, otherwise the login page.
 */
export async function loadSession(
	fetch: typeof globalThis.fetch,
	next: string
): Promise<{ user: User } | { redirect: string }> {
	const { data, response } = await api.GET('/api/v1/me', { fetch });
	if (data) {
		session.user = data;
		return { user: data };
	}
	if (response.status !== 401) throw new Error(`GET /api/v1/me: ${response.status}`);
	session.user = null;
	const status = await api.GET('/api/v1/auth/status', { fetch });
	if (status.data?.setupNeeded) return { redirect: '/setup' };
	return { redirect: next === '/' ? '/login' : `/login?next=${encodeURIComponent(next)}` };
}

/** Only allows redirects to paths on this site. */
export function safeNext(next: string | null): string {
	if (!next || !next.startsWith('/') || next.startsWith('//')) return '/';
	return next;
}
