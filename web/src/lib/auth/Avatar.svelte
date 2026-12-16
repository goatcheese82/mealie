<script lang="ts">
	import { cn } from '#lib/utils.js';
	import { initials } from './initials.js';

	type Props = {
		user: { fullName?: string; username?: string; image?: string } | null;
		class?: string;
	};
	let { user, class: className }: Props = $props();

	// The address that did not load. The letters show in its place.
	let broken = $state('');
	const image = $derived(user?.image && user.image !== broken ? user.image : '');
</script>

<!-- The name of the person is next to each avatar, so the avatar is not read out. -->
{#if image}
	<img
		src={image}
		alt=""
		aria-hidden="true"
		onerror={() => (broken = image)}
		class={cn(
			'size-7 shrink-0 rounded-full bg-sidebar-primary object-cover select-none',
			className
		)}
	/>
{:else}
	<span
		aria-hidden="true"
		class={cn(
			'flex size-7 shrink-0 items-center justify-center rounded-full bg-sidebar-primary text-xs font-semibold text-sidebar-primary-foreground select-none',
			className
		)}
	>
		{initials(user?.fullName, user?.username)}
	</span>
{/if}
