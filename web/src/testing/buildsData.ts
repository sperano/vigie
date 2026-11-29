// Builds snapshots for the tests: the Go tests' testdata file, decoded by
// hand, and small builders of queues and builds.
import type { Build, Builder, BuildsSnapshot, Queue } from '../lib/builds';

export const MINUTE_MS = 60_000;
/** internal/builds/testdata/snapshot.json's generatedAt. */
export const GENERATED_AT = Date.parse('2026-11-28T12:05:00Z');

export function build(fields: Partial<Build> & Pick<Build, 'id'>): Build {
	return {
		image: 'vigie',
		environment: 'hollingsworth',
		kind: 'manual',
		ref: 'main',
		branch: '',
		sha: '',
		state: 'queued',
		reason: '',
		requestedBy: 'eric',
		source: 'api',
		attempt: 1,
		taskName: '',
		createdAt: GENERATED_AT - MINUTE_MS,
		notBefore: undefined,
		firstSeenAt: undefined,
		startedAt: undefined,
		finishedAt: undefined,
		cancelledBy: '',
		mergedIds: [],
		result: undefined,
		...fields
	};
}

export function queue(fields: Partial<Queue> & Pick<Queue, 'image'>): Queue {
	return { environment: 'hollingsworth', running: undefined, pending: [], finished: [], ...fields };
}

export function buildsSnapshot(
	queues: readonly Queue[],
	builders?: readonly Builder[]
): BuildsSnapshot {
	return { generatedAt: GENERATED_AT, builders, queues };
}

/** A build as fonderie sends it, omitempty fields left out. */
export function buildJSON(b: Build): Record<string, unknown> {
	const iso = (ms: number | undefined) =>
		ms === undefined ? undefined : new Date(ms).toISOString();
	const out: Record<string, unknown> = {
		id: b.id,
		image: b.image,
		environment: b.environment,
		kind: b.kind,
		ref: b.ref,
		branch: b.branch || undefined,
		sha: b.sha || undefined,
		state: b.state,
		reason: b.reason || undefined,
		requestedBy: b.requestedBy,
		source: b.source,
		attempt: b.attempt,
		taskName: b.taskName || undefined,
		createdAt: iso(b.createdAt),
		notBefore: iso(b.notBefore),
		firstSeenAt: iso(b.firstSeenAt),
		startedAt: iso(b.startedAt),
		finishedAt: iso(b.finishedAt),
		cancelledBy: b.cancelledBy || undefined,
		mergedIds: b.mergedIds.length > 0 ? b.mergedIds : undefined,
		result: b.result
	};
	return JSON.parse(JSON.stringify(out)) as Record<string, unknown>;
}

/** A builds snapshot as fonderie sends it. */
export function buildsSnapshotJSON(s: BuildsSnapshot): Record<string, unknown> {
	return {
		generatedAt: new Date(s.generatedAt).toISOString(),
		...(s.builders === undefined
			? {}
			: {
					builders: s.builders.map((b) => ({
						platform: b.platform,
						address: b.address,
						state: b.state,
						workers: b.workers,
						checkedAt: new Date(b.checkedAt).toISOString(),
						since: new Date(b.since).toISOString(),
						...(b.error ? { error: b.error } : {})
					}))
				}),
		queues: s.queues.map((q) => ({
			image: q.image,
			environment: q.environment,
			running: q.running ? buildJSON(q.running) : null,
			pending: q.pending.map(buildJSON),
			finished: q.finished.map(buildJSON)
		}))
	};
}

/** internal/builds/testdata/snapshot.json, decoded by hand. */
export const TESTDATA: BuildsSnapshot = {
	generatedAt: GENERATED_AT,
	builders: [
		{
			platform: 'linux/amd64',
			address: 'tcp://buildkit-publish-amd64.buildkit.svc:1234',
			state: 'healthy',
			workers: 1,
			checkedAt: Date.parse('2026-11-28T12:04:30Z'),
			since: Date.parse('2026-11-28T08:00:00Z'),
			error: ''
		},
		{
			platform: 'linux/arm64',
			address: 'tcp://buildkit-publish-arm64.buildkit.svc:1234',
			state: 'unreachable',
			workers: 0,
			checkedAt: Date.parse('2026-11-28T12:04:30Z'),
			since: Date.parse('2026-11-28T11:50:00Z'),
			error: 'context deadline exceeded'
		}
	],
	queues: [
		queue({
			image: 'puckdb',
			running: build({
				id: '20261128-120000-ab12',
				image: 'puckdb',
				branch: 'main',
				sha: '0123456789abcdef0123456789abcdef01234567',
				state: 'running',
				taskName: 'image-build-puckdb-20261128-120000-ab12',
				createdAt: Date.parse('2026-11-28T12:00:00Z'),
				firstSeenAt: Date.parse('2026-11-28T12:00:00Z'),
				startedAt: Date.parse('2026-11-28T12:00:05Z')
			}),
			pending: [
				build({
					id: 'push-0123456789ab-a1b2c3',
					image: 'puckdb',
					kind: 'branch-head',
					branch: 'main',
					sha: '89abcdef0123456789abcdef0123456789abcdef',
					state: 'waiting',
					reason: 'missing required checks: ci',
					requestedBy: 'github:eric',
					source: 'push',
					createdAt: Date.parse('2026-11-28T12:01:00Z'),
					notBefore: Date.parse('2026-11-28T12:06:00Z'),
					mergedIds: ['push-0011223344aa-a1b2c3']
				})
			],
			finished: [
				build({
					id: '20261127-090000-cd34',
					image: 'puckdb',
					ref: 'v1.2',
					state: 'cancelled',
					createdAt: Date.parse('2026-11-27T09:00:00Z'),
					finishedAt: Date.parse('2026-11-27T09:02:00Z'),
					cancelledBy: 'eric'
				}),
				build({
					id: '20261126-080000-ef56',
					image: 'puckdb',
					sha: 'fedcba9876543210fedcba9876543210fedcba98',
					state: 'succeeded',
					attempt: 2,
					taskName: 'image-build-puckdb-20261126-080000-ef56',
					createdAt: Date.parse('2026-11-26T08:00:00Z'),
					startedAt: Date.parse('2026-11-26T08:00:10Z'),
					finishedAt: Date.parse('2026-11-26T08:09:00Z'),
					result: { status: 'published', step: '', error: '', pinPullRequest: '' }
				})
			]
		}),
		queue({ image: 'vigie' })
	]
};
