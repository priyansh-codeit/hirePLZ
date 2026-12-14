export const stages = ['Saved', 'Applied', 'Interview', 'Offer', 'Closed'];
export const levels = ['Entry level', 'Mid level', 'Senior', 'Internship'];
export const modes = ['Remote', 'Hybrid', 'On-site'];
export const types = ['Full-time', 'Part-time', 'Contract', 'Internship'];
export const locations = ['Bengaluru', 'Hyderabad', 'Mumbai', 'Pune', 'Chennai', 'NCR'];
export const emptyCV = { name: '', contact: '', headline: '', summary: '', skills: '', experience: '', education: '' };
export const companyColors = [
  ['#e9edff', '#334bd9'], ['#ffeadf', '#b24924'], ['#e6f7ed', '#186849'],
  ['#f0e9fb', '#67469a'], ['#fbefcd', '#715310'], ['#e5f4fc', '#1e5b7b']
];
export function logoStyle(company) {
  const index = Array.from(company).reduce((sum, part) => sum + part.charCodeAt(0), 0) % companyColors.length;
  return `background:${companyColors[index][0]};color:${companyColors[index][1]}`;
}
export function age(date) {
  const hours = Math.max(0, Math.floor((Date.now() - Date.parse(date)) / 3600000));
  if (hours === 0) return 'Just posted';
  if (hours < 24) return `${hours}h ago`;
  return `${Math.floor(hours / 24)}d ago`;
}
export function uid() {
  const bytes = crypto.getRandomValues(new Uint8Array(12));
  return Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('');
}
export async function api(path, options = {}) {
  const response = await fetch('/api/v1' + path, {
    ...options,
    headers: { ...(options.body ? { 'Content-Type': 'application/json' } : {}), ...options.headers }
  });
  const result = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(result.error || 'Unable to reach the service. Try again.');
  return result;
}
