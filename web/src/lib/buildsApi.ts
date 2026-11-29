// The builds relay of `vigie serve` (README, "Image builds"): fonderie's
// snapshot, its event stream and the cancel route.
import { API_BASE, ApiError, failure } from './api';
import { decodeBuildsSnapshot, type BuildsSnapshot } from './builds';

export const BUILDS_PATH = `${API_BASE}/builds`;
export const BUILDS_EVENTS_PATH = `${API_BASE}/builds/events`;

const CONFLICT = 409;

export function buildPath(id: string): string {
	return `${BUILDS_PATH}/${encodeURIComponent(id)}`;
}

/** fonderie refused the cancel (409): the build is finished. */
export class CancelRefusedError extends ApiError {
	override name = 'CancelRefusedError';
	/** The build's state fonderie gave, empty when it gave none. */
	readonly state: string;

	constructor(message: string, state: string) {
		super(CONFLICT, state === '' ? message : `${message} (${state})`);
		this.state = state;
	}
}

/** A 409's `error` and `state`, falling back to the status line. */
async function refusal(resp: Response): Promise<CancelRefusedError> {
	const fallback = `${resp.status} ${resp.statusText}`.trim();
	try {
		const body: unknown = await resp.json();
		if (typeof body === 'object' && body !== null) {
			const { error, state } = body as Record<string, unknown>;
			return new CancelRefusedError(
				typeof error === 'string' && error !== '' ? error : fallback,
				typeof state === 'string' ? state : ''
			);
		}
	} catch {
		// Not JSON: the status says enough.
	}
	return new CancelRefusedError(fallback, '');
}

export interface BuildsApi {
	snapshot(signal?: AbortSignal): Promise<BuildsSnapshot>;
	/** Asks fonderie to cancel build id; throws CancelRefusedError when it is finished. */
	cancel(id: string): Promise<void>;
}

export function createBuildsApi(fetcher: typeof fetch = (...args) => fetch(...args)): BuildsApi {
	return {
		async snapshot(signal) {
			const resp = await fetcher(BUILDS_PATH, { signal });
			if (!resp.ok) throw new ApiError(resp.status, await failure(resp));
			return decodeBuildsSnapshot(await resp.json());
		},
		async cancel(id) {
			const resp = await fetcher(buildPath(id), { method: 'DELETE' });
			if (resp.status === CONFLICT) throw await refusal(resp);
			if (!resp.ok) throw new ApiError(resp.status, await failure(resp));
		}
	};
}
