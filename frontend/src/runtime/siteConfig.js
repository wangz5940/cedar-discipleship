let pending = null;

export function initialSiteConfig() {
  if (!pending) {
    pending = fetch('/config.json', { cache: 'no-store' }).then(response => {
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      return response.json();
    }).catch(() => ({}));
  }
  return pending;
}
