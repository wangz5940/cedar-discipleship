import { createApp } from 'vue';
import { createPinia } from 'pinia';
import App from './App.vue';
import { installPwaSupport } from './runtime/pwaInstall';
import { installVersionRefresh } from './runtime/appVersion';
import { installPagePinchGuard } from '../public/page-pinch-guard.js';
import {
  installAutomaticFeedbackReporting,
  reportAutomaticFeedback,
} from './runtime/errorFeedback';
import './styles.css';
import './styles/tokens.css';
import './styles/base.css';
import './styles/layout.css';
import './styles/composition.css';
import './study.css';
import './styles/cedar-room.css';

installVersionRefresh();
installPwaSupport();
installPagePinchGuard();
installAutomaticFeedbackReporting();

const app = createApp(App);
app.config.errorHandler = (error, _instance, info) => {
  void reportAutomaticFeedback(error, {
    actionContext: `vue_${String(info || 'component_error')}`,
  });
};
const pinia = createPinia();
app.use(pinia);
app.mount('#app');
// Font subsets keep loading normally without blocking the first usable page.
void import('./styles/fonts.css').catch(() => {});

if (typeof window !== 'undefined') {
  window.__pinia__ = pinia;
}
