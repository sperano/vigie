<script lang="ts">
	import type { Build } from './lib/builds';
	import {
		durationText,
		failureText,
		finishedLabel,
		finishedSeverity,
		finishedText,
		refText,
		shortSha
	} from './lib/buildsView';
	import { TITLE_SEP } from './lib/format';

	interface Props {
		/** Newest first, as fonderie sends them. */
		finished: readonly Build[];
		/** fonderie's time now, which the ages are computed against. */
		now: number;
	}

	let { finished, now }: Props = $props();

	const facts = (build: Build) =>
		[finishedText(build, now), durationText(build)].filter((f) => f !== '').join(TITLE_SEP);
</script>

<details class="recent">
	<summary>Recent · last {finished.length}</summary>
	<ol>
		{#each finished as build (build.id)}
			{@const failure = failureText(build)}
			<li data-id={build.id}>
				<span class="severity-pill {finishedSeverity(build)}">{finishedLabel(build)}</span>
				<span class="ref">{refText(build)}</span>
				{#if build.sha}<code title={build.sha}>{shortSha(build.sha)}</code>{/if}
				{#if facts(build)}<span class="facts">{facts(build)}</span>{/if}
				{#if build.result?.pinPullRequest}<a
						href={build.result.pinPullRequest}
						target="_blank"
						rel="noopener noreferrer">pin PR</a
					>{/if}
				{#if failure}<div class="failure">{failure}</div>{/if}
			</li>
		{/each}
	</ol>
</details>

<style>
	.recent {
		margin-top: var(--space-2);
	}

	summary {
		color: var(--color-muted);
		font-size: var(--font-size-xs);
		cursor: pointer;
	}

	ol {
		margin: var(--space-1) 0 0;
		padding: 0;
		list-style: none;
	}

	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-1) var(--space-3);
		padding: var(--space-1) 0;
	}

	code {
		font-family: var(--font-mono);
		font-size: var(--font-size-xs);
	}

	.facts {
		color: var(--color-muted);
		font-size: var(--font-size-xs);
	}

	.failure {
		flex-basis: 100%;
		color: var(--color-failed);
		font-size: var(--font-size-xs);
		overflow-wrap: anywhere;
	}
</style>
