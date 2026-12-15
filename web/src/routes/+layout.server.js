export async function load({ cookies, fetch }) {
  if (!cookies.get('hireplz_session')) return { user: null };
  try {
    const response = await fetch('/api/v1/auth/me');
    return { user: response.ok ? (await response.json()).data : null };
  } catch {
    return { user: null };
  }
}
