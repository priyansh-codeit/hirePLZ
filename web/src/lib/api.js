export async function request(path, { method = 'GET', body, fetcher = fetch } = {}) {
  const response = await fetcher('/api/v1' + path, {
    method,
    ...(body === undefined
      ? {}
      : { body: JSON.stringify(body), headers: { 'Content-Type': 'application/json' } }),
  });
  if (response.status === 204) return {};
  const result = await response.json().catch(() => ({}));
  if (!response.ok) {
    const error = new Error(result.error || 'The service is temporarily unavailable.');
    error.status = response.status;
    throw error;
  }
  return result;
}

export function searchURL(filters) {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(filters)) {
    if (value || key === 'country') params.set(key, value);
  }
  return '/jobs?' + params.toString();
}

export function initials(name) {
  return name
    .trim()
    .split(/\s+/)
    .slice(0, 2)
    .map((word) => word[0]?.toUpperCase())
    .join('');
}

export function age(timestamp) {
  const hours = Math.max(0, Math.floor((Date.now() / 1000 - timestamp) / 3600));
  if (hours < 1) return 'Just posted';
  if (hours < 24) return hours + 'h ago';
  const days = Math.floor(hours / 24);
  if (days < 30) return days + 'd ago';
  return new Intl.DateTimeFormat('en-IN', {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    timeZone: 'UTC',
  }).format(new Date(timestamp * 1000));
}

export const stageLabels = {
  saved: 'Saved',
  applied: 'Applied',
  interview: 'Interview',
  offer: 'Offer',
  closed: 'Closed',
};
