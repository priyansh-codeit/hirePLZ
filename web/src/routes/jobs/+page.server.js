import { request } from '$lib/api';
export async function load({ fetch, url, parent }) {
  const filters = Object.fromEntries(
    ['q', 'country', 'city', 'mode', 'level', 'posted', 'sort', 'signal', 'page'].map((key) => [
      key,
      url.searchParams.get(key) ?? (key === 'country' ? 'India' : ''),
    ]),
  );
  const { user } = await parent();
  const [jobs, board] = await Promise.allSettled([
    request('/jobs?' + new URLSearchParams(filters), { fetcher: fetch }),
    user ? request('/applications', { fetcher: fetch }) : Promise.resolve({ data: [] }),
  ]);
  return {
    filters,
    jobs: jobs.status === 'fulfilled' ? jobs.value.data : [],
    meta: jobs.status === 'fulfilled' ? jobs.value.meta : { page: 1, total: 0, limit: 12 },
    error: jobs.status === 'rejected' ? jobs.reason.message : '',
    saved: board.status === 'fulfilled' ? board.value.data.map(({ jobId }) => jobId) : [],
  };
}
