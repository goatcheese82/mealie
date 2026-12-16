<script lang="ts">
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { MAX_IMAGE_BYTES, type ImageChange } from './media.js';

	type Props = {
		/** The address of the image the recipe has now. */
		current?: string;
		/** What to do to the image when the recipe is saved. */
		change: ImageChange;
	};
	let { current, change = $bindable() }: Props = $props();

	const inputId = $props.id();
	let input = $state<HTMLInputElement>();
	let tooBig = $state(false);

	// A local address shows the chosen file before it is uploaded.
	const preview = $derived(change.file ? URL.createObjectURL(change.file) : '');
	$effect(() => {
		const address = preview;
		return () => {
			if (address) URL.revokeObjectURL(address);
		};
	});
	const shown = $derived(preview || (change.remove ? '' : (current ?? '')));

	function choose(e: Event & { currentTarget: HTMLInputElement }) {
		const file = e.currentTarget.files?.[0] ?? null;
		tooBig = !!file && file.size > MAX_IMAGE_BYTES;
		change = { file: tooBig ? null : file, remove: tooBig ? change.remove : false };
		if (tooBig) e.currentTarget.value = '';
	}

	function clear() {
		if (input) input.value = '';
		tooBig = false;
		// Dropping a new file goes back to the saved image. Else the saved image goes.
		change = change.file ? { file: null, remove: false } : { file: null, remove: true };
	}
</script>

<div class="grid gap-3 sm:grid-cols-[14rem_1fr] sm:items-start">
	{#if shown}
		<img src={shown} alt="" class="aspect-[4/3] w-full rounded-lg border object-cover" />
	{:else}
		<div
			class="flex aspect-[3/1] w-full items-center justify-center rounded-lg border border-dashed p-3 text-center text-sm text-muted-foreground sm:aspect-[4/3]"
		>
			{change.remove ? m.recipe_image_removed() : m.recipe_image_none()}
		</div>
	{/if}
	<div class="grid gap-2">
		<label for={inputId} class="text-sm font-medium">{m.recipe_image_choose()}</label>
		<input
			id={inputId}
			bind:this={input}
			type="file"
			accept="image/jpeg,image/png,image/webp,image/gif,image/tiff,image/heic,image/heif,image/avif,.heic,.heif,.avif"
			aria-describedby="{inputId}-hint"
			onchange={choose}
			class="w-full min-w-0 text-sm file:mr-3 file:h-9 file:rounded-md file:border file:border-input file:bg-card file:px-3 file:text-sm file:font-medium"
		/>
		<p id="{inputId}-hint" class="text-xs text-muted-foreground">{m.recipe_image_hint()}</p>
		{#if tooBig}<Alert tone="error">{m.recipe_image_too_big()}</Alert>{/if}
		{#if change.file}
			<p class="text-sm">{m.recipe_image_new()}</p>
		{/if}
		<div class="flex flex-wrap gap-2">
			{#if change.file || (current && !change.remove)}
				<Button variant="outline" size="sm" onclick={clear}>{m.recipe_image_remove()}</Button>
			{:else if current && change.remove}
				<Button
					variant="outline"
					size="sm"
					onclick={() => (change = { file: null, remove: false })}
				>
					{m.recipe_image_keep()}
				</Button>
			{/if}
		</div>
	</div>
</div>
