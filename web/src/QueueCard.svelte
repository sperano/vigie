<script module lang="ts">
	/** How long a refused or failed cancel's message stays in the card. */
	export const NOTICE_MS = 5000;
</script>

<script lang="ts">
	import { onDestroy } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import BuildRow from './BuildRow.svelte';
	import RecentList from './RecentList.svelte';
	import type { Build, Queue } from './lib/builds';
	import { CancelRefusedError, type BuildsApi } from './lib/buildsApi';
	import { idleText } from './lib/buildsView';
	import type { Timer } from './lib/live';

	interface Props {
		queue: Queue;
		/** fonderie's time now, which the ages are computed against. */
		now: number;
		api: BuildsApi;
		timer: Timer;
	}

	let { queue, now, api, timer }: Props = $props();

	/** The builds a cancel was sent for; the snapshot that drops them ends it. */
	const cancelling = new SvelteSet<string>();
	/** The build whose cancel waits for Confirm or Keep. */
	let confirming = $state<string>();
	let notice = $state('');
	let clearNotice: (() => void) | undefined;
	/** Set once the card is gone, so a cancel answered later arms no timer. */
	let destroyed = false;

	const idle = $derived(queue.running === undefined && queue.pending.length === 0);

	function show(text: string): void {
		if (destroyed) return;
		clearNotice?.();
		notice = text;
		clearNotice = timer(() => {
			notice = '';
			clearNotice = undefined;
		}, NOTICE_MS);
	}

	async function confirm(id: string): Promise<void> {
		confirming = undefined;
		cancelling.add(id);
		try {
			await api.cancel(id);
		} catch (err) {
			cancelling.delete(id);
			const text = err instanceof Error ? err.message : String(err);
			show(err instanceof CancelRefusedError ? `build ${id}: ${text}` : `cancel ${id}: ${text}`);
		}
	}

	onDestroy(() => {
		destroyed = true;
		clearNotice?.();
	});
</script>

{#snippet row(build: Build, pending: boolean)}
	<BuildRow
		{build}
		{now}
		{pending}
		cancelling={cancelling.has(build.id)}
		confirming={confirming === build.id}
		oncancel={() => (confirming = build.id)}
		onconfirm={() => void confirm(build.id)}
		onkeep={() => (confirming = undefined)}
	/>
{/snippet}

<section class="queue" class:idle aria-label="{queue.image} {queue.environment}">
	<h2><span class="image">{queue.image}</span> <span class="env">{queue.environment}</span></h2>
	{#if notice}<p class="notice" role="alert">{notice}</p>{/if}
	{#if idle}
		<p class="idle-line">{idleText(queue, now)}</p>
	{:else}
		{#if queue.running}
			<h3>Running</h3>
			<ul class="running">{@render row(queue.running, false)}</ul>
		{/if}
		{#if queue.pending.length > 0}
			<h3>Pending</h3>
			<ul class="pending">
				{#each queue.pending as build (build.id)}{@render row(build, true)}{/each}
			</ul>
		{/if}
	{/if}
	{#if queue.finished.length > 0}<RecentList finished={queue.finished} {now} />{/if}
</section>

<style>
	.queue {
		padding: var(--space-3) var(--space-4);
		border: 1px solid var(--color-border);
		border-radius: var(--radius);
		background: var(--color-surface);
		box-shadow: 0 1px 2px var(--color-shadow);
	}

	h2 {
		margin: 0 0 var(--space-2);
		font-size: var(--font-size-md);
	}

	.env {
		color: var(--color-muted);
		font-weight: 400;
	}

	h3 {
		margin: var(--space-2) 0 0;
		color: var(--color-muted);
		font-size: var(--font-size-xs);
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.04em;
	}

	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}

	.idle-line {
		margin: 0;
		color: var(--color-muted);
	}

	.notice {
		margin: 0 0 var(--space-2);
		padding: var(--space-1) var(--space-2);
		border-radius: var(--radius-sm);
		background: var(--color-failed-bg);
		color: var(--color-failed);
	}
</style>
