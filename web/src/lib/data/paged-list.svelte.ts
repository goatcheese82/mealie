/** One page of a list from the API. */
export type PageResult<T> = { items: T[]; nextCursor?: string };

/** Loads a page. Returns undefined when the request fails. */
export type PageLoader<T> = (q: string, cursor?: string) => Promise<PageResult<T> | undefined>;

/**
 * A searchable list that loads one page at a time. Set `q` with `search` and
 * call `more` to add the next page.
 */
export class PagedList<T> {
	items = $state<T[]>([]);
	q = $state('');
	nextCursor = $state<string | undefined>();
	loading = $state(false);
	failed = $state(false);

	#load: PageLoader<T>;
	#run = 0;
	#timer: ReturnType<typeof setTimeout> | undefined;

	constructor(load: PageLoader<T>) {
		this.#load = load;
	}

	/** Loads the first page again. A newer call wins over an older one. */
	async reload(): Promise<void> {
		const run = ++this.#run;
		this.loading = true;
		const page = await this.#load(this.q.trim());
		if (run !== this.#run) return;
		this.loading = false;
		this.failed = !page;
		this.items = page?.items ?? [];
		this.nextCursor = page?.nextCursor;
	}

	/** Adds the next page to the list. */
	async more(): Promise<void> {
		if (!this.nextCursor || this.loading) return;
		const run = ++this.#run;
		this.loading = true;
		const page = await this.#load(this.q.trim(), this.nextCursor);
		if (run !== this.#run) return;
		this.loading = false;
		this.failed = !page;
		if (!page) return;
		this.items = [...this.items, ...page.items];
		this.nextCursor = page.nextCursor;
	}

	/** Sets the search text and reloads after a short pause in typing. */
	search(q: string, delay = 200): void {
		this.q = q;
		clearTimeout(this.#timer);
		this.#timer = setTimeout(() => void this.reload(), delay);
	}
}
