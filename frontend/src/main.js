import { createApp } from 'vue';
import { createPinia } from 'pinia';
import App from './App.vue';
import { installPwaSupport } from './runtime/pwaInstall';
import { installVersionRefresh } from './runtime/appVersion';
import { installIos27Theme } from './runtime/ios27Theme';
import { installPagePinchGuard } from '../public/page-pinch-guard.js';
import {
  installAutomaticFeedbackReporting,
  reportAutomaticFeedback,
} from './runtime/errorFeedback';
import '@ios27_design_system/tokens/css';
import '@ios27_design_system/tokens/css/materials';
import '@ios27_design_system/tokens/css/typography';
import '@ios27_design_system/tokens/css/spacing';
import '@ios27_design_system/tokens/css/animations';
import './styles.css';
import './styles/tokens.css';
import './styles/base.css';
import './styles/layout.css';
import './styles/composition.css';
import './study.css';
import './styles/cedar-room.css';
import './styles/ios27-liquid-glass.css';

installVersionRefresh();
installPwaSupport();
installIos27Theme();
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

if (typeof window !== 'undefined') {
  window.__pinia__ = pinia;
}
