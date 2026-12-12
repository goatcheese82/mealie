<script lang="ts">
	import { cn } from '#lib/utils.js';
	import { renderMarkdown } from './markdown.js';

	type Props = { text: string; class?: string };
	let { text, class: className }: Props = $props();
</script>

<div class={cn('markdown', className)}>
	<!-- renderMarkdown escapes HTML and only keeps safe links. -->
	<!-- eslint-disable-next-line svelte/no-at-html-tags -->
	{@html renderMarkdown(text)}
</div>
