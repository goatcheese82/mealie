<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { m } from '#lib/paraglide/messages.js';
</script>

<svelte:head><title>{m.app_name()}</title></svelte:head>

<h1 class="text-3xl font-semibold tracking-tight">
	{page.status === 404 ? m.error_not_found() : m.error_generic()}
</h1>
<p><a class="text-link underline" href={resolve('/(app)/recipes')}>{m.error_to_recipes()}</a></p>
