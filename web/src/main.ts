import { mount } from 'svelte';
import './app.css';
import App from './App.svelte';
import { createApi } from './lib/api';
import { createBuildsApi } from './lib/buildsApi';

const target = document.getElementById('app');
if (!target) {
	throw new Error('index.html has no #app element');
}

export default mount(App, { target, props: { api: createApi(), buildsApi: createBuildsApi() } });
