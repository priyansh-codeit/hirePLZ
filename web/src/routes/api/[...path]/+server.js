import { backendURL } from '$lib/server/backend.js';
import { error } from '@sveltejs/kit';

async function forward({ request, params, url, getClientAddress }) {
  const segments = params.path.split('/');
  if (segments.some((segment) => !/^[\w-]+$/.test(segment))) error(404, 'Unknown endpoint');
  const target = backendURL(url);
  const headers = new Headers();
  for (const name of ['content-type', 'cookie', 'origin', 'sec-fetch-site']) {
    const value = request.headers.get(name);
    if (value) headers.set(name, value);
  }
  headers.set('host', url.host);
  headers.set('x-hireplz-client', getClientAddress());
  const method = request.method;
  const body = method === 'GET' || method === 'HEAD' ? undefined : await request.arrayBuffer();
  if (body?.byteLength > 256 * 1024) error(413, 'Request is too large');
  try {
    const upstream = await fetch(target, { method, headers, body, redirect: 'manual', signal: AbortSignal.timeout(50000) });
    const responseHeaders = new Headers();
    for (const name of ['content-type', 'cache-control', 'x-content-type-options']) {
      const value = upstream.headers.get(name);
      if (value) responseHeaders.set(name, value);
    }
    for (const cookie of upstream.headers.getSetCookie()) responseHeaders.append('set-cookie', cookie);
    return new Response(upstream.body, { status: upstream.status, headers: responseHeaders });
  } catch {
    return Response.json({ error: 'The API is temporarily unavailable.' }, { status: 502 });
  }
}

export const GET = forward;
export const POST = forward;
export const PUT = forward;
export const DELETE = forward;
