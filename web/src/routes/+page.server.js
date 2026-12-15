import { request } from '$lib/api';
export async function load({ fetch }) {
  try {
    const { data, meta } = await request('/jobs?country=India&limit=4', { fetcher: fetch });
    return { jobs: data, total: meta.total, available: true };
  } catch {
    return { jobs: [], total: 0, available: false };
  }
}
