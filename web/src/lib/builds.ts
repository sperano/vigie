// fonderie's build queues as `vigie serve` relays them (GET /api/v1/builds
// and every event of /api/v1/builds/events), mirrored from
// internal/builds/types.go and decoded from their JSON. Times are
// milliseconds since the epoch.
import { count, DecodeError, object, string, webTarget, type Fields } from './decode';

/** A build's state. fonderie's word: the page shows it as sent. */
export type BuildState =
	| 'queued'
	| 'waiting'
	| 'running'
	| 'succeeded'
	| 'failed'
	| 'superseded'
	| 'deferred'
	| 'cancelled'
	| (string & {});

/** A BuildKit builder's health, as fonderie's probes report it. */
export type BuilderState = 'healthy' | 'unreachable' | 'refused' | (string & {});

/** The part of the runner's result JSON the page shows. */
export interface BuildResult {
	/** The runner's status, more precise than the state (`already-pinned`); empty when unset. */
	readonly status: string;
	/** The step that failed, empty when unset. */
	readonly step: string;
	readonly error: string;
	/** The pin pull request's http(s) URL, empty when none (or another kind). */
	readonly pinPullRequest: string;
}

/** One build request; optional strings are empty when unset. */
export interface Build {
	readonly id: string;
	readonly image: string;
	readonly environment: string;
	/** manual or branch-head */
	readonly kind: string;
	readonly ref: string;
	readonly branch: string;
	readonly sha: string;
	readonly state: BuildState;
	readonly reason: string;
	readonly requestedBy: string;
	/** api, push or reconcile */
	readonly source: string;
	readonly attempt: number;
	readonly taskName: string;
	readonly createdAt: number;
	readonly notBefore: number | undefined;
	readonly firstSeenAt: number | undefined;
	readonly startedAt: number | undefined;
	readonly finishedAt: number | undefined;
	readonly cancelledBy: string;
	readonly mergedIds: readonly string[];
	/** undefined when the build has no result. */
	readonly result: BuildResult | undefined;
}

/** One (image, environment) key. */
export interface Queue {
	readonly image: string;
	readonly environment: string;
	/** undefined when none runs. */
	readonly running: Build | undefined;
	/** In start order. */
	readonly pending: readonly Build[];
	/** The last ones, newest first. */
	readonly finished: readonly Build[];
}

/** A BuildKit builder's latest probe. */
export interface Builder {
	/** linux/amd64 or linux/arm64 */
	readonly platform: string;
	readonly address: string;
	readonly state: BuilderState;
	/** 0 unless healthy. */
	readonly workers: number;
	/** When the latest probe started. */
	readonly checkedAt: number;
	/** When the current state began. */
	readonly since: number;
	/** The probe's error, empty when healthy. */
	readonly error: string;
}

export interface BuildsSnapshot {
	readonly generatedAt: number;
	/** undefined when fonderie's builder probes are off; empty until their first round ends. */
	readonly builders: readonly Builder[] | undefined;
	readonly queues: readonly Queue[];
}

function time(o: Fields, key: string, path: string): number {
	const ms = Date.parse(string(o, key, path));
	if (Number.isNaN(ms)) throw new DecodeError(`${path}.${key} is not a time`);
	return ms;
}

/** An absent field, as Go's omitempty leaves it out. */
const absent = (o: Fields, key: string) => o[key] === undefined || o[key] === null;

function optionalString(o: Fields, key: string, path: string): string {
	return absent(o, key) ? '' : string(o, key, path);
}

function optionalTime(o: Fields, key: string, path: string): number | undefined {
	return absent(o, key) ? undefined : time(o, key, path);
}

function array(o: Fields, key: string, path: string): unknown[] {
	const v = o[key];
	if (!Array.isArray(v)) throw new DecodeError(`${path}.${key} is not an array`);
	return v;
}

function strings(o: Fields, key: string, path: string): string[] {
	if (absent(o, key)) return [];
	return array(o, key, path).map((v, i) => {
		if (typeof v !== 'string') throw new DecodeError(`${path}.${key}[${i}] is not a string`);
		return v;
	});
}

/** The runner's result: any JSON object; fields of another type count as unset. */
function decodeResult(o: Fields, path: string): BuildResult | undefined {
	if (absent(o, 'result')) return undefined;
	const r = object(o['result'], `${path}.result`);
	const text = (key: string) => (typeof r[key] === 'string' ? r[key] : '');
	return {
		status: text('status'),
		step: text('step'),
		error: text('error'),
		pinPullRequest:
			typeof r['pinPullRequest'] === 'string' ? webTarget(r, 'pinPullRequest', path) : ''
	};
}

function decodeBuild(value: unknown, path: string): Build {
	const o = object(value, path);
	return {
		id: string(o, 'id', path),
		image: string(o, 'image', path),
		environment: string(o, 'environment', path),
		kind: string(o, 'kind', path),
		ref: string(o, 'ref', path),
		branch: optionalString(o, 'branch', path),
		sha: optionalString(o, 'sha', path),
		state: string(o, 'state', path),
		reason: optionalString(o, 'reason', path),
		requestedBy: string(o, 'requestedBy', path),
		source: string(o, 'source', path),
		attempt: count(o, 'attempt', path),
		taskName: optionalString(o, 'taskName', path),
		createdAt: time(o, 'createdAt', path),
		notBefore: optionalTime(o, 'notBefore', path),
		firstSeenAt: optionalTime(o, 'firstSeenAt', path),
		startedAt: optionalTime(o, 'startedAt', path),
		finishedAt: optionalTime(o, 'finishedAt', path),
		cancelledBy: optionalString(o, 'cancelledBy', path),
		mergedIds: strings(o, 'mergedIds', path),
		result: decodeResult(o, path)
	};
}

function decodeBuilds(o: Fields, key: string, path: string): Build[] {
	return array(o, key, path).map((b, i) => decodeBuild(b, `${path}.${key}[${i}]`));
}

function decodeQueue(value: unknown, path: string): Queue {
	const o = object(value, path);
	return {
		image: string(o, 'image', path),
		environment: string(o, 'environment', path),
		running: o['running'] === null ? undefined : decodeBuild(o['running'], `${path}.running`),
		pending: decodeBuilds(o, 'pending', path),
		finished: decodeBuilds(o, 'finished', path)
	};
}

function decodeBuilder(value: unknown, path: string): Builder {
	const o = object(value, path);
	return {
		platform: string(o, 'platform', path),
		address: string(o, 'address', path),
		state: string(o, 'state', path),
		workers: count(o, 'workers', path),
		checkedAt: time(o, 'checkedAt', path),
		since: time(o, 'since', path),
		error: optionalString(o, 'error', path)
	};
}

/** Decodes a builds snapshot, throwing a DecodeError that says what is wrong. */
export function decodeBuildsSnapshot(value: unknown): BuildsSnapshot {
	const path = 'builds';
	const o = object(value, path);
	return {
		generatedAt: time(o, 'generatedAt', path),
		builders: absent(o, 'builders')
			? undefined
			: array(o, 'builders', path).map((b, i) => decodeBuilder(b, `${path}.builders[${i}]`)),
		queues: array(o, 'queues', path).map((q, i) => decodeQueue(q, `${path}.queues[${i}]`))
	};
}
