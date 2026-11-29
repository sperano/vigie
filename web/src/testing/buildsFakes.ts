// Fakes of the builds relay and of the browser's location, driven by the tests.
import type { BuildsSnapshot } from '../lib/builds';
import type { BuildsApi } from '../lib/buildsApi';
import type { Router } from '../lib/route';
import { deferred, type Deferred } from './fakes';

/** A BuildsApi whose answers the test queues; every call is recorded. */
export class FakeBuildsApi implements BuildsApi {
	readonly snapshots: Deferred<BuildsSnapshot>[] = [];
	readonly calls: string[] = [];
	cancelAnswer: () => Promise<void> = () => Promise.resolve();

	snapshot(): Promise<BuildsSnapshot> {
		this.calls.push('snapshot');
		const d = deferred<BuildsSnapshot>();
		this.snapshots.push(d);
		return d.promise;
	}

	cancel(id: string): Promise<void> {
		this.calls.push(`cancel ${id}`);
		return this.cancelAnswer();
	}

	/** Answers the oldest snapshot call still waiting. */
	answer(s: BuildsSnapshot): void {
		const d = this.snapshots.shift();
		if (!d) throw new Error('no builds snapshot call waiting');
		d.resolve(s);
	}

	fail(err: unknown): void {
		const d = this.snapshots.shift();
		if (!d) throw new Error('no builds snapshot call waiting');
		d.reject(err);
	}
}

/** A location the test sets; push records each path. */
export class FakeRouter implements Router {
	current: string;
	readonly pushed: string[] = [];
	private listeners: (() => void)[] = [];

	constructor(path = '/') {
		this.current = path;
	}

	path(): string {
		return this.current;
	}

	push(path: string): void {
		this.pushed.push(path);
		this.current = path;
	}

	listen(onchange: () => void): () => void {
		this.listeners.push(onchange);
		return () => {
			this.listeners = this.listeners.filter((l) => l !== onchange);
		};
	}

	/** The user went back or forward to path. */
	go(path: string): void {
		this.current = path;
		for (const l of this.listeners) l();
	}
}
