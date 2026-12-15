import { backendURL } from '$lib/server/backend.js';

export async function POST({ request, url }) {
  const body = await request.arrayBuffer();
  if (body.byteLength > 256 * 1024) return new Response(null, { status: 413 });
  const headers = new Headers({ 'content-type': 'application/json', host: url.host });
  const cookie = request.headers.get('cookie');
  if (cookie) headers.set('cookie', cookie);
  for (const name of ['origin', 'sec-fetch-site', 'mcp-protocol-version']) {
    const value = request.headers.get(name);
    if (value) headers.set(name, value);
  }
  try {
    return await fetch(backendURL(url), {
      method: 'POST', body, headers, signal: AbortSignal.timeout(50000)
    });
  } catch {
    return new Response(null, { status: 502 });
  }
}
