import { defineConfig, loadEnv } from 'vite';
import vue from '@vitejs/plugin-vue';

const buildVersion = process.env.APP_BUILD_VERSION || Date.now().toString(36);

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '');
  const target = process.env.AGP_DEV_API_TARGET || env.AGP_DEV_API_TARGET || 'http://127.0.0.1:8080';

  return {
    define: {
      __APP_BUILD_VERSION__: JSON.stringify(buildVersion),
    },
    plugins: [
      vue(),
      {
        name: 'app-version-manifest',
        transformIndexHtml: {
          order: 'post',
          handler(_html, context) {
            const entry = context.bundle && Object.values(context.bundle)
              .find(file => file.type === 'chunk' && file.isEntry && file.name === 'entrySession');
            if (context.bundle && !entry) throw new Error('Missing initial session entry');
            return [{
              tag: 'script',
              attrs: { type: 'module', async: true, src: entry ? `/${entry.fileName}` : '/src/runtime/entrySession.js' },
              injectTo: 'head',
            }];
          },
        },
        generateBundle() {
          this.emitFile({
            type: 'asset',
            fileName: 'version.json',
            source: `${JSON.stringify({ version: buildVersion })}\n`,
          });
        },
      },
    ],
    build: {
      rollupOptions: {
        input: { index: 'index.html', entrySession: 'src/runtime/entrySession.js' },
      },
    },
    optimizeDeps: {
      entries: ['index.html', 'ui-review.html'],
    },
    server: {
      host: '0.0.0.0',
      port: 5173,
      proxy: {
        '/api': {
          target,
          changeOrigin: true,
          secure: false,
        },
      },
    },
    test: {
      fileParallelism: false,
    },
  };
});
