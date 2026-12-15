import node from '@sveltejs/adapter-node';
import vercel from '@sveltejs/adapter-vercel';

const adapter = process.env.HIREPLZ_VERCEL_BUILD === '1' ? vercel() : node();

export default { kit: { adapter } };
