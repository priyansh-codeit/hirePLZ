import { env } from '$env/dynamic/private';

export async function GET() {
  const base = env.API_ORIGIN || 'http://127.0.0.1:8080';
  try {
    const response = await fetch(new URL('/health', base), { signal: AbortSignal.timeout(2000) });
    if (response.ok) return new Response('ok\n');
  } catch {
    // Keep returning 503 while the API is restarting or unavailable.
  }
  return new Response('unavailable\n', { status: 503 });
}
