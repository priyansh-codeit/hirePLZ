import { error } from '@sveltejs/kit';
import { request } from '$lib/api';
export async function load({ params, fetch, parent }) {
  const { user } = await parent();
  let job;
  try {
    job = (await request('/jobs/' + encodeURIComponent(params.id), { fetcher: fetch })).data;
  } catch (err) {
    error(err.status === 404 ? 404 : 502, err.message);
  }
  let application = null;
  if (user) {
    try {
      const board = await request('/applications', { fetcher: fetch });
      application = board.data.find((item) => item.jobId === job.id) || null;
    } catch {}
  }
  return { job, application };
}
