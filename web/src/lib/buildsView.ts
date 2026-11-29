// What the Builds page draws of fonderie's snapshot: the card order, the
// short forms and the colours. The states are fonderie's: the page only
// picks each one's colour from the board's severity palette.
import type { Build, Builder, BuildsSnapshot, Queue } from './builds';
import { TITLE_SEP } from './format';
import type { Connection } from './live';
import type { Severity } from './model';
import { ERROR_PREFIX, STATUS_CONNECTING, STATUS_RECONNECTING } from './status';

/** The characters of a commit SHA shown; the full one is on hover. */
export const SHORT_SHA_LENGTH = 7;
/** The platform prefix the builder chips leave out. */
const PLATFORM_PREFIX = 'linux/';
/** The runner's status of a build whose image was already pinned. */
export const ALREADY_PINNED = 'already-pinned';

const SECOND_MS = 1000;
const MINUTE_MS = 60 * SECOND_MS;
const HOUR_MS = 60 * MINUTE_MS;
const DAY_MS = 24 * HOUR_MS;

const SPAN_UNITS: readonly { readonly suffix: string; readonly ms: number }[] = [
	{ suffix: 'd', ms: DAY_MS },
	{ suffix: 'h', ms: HOUR_MS },
	{ suffix: 'min', ms: MINUTE_MS }
];

/** A span in its largest whole unit: 59 s, 12 min, 3 h, 2 d. */
export function formatSpan(ms: number): string {
	const span = Math.max(ms, 0);
	for (const unit of SPAN_UNITS) {
		if (span >= unit.ms) return `${Math.floor(span / unit.ms)} ${unit.suffix}`;
	}
	return `${Math.floor(span / SECOND_MS)} s`;
}

/**
 * fonderie's time now: its snapshot's generatedAt moved on by the time
 * since the page received it, so that the browser's clock skew does not
 * shift the ages.
 */
export function serverNow(generatedAt: number, receivedAt: number, now: number): number {
	return generatedAt + Math.max(now - receivedAt, 0);
}

/** A queue's identity, which its card keeps across snapshots. */
export function queueKey(q: Pick<Queue, 'image' | 'environment'>): string {
	return `${q.image}\u0000${q.environment}`;
}

function active(q: Queue): boolean {
	return q.running !== undefined || q.pending.length > 0;
}

function byName(a: Queue, b: Queue): number {
	if (a.image !== b.image) return a.image < b.image ? -1 : 1;
	if (a.environment !== b.environment) return a.environment < b.environment ? -1 : 1;
	return 0;
}

/** The cards' order: queues with a running or pending build first, then by image and environment. */
export function orderQueues(snapshot: BuildsSnapshot): Queue[] {
	return [...snapshot.queues].sort((a, b) => Number(active(b)) - Number(active(a)) || byName(a, b));
}

export function shortSha(sha: string): string {
	return sha.slice(0, SHORT_SHA_LENGTH);
}

/** The ref, then the branch when it says more. */
export function refText(b: Pick<Build, 'ref' | 'branch'>): string {
	return b.branch !== '' && b.branch !== b.ref ? `${b.ref} (${b.branch})` : b.ref;
}

/** `api · eric`: where the request came from and who made it. */
export function requestText(b: Pick<Build, 'source' | 'requestedBy'>): string {
	return [b.source, b.requestedBy].filter((p) => p !== '').join(TITLE_SEP);
}

export function platformLabel(platform: string): string {
	return platform.startsWith(PLATFORM_PREFIX) ? platform.slice(PLATFORM_PREFIX.length) : platform;
}

const BUILDER_SEVERITIES: Readonly<Record<string, Severity>> = {
	healthy: 'quiet',
	refused: 'attention',
	unreachable: 'failed'
};

/** A builder's colour; a state this page does not know asks for attention. */
export function builderSeverity(b: Pick<Builder, 'state'>): Severity {
	return BUILDER_SEVERITIES[b.state] ?? 'attention';
}

/** A finished build's state as shown: the runner's `already-pinned` says more than `succeeded`. */
export function finishedLabel(b: Pick<Build, 'state' | 'result'>): string {
	return b.state === 'succeeded' && b.result?.status === ALREADY_PINNED ? ALREADY_PINNED : b.state;
}

const FINISHED_SEVERITIES: Readonly<Record<string, Severity>> = {
	succeeded: 'quiet',
	[ALREADY_PINNED]: 'quiet',
	superseded: 'attention',
	deferred: 'attention',
	cancelled: 'attention',
	failed: 'failed'
};

/** A finished build's colour; a state this page does not know asks for attention. */
export function finishedSeverity(b: Pick<Build, 'state' | 'result'>): Severity {
	return FINISHED_SEVERITIES[finishedLabel(b)] ?? 'attention';
}

/** `started 12 min ago`, empty before it started. */
export function startedText(b: Pick<Build, 'startedAt'>, now: number): string {
	return b.startedAt === undefined ? '' : `started ${formatSpan(now - b.startedAt)} ago`;
}

/** `due in 3 min` while notBefore is ahead, else empty. */
export function dueText(b: Pick<Build, 'notBefore'>, now: number): string {
	return b.notBefore !== undefined && b.notBefore > now
		? `due in ${formatSpan(b.notBefore - now)}`
		: '';
}

/** `finished 3 h ago`, empty when fonderie gave no end. */
export function finishedText(b: Pick<Build, 'finishedAt'>, now: number): string {
	return b.finishedAt === undefined ? '' : `finished ${formatSpan(now - b.finishedAt)} ago`;
}

/** `took 9 min`, empty unless the build both started and finished. */
export function durationText(b: Pick<Build, 'startedAt' | 'finishedAt'>): string {
	return b.startedAt === undefined || b.finishedAt === undefined
		? ''
		: `took ${formatSpan(b.finishedAt - b.startedAt)}`;
}

/** `+2 merged` when the build stands for other requests too, else empty. */
export function mergedText(b: Pick<Build, 'mergedIds'>): string {
	return b.mergedIds.length === 0 ? '' : `+${b.mergedIds.length} merged`;
}

/** A failure's `step: error`, else its reason, else empty. */
export function failureText(b: Pick<Build, 'state' | 'reason' | 'result'>): string {
	if (b.state !== 'failed') return '';
	const step = b.result?.step ?? '';
	const error = b.result?.error ?? '';
	if (error !== '') return step === '' ? error : `${step}: ${error}`;
	return b.reason;
}

/** An idle queue's one line: `idle`, then its last completion. */
export function idleText(q: Queue, now: number): string {
	const last = q.finished[0];
	if (!last) return 'idle';
	return [`idle`, `last ${finishedLabel(last)}`, finishedText(last, now)]
		.filter((p) => p !== '')
		.join(TITLE_SEP);
}

/** `attempt 2` for a retried build, else empty. */
export function attemptText(b: Pick<Build, 'attempt'>): string {
	return b.attempt > 1 ? `attempt ${b.attempt}` : '';
}

/** What the Builds page says of its stream, and the colour it says it in. */
export interface StreamStatus {
	readonly text: string;
	readonly severity: Severity;
}

/** The server's answer while its stream from fonderie is down. */
const BAD_GATEWAY = 502;

export const STREAM_CONNECTED = 'connected';
export const FONDERIE_DOWN = 'fonderie down';

export function streamStatus(c: Connection): StreamStatus {
	switch (c.state) {
		case 'connecting':
			return { text: STATUS_CONNECTING, severity: 'quiet' };
		case 'live':
			return { text: STREAM_CONNECTED, severity: 'busy' };
		case 'reconnecting':
			return { text: STATUS_RECONNECTING, severity: 'attention' };
		case 'retrying': {
			const retry = `retrying in ${Math.ceil(c.retryInMs / SECOND_MS)}s`;
			const what =
				c.status === BAD_GATEWAY ? `${FONDERIE_DOWN}: ${c.error}` : `${ERROR_PREFIX}${c.error}`;
			return { text: [what, retry].join(TITLE_SEP), severity: 'failed' };
		}
	}
}
