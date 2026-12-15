import { backendURL } from '$lib/server/backend.js';

export async function GET({ url }) {
  try {
    const response = await fetch(backendURL(url), { signal: AbortSignal.timeout(2000) });
    if (response.ok) return new Response('ok\n');
  } catch {
    // Keep returning 503 while the API is restarting or unavailable.
  }
  return new Response('unavailable\n', { status: 503 });
}
