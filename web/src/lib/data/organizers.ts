import { api } from '#lib/api/client.js';
import type { PageResult } from './paged-list.svelte.js';

export type OrganizerKind = 'tags' | 'categories' | 'tools';

/** A tag, category or tool. Only tools have onHand. */
export type Organizer = {
	id: string;
	name: string;
	slug: string;
	/** The number of recipes that use it. */
	recipeCount: number;
	onHand?: boolean;
};

type Result = { ok: true } | { ok: false; error: unknown };

type Ops = {
	list: (q: string, cursor?: string) => Promise<PageResult<Organizer> | undefined>;
	create: (name: string) => Promise<Result>;
	rename: (id: string, name: string) => Promise<Result>;
	remove: (id: string) => Promise<Result>;
};

const result = (r: { error?: unknown; response: Response }): Result =>
	r.response.ok ? { ok: true } : { ok: false, error: r.error };

const query = (q: string, cursor?: string) => ({ q: q || undefined, cursor, limit: 100 });

/** The API calls of each organizer kind, in one shape. */
export const organizerOps: Record<OrganizerKind, Ops> = {
	tags: {
		list: async (q, cursor) =>
			(await api.GET('/api/v1/tags', { params: { query: query(q, cursor) } })).data,
		create: async (name) => result(await api.POST('/api/v1/tags', { body: { name } })),
		rename: async (id, name) =>
			result(await api.PUT('/api/v1/tags/{id}', { params: { path: { id } }, body: { name } })),
		remove: async (id) =>
			result(await api.DELETE('/api/v1/tags/{id}', { params: { path: { id } } }))
	},
	categories: {
		list: async (q, cursor) =>
			(await api.GET('/api/v1/categories', { params: { query: query(q, cursor) } })).data,
		create: async (name) => result(await api.POST('/api/v1/categories', { body: { name } })),
		rename: async (id, name) =>
			result(
				await api.PUT('/api/v1/categories/{id}', { params: { path: { id } }, body: { name } })
			),
		remove: async (id) =>
			result(await api.DELETE('/api/v1/categories/{id}', { params: { path: { id } } }))
	},
	tools: {
		list: async (q, cursor) =>
			(await api.GET('/api/v1/tools', { params: { query: query(q, cursor) } })).data,
		create: async (name) => result(await api.POST('/api/v1/tools', { body: { name } })),
		rename: async (id, name) =>
			result(await api.PUT('/api/v1/tools/{id}', { params: { path: { id } }, body: { name } })),
		remove: async (id) =>
			result(await api.DELETE('/api/v1/tools/{id}', { params: { path: { id } } }))
	}
};

/** Records whether the household has a tool. Returns false when it fails. */
export async function setToolOnHand(id: string, onHand: boolean): Promise<boolean> {
	const { response } = await api.PUT('/api/v1/tools/{id}/on-hand', {
		params: { path: { id } },
		body: { onHand }
	});
	return response.ok;
}
