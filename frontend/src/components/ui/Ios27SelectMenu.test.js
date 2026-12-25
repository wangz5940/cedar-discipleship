import { createSSRApp } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { describe, expect, it } from 'vitest';
import Ios27SelectMenu from './Ios27SelectMenu.vue';

describe('Ios27SelectMenu', () => {
  it('renders cleanly during SSR without browser globals', async () => {
    const context = {};
    const html = await renderToString(createSSRApp(Ios27SelectMenu), context);
    expect(html).toBeDefined();
  });
});
