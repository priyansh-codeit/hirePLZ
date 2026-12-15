import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const apiOrigin = 'http://127.0.0.1:8080';
const webEnv = { ...process.env, API_ORIGIN: apiOrigin };
if (webEnv.RENDER_EXTERNAL_URL && !webEnv.ORIGIN) {
  webEnv.ORIGIN = new URL(webEnv.RENDER_EXTERNAL_URL).origin;
}

const children = [];
let stopping = false;

function stop(code) {
  if (stopping) return;
  stopping = true;
  for (const child of children) child.kill('SIGTERM');
  const forceExit = setTimeout(() => process.exit(code), 5000);
  forceExit.unref();
  process.exitCode = code;
}

function start(command, args, env) {
  const child = spawn(command, args, { env, stdio: 'inherit' });
  children.push(child);
  child.on('error', (error) => {
    console.error(error.message);
    stop(1);
  });
  child.on('exit', (code, signal) => {
    if (stopping) return;
    console.error(`${command} stopped (${signal ?? code})`);
    stop(code || 1);
  });
}

for (const signal of ['SIGINT', 'SIGTERM']) {
  process.on(signal, () => stop(0));
}

start(process.env.API_BINARY || '/usr/local/bin/hireplz-api', [], {
  ...process.env,
  API_ADDR: '127.0.0.1:8080',
  COOKIE_SECURE: process.env.COOKIE_SECURE ?? String(webEnv.ORIGIN?.startsWith('https://') === true),
});

for (let attempt = 0; attempt < 50 && !stopping; attempt++) {
  try {
    const response = await fetch(apiOrigin + '/health', { signal: AbortSignal.timeout(750) });
    if (response.ok && !stopping) {
      start(process.execPath, [fileURLToPath(new URL('../web/build/index.js', import.meta.url))], webEnv);
      break;
    }
  } catch {
    // The API may still be initializing its database.
  }
  if (attempt === 49) {
    console.error('The HirePLZ API did not become ready.');
    stop(1);
  } else {
    await delay(300);
  }
}
