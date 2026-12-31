import { mount } from 'svelte';
import App from './App.svelte';
import { hasWebGL, mobile } from './capabilities';
import './style.css';

const target = document.getElementById('app')!;
target.replaceChildren();
const missing: string[] = [];
if (!window.WebSocket || !('binaryType' in WebSocket.prototype)) missing.push('binary WebSockets');
if (!window.PointerEvent) missing.push('Pointer Events');
if (mobile && !navigator.maxTouchPoints) missing.push('touch input');
if (!hasWebGL()) missing.push('WebGL 2');
try {
  sessionStorage.setItem('achtung:test', '1');
  sessionStorage.removeItem('achtung:test');
} catch { missing.push('sessionStorage'); }

if (missing.length) {
  target.textContent = `This browser needs ${missing.join(', ')} to play Achtung, der Klon!`;
} else if (location.pathname === '/benchmark') {
  void import('./benchmark').then(({ run }) => run(target));
} else {
  mount(App, { target });
}
