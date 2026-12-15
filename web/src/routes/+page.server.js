export async function load({ fetch, url }) {
  const params = new URLSearchParams(url.searchParams);
  const selected = params.get('job');
  params.delete('job');
  params.set('limit', '12');
  const get = async (path) => {
    try {
      const response = await fetch(path);
      return response.ok ? await response.json() : null;
    } catch {
      return null;
    }
  };
  const [list, session, job] = await Promise.all([
    get('/api/v1/jobs?' + params),
    get('/api/v1/session'),
    selected ? get('/api/v1/jobs/' + encodeURIComponent(selected)) : null
  ]);
  let workspace = [];
  if (session?.data?.user) workspace = (await get('/api/v1/workspace'))?.data || [];
  return { list, session: session?.data, workspace, job: job?.data, params: Object.fromEntries(params) };
}
