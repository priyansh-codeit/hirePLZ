import { env } from '$env/dynamic/private';

export function backendURL(url) {
  if (env.VERCEL === '1' && !env.API_INTERNAL_URL) {
    const target = new URL('/__hireplz_api', url.origin);
    target.search = url.search;
    target.searchParams.set('_hireplz_path', url.pathname);
    return target;
  }
  const target = new URL(env.API_INTERNAL_URL || 'http://127.0.0.1:8080');
  target.pathname = url.pathname;
  target.search = url.search;
  return target;
}
