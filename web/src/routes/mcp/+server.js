import { env } from '$env/dynamic/private';

export async function POST({ request, url, fetch }) {
  const body = await request.arrayBuffer();
  if (body.byteLength > 256 * 1024) return new Response(null, { status: 413 });
  const headers = new Headers({ 'content-type': 'application/json', host: url.host });
  for (const name of ['origin', 'sec-fetch-site', 'mcp-protocol-version']) {
    const value = request.headers.get(name);
    if (value) headers.set(name, value);
  }
  try {
    return await fetch(new URL('/mcp', env.API_INTERNAL_URL || 'http://127.0.0.1:8080'), {
      method: 'POST', body, headers, signal: AbortSignal.timeout(50000)
    });
  } catch {
    return new Response(null, { status: 502 });
  }
}
