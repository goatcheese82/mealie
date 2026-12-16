<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Checkbox from '#lib/components/ui/checkbox.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { loadImportOptions } from '#lib/recipes/import-options.js';
	import {
		IMPORT_APPS,
		IMPORT_KEY,
		MAX_APP_BYTES,
		MAX_BULK_URLS,
		MAX_DOCUMENT_BYTES,
		MAX_FILE_BYTES,
		MAX_PHOTO_BYTES,
		NO_AI,
		RETRY_KEY,
		appName,
		availableModes,
		bulkLines,
		documentAccept,
		parseApp,
		parseImportChoices,
		settled,
		startURL,
		tooBig,
		type ImportApp,
		type ImportBatchSummary,
		type ImportMode,
		type ImportWarning,
		type RecipeImport
	} from '#lib/recipes/import.js';
	import { cn } from '#lib/utils.js';

	const warningText: Record<ImportWarning, () => string> = {
		no_recipe_data: m.import_warning_no_recipe_data,
		image_failed: m.import_warning_image_failed,
		asset_failed: m.import_warning_asset_failed,
		ingredients_as_text: m.import_warning_ingredients_as_text
	};
	const fileInput =
		'w-full min-w-0 text-sm file:mr-3 file:h-9 file:rounded-md file:border file:border-input file:bg-transparent file:px-3 file:text-sm file:font-medium';
	const modes: { mode: ImportMode; label: () => string }[] = [
		{ mode: 'url', label: m.import_from_url },
		{ mode: 'bulk', label: m.import_from_bulk },
		{ mode: 'text', label: m.import_from_text },
		{ mode: 'file', label: m.import_from_file },
		{ mode: 'app', label: m.import_from_app },
		{ mode: 'photo', label: m.import_from_photo },
		{ mode: 'document', label: m.import_from_document },
		{ mode: 'video', label: m.import_from_video }
	];

	const appHint: Record<ImportApp, () => string> = {
		chowdown: m.import_app_hint_chowdown,
		cookn: m.import_app_hint_cookn,
		copymethat: m.import_app_hint_copymethat,
		myrecipebox: m.import_app_hint_myrecipebox,
		nextcloud: m.import_app_hint_nextcloud,
		paprika: m.import_app_hint_paprika,
		plantoeat: m.import_app_hint_plantoeat,
		recipekeeper: m.import_app_hint_recipekeeper,
		tandoor: m.import_app_hint_tandoor
	};
	// Where the browser keeps the app of the last export.
	const APP_KEY = 'mealie.import.app.v1';

	function storedApp(): string | null {
		try {
			return localStorage.getItem(APP_KEY);
		} catch {
			return null;
		}
	}

	function stored(): string | null {
		// A browser can refuse storage. The page then starts with the choices off.
		try {
			return localStorage.getItem(IMPORT_KEY);
		} catch {
			return null;
		}
	}

	/** The addresses that the page of a batch left here to try again. It reads them one time. */
	function retry(): string {
		try {
			const text = sessionStorage.getItem(RETRY_KEY) ?? '';
			sessionStorage.removeItem(RETRY_KEY);
			return text;
		} catch {
			return '';
		}
	}

	const fmt = (d: string) =>
		new Date(d).toLocaleString(getLocale(), { dateStyle: 'medium', timeStyle: 'short' });

	const again = retry();
	let mode = $state<ImportMode>(again ? 'bulk' : 'url');
	let bulk = $state(again);
	const bulkCount = $derived(bulkLines(bulk).length);
	// The household's last imports of several pages. They show below the form.
	let recent = $state<ImportBatchSummary[]>([]);
	// A link can open this page with the address filled in.
	let url = $state(startURL(page.url.searchParams));
	let text = $state('');
	let textURL = $state('');
	let file = $state<File | null>(null);
	let photos = $state<File[]>([]);
	let video = $state('');
	let appChoice = $state<string>(parseApp(storedApp()));
	const app = $derived(parseApp(appChoice));
	const appAccept = $derived(IMPORT_APPS.find((a) => a.app === app)?.accept ?? '');
	let choices = $state(parseImportChoices(stored()));
	let busy = $state(false);
	let error = $state('');

	// What the server can do with an AI model. Until it answers, the page shows no AI choice.
	let options = $state(NO_AI);
	const offered = $derived(availableModes(options));
	// A model reads the pages that have no recipe data.
	const pagesWithAI = $derived(options.aiPages && choices.useAI);
	// These imports run in the background, and the page of the import shows them.
	const background = $derived(
		mode === 'bulk' ||
			mode === 'app' ||
			mode === 'photo' ||
			mode === 'document' ||
			mode === 'video' ||
			(mode === 'url' && pagesWithAI)
	);
	const usesAI = $derived(
		mode === 'photo' ||
			mode === 'document' ||
			mode === 'video' ||
			((mode === 'url' || mode === 'bulk') && pagesWithAI)
	);

	// The file field goes away with its mode, so the files it had go too.
	function choose(next: ImportMode) {
		if (next === mode) return;
		mode = next;
		file = null;
		photos = [];
		error = '';
	}

	function photosProblem(list: File[]): string {
		if (list.length > options.maxPhotos) {
			return m.import_photos_too_many({ max: options.maxPhotos });
		}
		if (list.some((photo) => photo.size > MAX_PHOTO_BYTES)) return m.import_photo_too_big();
		return '';
	}

	// An import that worked, but not completely. A complete one opens the recipe.
	let partial = $state<RecipeImport | undefined>();

	$effect(() => {
		const snapshot = JSON.stringify(choices);
		try {
			localStorage.setItem(IMPORT_KEY, snapshot);
		} catch {
			// The import works without the stored choices.
		}
	});

	$effect(() => {
		void loadImportOptions().then((next) => (options = next));
	});

	$effect(() => {
		void api
			.GET('/api/v1/recipes/import/batches')
			.then(({ data }) => (recent = data?.items ?? []))
			.catch(() => undefined);
	});

	/** Starts an import of web addresses in the background and opens its page. */
	async function runAddresses(urls: string[], source: 'pages' | 'videos') {
		busy = true;
		error = '';
		partial = undefined;
		const pages = source === 'pages';
		const result = await api
			.POST('/api/v1/recipes/import/batches', {
				body: {
					urls,
					source,
					importTags: pages && choices.importTags,
					importCategories: pages && choices.importCategories,
					useAI: pages && pagesWithAI
				}
			})
			.catch(() => undefined);
		busy = false;
		if (!result?.data) {
			error = problemMessage(result?.error, m.error_generic());
			return;
		}
		await goto(resolve('/(app)/recipes/import/[id]', { id: result.data.id }));
	}

	/** Sends the export file of an app. The server reads it, and imports its recipes in the background. */
	async function runApp(upload: File) {
		busy = true;
		error = '';
		partial = undefined;
		try {
			localStorage.setItem(APP_KEY, app);
		} catch {
			// The page starts with Paprika next time.
		}
		const result = await api
			.POST('/api/v1/recipes/import/apps', {
				params: {
					query: { app, importTags: choices.importTags, importCategories: choices.importCategories }
				},
				// The generated type names the file as text. The serializer sends the file itself.
				body: upload.name,
				bodySerializer: () => upload,
				headers: { 'Content-Type': 'application/octet-stream' }
			})
			.catch(() => undefined);
		busy = false;
		if (!result?.data) {
			// A broken connection has no answer, for example when a proxy refuses a large file.
			error = problemMessage(result?.error, m.upload_failed());
			return;
		}
		await goto(resolve('/(app)/recipes/import/[id]', { id: result.data.id }));
	}

	/** Sends photos or a document. A model reads them in the background. */
	async function runFiles(files: File[]) {
		busy = true;
		error = '';
		partial = undefined;
		const result = await api
			.POST('/api/v1/recipes/import/uploads', {
				// The generated type names the files as text. The serializer sends the form.
				body: { files: files.map((f) => f.name) },
				bodySerializer: () => {
					const data = new FormData();
					for (const f of files) data.append('files', f);
					return data;
				}
			})
			.catch(() => undefined);
		busy = false;
		if (!result?.data) {
			// A broken connection has no answer, for example when a proxy refuses a large file.
			error = problemMessage(result?.error, m.upload_failed());
			return;
		}
		await goto(resolve('/(app)/recipes/import/[id]', { id: result.data.id }));
	}

	async function run(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		if (mode === 'bulk') {
			if (bulkCount > MAX_BULK_URLS) {
				error = m.import_bulk_too_many({ count: bulkCount, max: MAX_BULK_URLS });
				return;
			}
			await runAddresses(bulkLines(bulk), 'pages');
			return;
		}
		if (mode === 'url' && pagesWithAI) {
			await runAddresses([url.trim()], 'pages');
			return;
		}
		if (mode === 'video') {
			await runAddresses([video.trim()], 'videos');
			return;
		}
		if (mode === 'app') {
			if (!file) error = m.import_file_missing();
			else if (file.size > MAX_APP_BYTES) error = m.import_app_too_big();
			else await runApp(file);
			return;
		}
		if (mode === 'photo') {
			error = photos.length === 0 ? m.import_file_missing() : photosProblem(photos);
			if (!error) await runFiles(photos);
			return;
		}
		if (mode === 'document') {
			if (!file) error = m.import_file_missing();
			else if (file.size > MAX_DOCUMENT_BYTES) error = m.import_document_too_big();
			else await runFiles([file]);
			return;
		}
		if (mode === 'text' && tooBig(text)) {
			error = m.import_text_too_big();
			return;
		}
		const upload = mode === 'file' ? file : null;
		if (mode === 'file' && !upload) {
			error = m.import_file_missing();
			return;
		}
		if (upload && upload.size > MAX_FILE_BYTES) {
			error = m.import_file_too_big();
			return;
		}
		busy = true;
		error = '';
		partial = undefined;
		const options = { importTags: choices.importTags, importCategories: choices.importCategories };
		const result = await (
			upload
				? api.POST('/api/v1/recipes/import/file', {
						// The generated type names the file as text. The serializer sends the form.
						body: { file: upload.name },
						bodySerializer: () => {
							const data = new FormData();
							data.append('file', upload);
							return data;
						}
					})
				: mode === 'url'
					? api.POST('/api/v1/recipes/import/url', { body: { url: url.trim(), ...options } })
					: api.POST('/api/v1/recipes/import/html', {
							body: { data: text, url: textURL.trim() || undefined, ...options }
						})
		).catch(() => undefined);
		busy = false;
		if (!result?.data) {
			// A broken connection has no answer, for example when a proxy refuses a large file.
			error = problemMessage(result?.error, upload ? m.upload_failed() : m.error_generic());
			return;
		}
		if (result.data.warnings.length === 0) {
			await goto(resolve('/(app)/recipe/[slug]', { slug: result.data.recipe.slug }));
			return;
		}
		partial = result.data;
	}
</script>

<svelte:head><title>{m.import_title()} · {m.app_name()}</title></svelte:head>

<div>
	<h1 class="text-3xl font-semibold tracking-tight">{m.import_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.import_intro()}</p>
</div>

<Card>
	<form class="grid gap-4" onsubmit={run}>
		<div role="group" aria-label={m.import_mode()} class="flex flex-wrap gap-1">
			{#each modes.filter((choice) => offered.includes(choice.mode)) as choice (choice.mode)}
				<button
					type="button"
					aria-pressed={mode === choice.mode}
					class={cn(
						'rounded-md px-3 py-1.5 text-sm hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
						mode === choice.mode && 'bg-accent font-medium'
					)}
					onclick={() => choose(choice.mode)}
				>
					{choice.label()}
				</button>
			{/each}
		</div>

		{#if mode === 'url'}
			<Field
				label={m.import_url()}
				hint={m.import_url_hint()}
				bind:value={url}
				inputmode="url"
				autocapitalize="off"
				autocomplete="off"
				spellcheck="false"
				maxlength={4096}
				required
			/>
		{:else if mode === 'bulk'}
			<Textarea
				label={m.import_bulk_urls()}
				hint={m.import_bulk_hint({ max: MAX_BULK_URLS })}
				bind:value={bulk}
				rows={8}
				inputmode="url"
				autocapitalize="off"
				autocomplete="off"
				spellcheck="false"
				wrap="off"
				class="[&_textarea]:font-mono"
				required
			/>
			<p
				class={cn(
					'text-sm text-muted-foreground',
					bulkCount > MAX_BULK_URLS && 'font-medium text-destructive'
				)}
			>
				{bulkCount > MAX_BULK_URLS
					? m.import_bulk_too_many({ count: bulkCount, max: MAX_BULK_URLS })
					: m.import_bulk_count({ count: bulkCount })}
			</p>
		{:else if mode === 'file'}
			<div class="grid gap-1.5">
				<label for="import-file" class="text-sm font-medium">{m.import_file()}</label>
				<input
					id="import-file"
					type="file"
					accept=".zip,.json,application/zip,application/json"
					aria-describedby="import-file-hint"
					onchange={(e) => {
						file = e.currentTarget.files?.[0] ?? null;
						error = '';
					}}
					class={fileInput}
				/>
				<p id="import-file-hint" class="text-xs text-muted-foreground">{m.import_file_hint()}</p>
			</div>
		{:else if mode === 'app'}
			<Select label={m.import_app()} bind:value={appChoice} class="max-w-sm">
				{#each IMPORT_APPS as choice (choice.app)}
					<option value={choice.app}>{choice.name}</option>
				{/each}
			</Select>
			<div class="grid gap-1.5">
				<label for="import-app-file" class="text-sm font-medium">{m.import_app_file()}</label>
				<input
					id="import-app-file"
					type="file"
					accept={appAccept}
					aria-describedby="import-app-hint import-app-limits"
					onchange={(e) => {
						file = e.currentTarget.files?.[0] ?? null;
						error = file && file.size > MAX_APP_BYTES ? m.import_app_too_big() : '';
					}}
					class={fileInput}
				/>
				<p id="import-app-hint" class="text-xs text-muted-foreground">{appHint[app]()}</p>
				<p id="import-app-limits" class="text-xs text-muted-foreground">{m.import_app_limits()}</p>
			</div>
		{:else if mode === 'photo'}
			<div class="grid gap-1.5">
				<label for="import-photos" class="text-sm font-medium">{m.import_photos()}</label>
				<input
					id="import-photos"
					type="file"
					accept="image/*"
					multiple
					aria-describedby="import-photos-hint"
					onchange={(e) => {
						photos = Array.from(e.currentTarget.files ?? []);
						error = photosProblem(photos);
					}}
					class={fileInput}
				/>
				<p id="import-photos-hint" class="text-xs text-muted-foreground">
					{m.import_photos_hint({ max: options.maxPhotos })}
				</p>
				{#if photos.length > 0}
					<p class="text-sm text-muted-foreground">
						{m.import_photos_chosen({ count: photos.length })}
					</p>
				{/if}
			</div>
		{:else if mode === 'document'}
			<div class="grid gap-1.5">
				<label for="import-document" class="text-sm font-medium">{m.import_document()}</label>
				<input
					id="import-document"
					type="file"
					accept={documentAccept(options)}
					aria-describedby="import-document-hint"
					onchange={(e) => {
						file = e.currentTarget.files?.[0] ?? null;
						error = file && file.size > MAX_DOCUMENT_BYTES ? m.import_document_too_big() : '';
					}}
					class={fileInput}
				/>
				<p id="import-document-hint" class="text-xs text-muted-foreground">
					{m.import_document_hint({ kinds: options.documents.join(', ') })}
				</p>
			</div>
		{:else if mode === 'video'}
			<Field
				label={m.import_video()}
				hint={options.videoSpeech ? m.import_video_hint_speech() : m.import_video_hint()}
				bind:value={video}
				inputmode="url"
				autocapitalize="off"
				autocomplete="off"
				spellcheck="false"
				maxlength={4096}
				required
			/>
		{:else}
			<Textarea
				label={m.import_text()}
				hint={m.import_text_hint()}
				bind:value={text}
				rows={10}
				spellcheck="false"
				class="[&_textarea]:font-mono"
				required
			/>
			<Field
				label={m.import_text_url()}
				bind:value={textURL}
				inputmode="url"
				autocapitalize="off"
				autocomplete="off"
				spellcheck="false"
				maxlength={2048}
			/>
		{/if}

		{#if mode === 'url' || mode === 'bulk' || mode === 'text' || mode === 'app'}
			<div class="grid gap-2">
				<Checkbox
					label={mode === 'app' ? m.import_app_tags() : m.import_tags()}
					bind:checked={choices.importTags}
				/>
				<Checkbox
					label={mode === 'app' ? m.import_app_categories() : m.import_categories()}
					bind:checked={choices.importCategories}
				/>
				{#if options.aiPages && (mode === 'url' || mode === 'bulk')}
					<Checkbox label={m.import_use_ai()} bind:checked={choices.useAI} />
				{/if}
			</div>
		{/if}

		{#if usesAI}
			<p class="text-sm text-muted-foreground">{m.import_ai_notice()}</p>
		{/if}

		{#if error}<Alert tone="error">{error}</Alert>{/if}

		<div class="flex flex-wrap items-center gap-3">
			<Button type="submit" disabled={busy}>
				{background ? m.import_bulk_submit() : m.import_submit()}
			</Button>
			<a href={resolve('/(app)/recipes')} class={buttonVariants({ variant: 'outline' })}>
				{m.cancel()}
			</a>
			<!-- The text is always in the page, so a screen reader hears when it changes. -->
			<p class="text-sm text-muted-foreground" role="status">
				{busy && mode === 'app'
					? m.import_app_reading()
					: busy && !background
						? m.import_busy()
						: ''}
			</p>
		</div>
	</form>
</Card>

{#if partial}
	<Card title={m.import_done({ name: partial.recipe.name })}>
		<ul class="grid list-disc gap-1 pl-5 text-sm">
			{#each partial.warnings as warning (warning)}
				<li>{warningText[warning]()}</li>
			{/each}
		</ul>
		<div class="mt-4 flex flex-wrap gap-3">
			<a
				href={resolve('/(app)/recipe/[slug]/edit', { slug: partial.recipe.slug })}
				class={buttonVariants()}
			>
				{m.import_edit()}
			</a>
			<a
				href={resolve('/(app)/recipe/[slug]', { slug: partial.recipe.slug })}
				class={buttonVariants({ variant: 'outline' })}
			>
				{m.import_open()}
			</a>
		</div>
	</Card>
{/if}

{#if recent.length > 0}
	<Card title={m.import_recent()} description={m.import_recent_intro()}>
		<ul class="grid gap-2 text-sm">
			{#each recent as batch (batch.id)}
				<li class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
					<a
						href={resolve('/(app)/recipes/import/[id]', { id: batch.id })}
						class="font-medium text-primary underline-offset-4 hover:underline"
					>
						{m.import_recent_open({ date: fmt(batch.createdAt) })}
					</a>
					{#if batch.source}
						<span class="font-medium">{m.import_recent_app({ app: appName(batch.source) })}</span>
					{/if}
					<span class="text-muted-foreground">
						{batch.finished
							? m.import_recent_finished({ done: batch.done, failed: batch.failed })
							: m.import_recent_working({ count: settled(batch), total: batch.total })}
					</span>
				</li>
			{/each}
		</ul>
	</Card>
{/if}
