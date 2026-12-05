import * as esbuild from 'esbuild';

const modules = [
  // Core modules
  './web/static/core/api.js',
  './web/static/core/clipboard.ts',
  './web/static/core/events.js',
  './web/static/core/store.js',
  './web/static/core/router.js',
  // Lib modules
  'web/static/lib/crypto.ts',
  // UI modules
  'web/static/ui/confirm.ts',
  'web/static/ui/diff.ts',
  // Feature modules - sync (22.8-04: "changes.js" ya no se llama "sentenciador";
  // el nombre interno del modulo, endpoint y clases CSS no cambian)
  'web/static/features/sync/changes.js',
  'web/static/features/sync/conflict-modal.js',
  // Feature modules - users
  'web/static/features/users/profile.js',
  'web/static/features/users/contacts.js',
  'web/static/features/users/did_dialog.js',
  'web/static/features/users/invitations.js',
  // Feature modules - network
  'web/static/features/network/peers.js',
  'web/static/features/network/shares.js',
  'web/static/features/network/tunnel.js',
  'web/static/features/network/relay.js',
  'web/static/features/network/status.js',
  // Feature modules - projects
  'web/static/features/projects/list.js',
  'web/static/features/projects/detail.js',
  // Main app (legacy, will be refactored in Wave 5)
  'web/static/app.js',
];

const config = {
  entryPoints: modules,
  bundle: true,
  format: 'esm',
  target: 'es2022',
  outdir: 'web/static/dist',
  sourcemap: true,
  platform: 'browser',
  splitting: false,
  loader: {
    '.ts': 'ts',
    '.js': 'ts',
  },
  external: [],
  resolveExtensions: ['.ts', '.js', '.mjs', '.json'],
  treeShaking: false,
  minify: false,
};

await esbuild.build(config);