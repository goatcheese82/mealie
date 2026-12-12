<script lang="ts">
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { attachFile, fileSize, removeAsset, type RecipeAsset } from './media.js';

	type Props = {
		recipeId: string;
		assets: RecipeAsset[];
		/** Called after a file is attached. */
		onattach?: () => void;
	};
	let { recipeId, assets = $bindable(), onattach }: Props = $props();

	const inputId = $props.id();
	let input = $state<HTMLInputElement>();
	let file = $state<File | null>(null);
	let name = $state('');
	let busy = $state(false);
	let error = $state('');
	// The id of the asset that waits for a second press of Remove.
	let confirming = $state('');

	async function attach() {
		if (!file || busy) return;
		busy = true;
		const result = await attachFile(recipeId, file, name);
		busy = false;
		if ('error' in result) {
			error = result.error;
			return;
		}
		error = '';
		assets = [...assets, result.asset];
		file = null;
		name = '';
		if (input) input.value = '';
		onattach?.();
	}

	async function remove(asset: RecipeAsset) {
		confirming = '';
		if (await removeAsset(recipeId, asset.id)) {
			error = '';
			assets = assets.filter((a) => a.id !== asset.id);
		} else error = m.error_generic();
	}
</script>

<div class="grid gap-4">
	{#if assets.length === 0}
		<p class="text-sm text-muted-foreground">{m.recipe_files_none()}</p>
	{:else}
		<ul class="divide-y rounded-lg border">
			{#each assets as asset (asset.id)}
				<li class="flex flex-wrap items-center gap-2 px-3 py-2">
					<div class="min-w-0 flex-1 basis-full sm:basis-0">
						<span class="font-medium break-words">{asset.name}</span>
						<span class="block text-xs break-all text-muted-foreground">
							{asset.fileName} · {fileSize(asset.sizeBytes, getLocale())}
						</span>
					</div>
					{#if confirming === asset.id}
						<span class="text-sm">{m.recipe_file_remove_confirm({ name: asset.name })}</span>
						<Button variant="destructive" size="sm" onclick={() => remove(asset)}>
							{m.data_delete()}
						</Button>
						<Button variant="outline" size="sm" onclick={() => (confirming = '')}>
							{m.cancel()}
						</Button>
					{:else}
						<Button
							variant="outline"
							size="sm"
							aria-label={m.recipe_file_remove_named({ name: asset.name })}
							onclick={() => (confirming = asset.id)}
						>
							{m.data_delete()}
						</Button>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}

	{#if error}<Alert tone="error">{error}</Alert>{/if}

	<!-- Not a form: this is inside the recipe form, and Enter must not save the recipe. -->
	<div class="grid gap-3 sm:grid-cols-[1fr_1fr_auto] sm:items-end">
		<div class="grid gap-1.5">
			<label for={inputId} class="text-sm font-medium">{m.recipe_file_choose()}</label>
			<input
				id={inputId}
				bind:this={input}
				type="file"
				onchange={(e) => (file = e.currentTarget.files?.[0] ?? null)}
				class="w-full min-w-0 text-sm file:mr-3 file:h-9 file:rounded-md file:border file:border-input file:bg-transparent file:px-3 file:text-sm file:font-medium"
			/>
		</div>
		<Field
			label={m.recipe_file_name()}
			bind:value={name}
			maxlength={128}
			onkeydown={(e: KeyboardEvent) => {
				if (e.key !== 'Enter') return;
				e.preventDefault();
				void attach();
			}}
		/>
		<Button variant="outline" disabled={!file || busy} onclick={attach}>
			{m.recipe_file_attach()}
		</Button>
	</div>
</div>
