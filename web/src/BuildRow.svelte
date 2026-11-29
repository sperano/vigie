<script lang="ts">
	import type { Build } from './lib/builds';
	import {
		attemptText,
		dueText,
		mergedText,
		refText,
		requestText,
		shortSha,
		startedText
	} from './lib/buildsView';
	import { TITLE_SEP } from './lib/format';

	interface Props {
		build: Build;
		/** fonderie's time now, which the ages are computed against. */
		now: number;
		/** A pending build shows its state, due time, reason and merged requests. */
		pending: boolean;
		/** A cancel was sent: the next snapshot drops the row. */
		cancelling: boolean;
		/** The cancel waits for Confirm or Keep. */
		confirming: boolean;
		oncancel: () => void;
		onconfirm: () => void;
		onkeep: () => void;
	}

	let { build, now, pending, cancelling, confirming, oncancel, onconfirm, onkeep }: Props =
		$props();

	const facts = $derived(
		[
			requestText(build),
			startedText(build, now),
			pending ? dueText(build, now) : '',
			attemptText(build),
			pending ? mergedText(build) : ''
		].filter((f) => f !== '')
	);

	const focus = (el: HTMLElement) => el.focus();
</script>

<li class="build" class:cancelling data-id={build.id}>
	<div class="what">
		{#if pending}<span class="severity-pill attention">{build.state}</span>{/if}
		<span class="ref">{refText(build)}</span>
		{#if build.sha}<code class="sha" title={build.sha}>{shortSha(build.sha)}</code>{/if}
		{#if facts.length > 0}<span class="facts">{facts.join(TITLE_SEP)}</span>{/if}
	</div>
	{#if pending && build.reason}<div class="reason">{build.reason}</div>{/if}
	{#if build.taskName}<div class="task">{build.taskName}</div>{/if}
	<div class="act">
		{#if cancelling}
			<span class="status" role="status">cancelling…</span>
		{:else if confirming}
			<span class="question">Cancel build <code>{build.id}</code>?</span>
			<button type="button" class="confirm" {@attach focus} onclick={onconfirm}>Confirm</button>
			<button type="button" onclick={onkeep}>Keep</button>
		{:else}
			<button type="button" class="cancel" onclick={oncancel}>Cancel</button>
		{/if}
	</div>
</li>

<style>
	.build {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		gap: var(--space-1) var(--space-3);
		padding: var(--space-2) 0;
		border-top: 1px solid var(--color-border);
	}

	.what,
	.reason,
	.task {
		grid-column: 1;
	}

	.what {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-1) var(--space-3);
	}

	.ref {
		font-weight: 600;
	}

	.sha,
	.task,
	code {
		font-family: var(--font-mono);
		font-size: var(--font-size-xs);
	}

	.facts,
	.reason,
	.task {
		color: var(--color-muted);
		font-size: var(--font-size-xs);
	}

	.act {
		grid-column: 2;
		grid-row: 1 / span 3;
		display: flex;
		align-items: center;
		gap: var(--space-2);
		align-self: start;
	}

	.cancelling .what,
	.status {
		color: var(--color-muted);
	}

	button {
		padding: 0 var(--space-2);
		border: 1px solid var(--color-control-border);
		border-radius: var(--radius-sm);
		background: var(--color-surface);
		font-size: var(--font-size-xs);
		cursor: pointer;
	}

	button:hover {
		background: var(--color-hover);
	}

	.confirm {
		border-color: var(--color-failed);
		color: var(--color-failed);
	}
</style>
