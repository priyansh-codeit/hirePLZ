import { redirect } from '@sveltejs/kit';
import { request } from '$lib/api';

export async function load({ fetch, url, parent }) {
  const { user } = await parent();
  const tab = ['board', 'searches', 'cv', 'inbox', 'assistant', 'market'].includes(
    url.searchParams.get('tab'),
  )
    ? url.searchParams.get('tab')
    : 'board';
  if (!user && tab !== 'market')
    redirect(303, '/signin?next=' + encodeURIComponent(url.pathname + url.search));
  const paths = {
    board: ['/applications'],
    searches: ['/searches'],
    cv: ['/profile'],
    inbox: ['/inbox', '/applications'],
    assistant: ['/applications'],
    market: ['/market', '/market?demo=1'],
  };
  const entries = await Promise.allSettled(paths[tab].map((path) => request(path, { fetcher: fetch })));
  return {
    tab,
    entries: entries.map((entry) => (entry.status === 'fulfilled' ? entry.value.data : null)),
    error: entries.find((entry) => entry.status === 'rejected')?.reason?.message || '',
  };
}
