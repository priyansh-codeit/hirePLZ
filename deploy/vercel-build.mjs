import { execFileSync } from 'node:child_process';
import { mkdir, readFile, rename, rm, writeFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../', import.meta.url));
const require = createRequire(new URL('../.vercel-tools/package.json', import.meta.url));
const { createGo } = require('@vercel/go/dist/toolchain');
const { getProvidedRuntime } = require('@vercel/build-utils');

execFileSync('npm', ['--prefix', 'web', 'run', 'build'], {
  cwd: root,
  env: { ...process.env, HIREPLZ_VERCEL_BUILD: '1' },
  stdio: 'inherit',
});

const output = resolve(root, '.vercel/output');
await rm(output, { recursive: true, force: true });
await mkdir(resolve(root, '.vercel'), { recursive: true });
await rename(resolve(root, 'web/.vercel/output'), output);

const functionDir = resolve(output, 'functions/hireplz-api.func');
await mkdir(functionDir, { recursive: true });
const go = await createGo({
  modulePath: root,
  workPath: root,
  opts: {
    cwd: root,
    env: { ...process.env, GOOS: 'linux', GOARCH: 'amd64', CGO_ENABLED: '0' },
  },
});
await go.build('./cmd/vercel', resolve(functionDir, 'bootstrap'), { release: true });
await writeFile(resolve(functionDir, '.vc-config.json'), JSON.stringify({
  runtime: await getProvidedRuntime(),
  handler: 'bootstrap',
  runtimeLanguage: 'go',
  maxDuration: 30,
}, null, 2));

const configPath = resolve(output, 'config.json');
const config = JSON.parse(await readFile(configPath, 'utf8'));
config.routes.unshift({ src: '^/__hireplz_api$', dest: '/hireplz-api' });
await writeFile(configPath, JSON.stringify(config, null, 2));
