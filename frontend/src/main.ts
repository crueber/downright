import './styles/tokens.css';
import './styles/editorial.css';
import { mount } from 'svelte';
import App from './App.svelte';

const target = document.getElementById('app');
if (!target) {
  throw new Error('Downright mount point #app not found');
}

mount(App, { target });
