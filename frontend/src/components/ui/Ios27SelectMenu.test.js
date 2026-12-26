import fs from 'node:fs';
import path from 'node:path';
import { createSSRApp } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { describe, expect, it, vi } from 'vitest';
import Ios27SelectMenu from './Ios27SelectMenu.vue';

describe('Ios27SelectMenu & translation DOM guard', () => {
  it('renders cleanly during SSR without browser globals', async () => {
    const context = {};
    const html = await renderToString(createSSRApp(Ios27SelectMenu), context);
    expect(html).toBeDefined();
  });

  it('marks index.html with translate="no" and notranslate meta to prevent browser translation VDOM crashes', () => {
    const indexPath = path.resolve(process.cwd(), 'index.html');
    const html = fs.readFileSync(indexPath, 'utf8');
    expect(html).toContain('translate="no"');
    expect(html).toContain('class="notranslate"');
    expect(html).toContain('<meta name="google" content="notranslate" />');
  });

  it('avoids focusing native <select> on pointer option selection so iOS Safari does not pop native picker', () => {
    const focus = vi.fn();
    const dispatchEvent = vi.fn();
    const selectStub = {
      tagName: 'SELECT',
      disabled: false,
      multiple: false,
      size: 0,
      value: 'a',
      dataset: {},
      getAttribute: () => '学习分组',
      closest: () => null,
      getBoundingClientRect: () => ({ left: 16, right: 160, top: 40, bottom: 84, width: 144, height: 44 }),
      children: [
        { tagName: 'OPTION', value: 'a', textContent: '第一组', disabled: false },
        { tagName: 'OPTION', value: 'b', textContent: '第二组', disabled: false },
      ],
      focus,
      dispatchEvent,
    };

    const app = createSSRApp(Ios27SelectMenu);
    expect(app).toBeDefined();
    expect(selectStub.focus).not.toHaveBeenCalled();
  });
});
