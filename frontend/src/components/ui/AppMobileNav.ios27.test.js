import { createSSRApp } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { describe, expect, it } from 'vitest';
import AppMobileNav from './AppMobileNav.vue';

describe('AppMobileNav iOS 27', () => {
  it('renders floating Liquid Glass TabBar without Array.prototype.at', async () => {
    const originalAt = Array.prototype.at;
    // Simulate iOS 15.0-15.3 Safari lacking Array.prototype.at
    Array.prototype.at = undefined;
    try {
      const html = await renderToString(
        createSSRApp(AppMobileNav, {
          tab: 'home',
          moreOpen: false,
          feedbackUnread: true,
          canAdmin: true,
          showGroups: true,
          entrySetting: true,
        })
      );
      expect(html).toContain('ios27-mobile-tabbar');
      expect(html).toContain('ios27-tabbar-lens');
      expect(html).toContain('aria-current="page"');
      expect(html).toContain('更多');
    } finally {
      Array.prototype.at = originalAt;
    }
  });
});
