import { describe, expect, it } from 'vitest';
import { PagedList, type PageResult } from './paged-list.svelte';

function loaderOf(pages: Record<string, PageResult<string>>) {
	const calls: string[] = [];
	const load = (q: string, cursor?: string) => {
		calls.push(`${q}|${cursor ?? ''}`);
		return Promise.resolve(pages[`${q}|${cursor ?? ''}`]);
	};
	return { load, calls };
}

describe('PagedList', () => {
	it('loads the first page and then more', async () => {
		const { load } = loaderOf({
			'|': { items: ['a', 'b'], nextCursor: 'c1' },
			'|c1': { items: ['c'] }
		});
		const list = new PagedList(load);
		await list.reload();
		expect(list.items).toEqual(['a', 'b']);
		expect(list.nextCursor).toBe('c1');
		await list.more();
		expect(list.items).toEqual(['a', 'b', 'c']);
		expect(list.nextCursor).toBeUndefined();
		await list.more();
		expect(list.items).toHaveLength(3);
	});

	it('marks a failed load', async () => {
		const list = new PagedList(loaderOf({}).load);
		await list.reload();
		expect(list.failed).toBe(true);
		expect(list.items).toEqual([]);
	});

	it('keeps the result of the newest search', async () => {
		let release!: (p: PageResult<string>) => void;
		const slow = new Promise<PageResult<string>>((r) => (release = r));
		const list = new PagedList<string>((q) =>
			q === 'old' ? slow : Promise.resolve({ items: ['new'] })
		);
		list.q = 'old';
		const first = list.reload();
		list.q = 'new';
		await list.reload();
		release({ items: ['old'] });
		await first;
		expect(list.items).toEqual(['new']);
	});
});
