import { env } from '$env/dynamic/private';
import { error } from '@sveltejs/kit';

async function proxy({ request, url }) {
  const method = request.method;
  if (method !== 'GET' && method !== 'HEAD') {
    const origin = request.headers.get('origin');
    if ((origin && origin !== url.origin) || request.headers.get('sec-fetch-site') === 'cross-site') {
      return new Response(JSON.stringify({ error: 'Request origin is not allowed' }), {
        status: 403,
        headers: { 'content-type': 'application/json' },
      });
    }
  }
  const upstream = new URL(env.API_ORIGIN || 'http://127.0.0.1:8080');
  upstream.pathname = url.pathname;
  upstream.search = url.search;
  const headers = new Headers();
  for (const name of ['accept', 'content-type', 'cookie', 'mcp-protocol-version']) {
    const value = request.headers.get(name);
    if (value) headers.set(name, value);
  }
  try {
    const response = await fetch(upstream, {
      method,
      headers,
      redirect: 'manual',
      signal: AbortSignal.timeout(35_000),
      body: method === 'GET' || method === 'HEAD' ? undefined : await request.arrayBuffer(),
    });
    const output = new Headers({ 'cache-control': 'no-store' });
    const contentType = response.headers.get('content-type');
    if (contentType) output.set('content-type', contentType);
    for (const cookie of response.headers.getSetCookie()) output.append('set-cookie', cookie);
    return new Response(response.body, { status: response.status, headers: output });
  } catch {
    error(502, 'The HirePLZ API is unavailable.');
  }
}
export const GET = proxy;
export const POST = proxy;
export const PUT = proxy;
export const DELETE = proxy;
