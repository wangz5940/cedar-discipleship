import { prepareInitialSession } from './authSession';
import { initialSiteConfig } from './siteConfig';

const params = new URLSearchParams(window.location.search);
if (!params.has('reader_source') && !params.has('preview')) {
  // Optional preparation must not prevent the normal app from restoring a session.
  try { void prepareInitialSession(); } catch { /* The main entry retries normally. */ }
  try { void initialSiteConfig(); } catch { /* Configuration falls back in the main entry. */ }
}
