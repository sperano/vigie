// The page's two tabs, one path each. The server answers index.html for any
// path (internal/server/frontend.go), so a reload of /builds lands here.

export const ROUTES = ['agents', 'builds'] as const;
export type Route = (typeof ROUTES)[number];

export const ROUTE_PATHS: Readonly<Record<Route, string>> = { agents: '/', builds: '/builds' };
export const ROUTE_LABELS: Readonly<Record<Route, string>> = { agents: 'Agents', builds: 'Builds' };

/** The tab of a path: /builds (with or without a trailing slash) is Builds, any other the board. */
export function routeOf(pathname: string): Route {
	return pathname.replace(/\/+$/, '') === ROUTE_PATHS.builds ? 'builds' : 'agents';
}

/** The browser's location, which the tests replace. */
export interface Router {
	/** The current path. */
	path(): string;
	/** Goes to path, adding a history entry. */
	push(path: string): void;
	/** Calls onchange when the user goes back or forward; returns a stop. */
	listen(onchange: () => void): () => void;
}

export const browserRouter: Router = {
	path: () => window.location.pathname,
	push: (path) => window.history.pushState(null, '', path),
	listen(onchange) {
		window.addEventListener('popstate', onchange);
		return () => window.removeEventListener('popstate', onchange);
	}
};
