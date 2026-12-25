<script setup>
import { ref, watch } from 'vue';
import { storeToRefs } from 'pinia';
import { Columns2, Layers3, LockKeyhole, Save } from '@lucide/vue';
import { useAppStateStore } from '../stores/appState';
import {
  changeOwnPassword,
  savePersonalSettings,
  toast as showToast,
} from '../legacy-app';
import { normalizeMobileViewMode } from '../runtime/personalSettings';
import {
  APPEARANCE_MODES,
  TRANSPARENCY_PRESETS,
  appearanceMode,
  glassTransparency,
  setAppearanceMode,
  setGlassTransparency,
} from '../runtime/ios27Theme';

import LearningConfigSection from './ui/LearningConfigSection.vue';
import PersonalDailyBooks from './PersonalDailyBooks.vue';

const app = useAppStateStore();
const { user, currentGroupID } = storeToRefs(app);
const activeTab = ref('basic');
const memberName = ref('');
const mobileViewMode = ref('masonry');
const saving = ref(false);
const currentPassword = ref('');
const newPassword = ref('');
const confirmPassword = ref('');
const changingPassword = ref(false);
const reducedTransparencyActive = typeof window !== 'undefined'
  && typeof window.matchMedia === 'function'
  && window.matchMedia('(prefers-reduced-transparency: reduce)').matches;

watch([user, currentGroupID], () => {
  memberName.value = user.value?.member_name || user.value?.display_name || '';
  mobileViewMode.value = normalizeMobileViewMode(user.value?.mobile_view_mode);
}, { immediate: true });

async function submit() {
  if (saving.value) return;
  saving.value = true;
  try {
    const settings = await savePersonalSettings(memberName.value, mobileViewMode.value);
    if (!settings) return;
    memberName.value = settings.member_name;
    mobileViewMode.value = normalizeMobileViewMode(settings.mobile_view_mode);
    showToast('个人设置已保存');
  } catch (error) {
    const messages = {
      member_name_required: '名称不能为空',
      member_name_too_long: '名称最多 128 个字符',
      invalid_mobile_view_mode: '移动端卡片显示设置无效',
      forbidden: '你不是当前小组成员',
    };
    showToast(messages[error.message] || error.message);
  } finally {
    saving.value = false;
  }
}

async function changePassword() {
  if (changingPassword.value) return;
  if (!currentPassword.value) {
    showToast('请输入当前密码');
    return;
  }
  if (newPassword.value.length < 8) {
    showToast('新密码至少需要 8 位');
    return;
  }
  if (newPassword.value !== confirmPassword.value) {
    showToast('两次输入的新密码不一致');
    return;
  }
  changingPassword.value = true;
  try {
    await changeOwnPassword(currentPassword.value, newPassword.value);
    currentPassword.value = '';
    newPassword.value = '';
    confirmPassword.value = '';
    showToast('密码已修改，请使用新密码重新登录');
  } catch (error) {
    const messages = {
      invalid_password: '当前密码不正确',
      password_too_short: '新密码至少需要 8 位',
      password_save_failed: '密码保存失败，请稍后重试',
    };
    showToast(messages[error.message] || error.message);
  } finally {
    changingPassword.value = false;
  }
}
</script>

<template>
  <section class="personal-settings settings-surface">
    <div class="toolbar admin-tabs" role="tablist" aria-label="个人设置分栏">
      <button id="personal-basic-tab" role="tab" :aria-selected="activeTab === 'basic'" aria-controls="personal-basic-panel" :class="activeTab === 'basic' ? 'primary' : 'quiet'" @click="activeTab = 'basic'">基本设置</button>
      <button id="personal-learning-tab" role="tab" :aria-selected="activeTab === 'learning'" aria-controls="personal-learning-panel" :class="activeTab === 'learning' ? 'primary' : 'quiet'" @click="activeTab = 'learning'">个人学习管理</button>
    </div>
    <form v-show="activeTab === 'basic'" id="personal-basic-panel" role="tabpanel" aria-labelledby="personal-basic-tab" class="personal-settings__form" @submit.prevent="submit">
      <LearningConfigSection title="名称设置" :storage-key="`personal-settings:${user?.id}:${currentGroupID}:name`" default-open>
        <div class="personal-settings__fields">
          <label>
            <span class="admin-field-label">本组名称</span>
            <input v-model.trim="memberName" maxlength="128" autocomplete="name" required />
          </label>
          <label>
            <span class="admin-field-label">登录账号</span>
            <input :value="user?.username || ''" disabled />
          </label>
        </div>
      </LearningConfigSection>

      <LearningConfigSection title="移动端卡片显示" :storage-key="`personal-settings:${user?.id}:${currentGroupID}:layout`" default-open>
        <div class="personal-settings__layout-options" role="radiogroup" aria-label="移动端卡片显示方式">
          <button
            type="button"
            :class="{ active: mobileViewMode === 'masonry' }"
            role="radio"
            :aria-checked="mobileViewMode === 'masonry'"
            @click="mobileViewMode = 'masonry'"
          >
            <Columns2 :size="22" />
            <span>瀑布流</span>
          </button>
          <button
            type="button"
            :class="{ active: mobileViewMode === 'stacked' }"
            role="radio"
            :aria-checked="mobileViewMode === 'stacked'"
            @click="mobileViewMode = 'stacked'"
          >
            <Layers3 :size="22" />
            <span>垂直堆叠卡片轮播</span>
          </button>
        </div>
      </LearningConfigSection>

      <LearningConfigSection title="界面外观与流体玻璃" :storage-key="`personal-settings:${user?.id}:${currentGroupID}:ios27-glass`" default-open>
        <div class="ios27-personal-glass">
          <div class="ios27-personal-glass__row">
            <span class="admin-field-label">外观主题</span>
            <div class="ios27-segmented" role="radiogroup" aria-label="外观主题">
              <button
                v-for="mode in APPEARANCE_MODES"
                :key="mode.id"
                type="button"
                role="radio"
                :aria-checked="appearanceMode === mode.id"
                class="ios27-segmented__btn"
                :class="{ 'is-active': appearanceMode === mode.id }"
                @click="setAppearanceMode(mode.id)"
              >
                {{ mode.label }}
              </button>
            </div>
          </div>

          <div class="ios27-personal-glass__row">
            <div class="ios27-personal-glass__head">
              <span class="admin-field-label">Liquid Glass 透明度</span>
              <span class="pill">{{ Math.round(glassTransparency * 100) }}%</span>
            </div>
            <p v-if="reducedTransparencyActive" class="ios27-personal-glass__a11y-note">
              系统已开启「降低透明度」，界面已优先使用高对比不透明表面。
            </p>
            <input
              :value="glassTransparency"
              class="ios27-transparency-slider"
              type="range"
              min="0"
              max="1"
              step="0.05"
              aria-label="Liquid Glass 透明度"
              @input="setGlassTransparency($event.target.value)"
            />
            <div class="ios27-preset-row">
              <button
                v-for="preset in TRANSPARENCY_PRESETS"
                :key="preset.id"
                type="button"
                class="ios27-preset-chip"
                :class="{ 'is-active': Math.abs(glassTransparency - preset.value) < 0.03 }"
                @click="setGlassTransparency(preset.value)"
              >
                {{ preset.label }}
              </button>
            </div>
          </div>
        </div>
      </LearningConfigSection>

      <LearningConfigSection title="修改密码" :storage-key="`personal-settings:${user?.id}:${currentGroupID}:password`" default-open>
        <div class="personal-settings__password-fields" @keydown.enter.stop.prevent="changePassword">
          <label>
            <span class="admin-field-label">当前密码</span>
            <input v-model="currentPassword" type="password" autocomplete="current-password" />
          </label>
          <label>
            <span class="admin-field-label">新密码</span>
            <input v-model="newPassword" type="password" autocomplete="new-password" minlength="8" />
          </label>
          <label>
            <span class="admin-field-label">确认新密码</span>
            <input v-model="confirmPassword" type="password" autocomplete="new-password" minlength="8" />
          </label>
        </div>
        <button class="secondary personal-settings__password-save" type="button" :disabled="changingPassword" @click="changePassword">
          <LockKeyhole :size="17" />
          {{ changingPassword ? '修改中' : '修改密码' }}
        </button>
      </LearningConfigSection>

      <button class="primary personal-settings__save" type="submit" :disabled="saving">
        <Save :size="17" />
        {{ saving ? '保存中' : '保存设置' }}
      </button>
    </form>
    <div v-show="activeTab === 'learning'" id="personal-learning-panel" role="tabpanel" aria-labelledby="personal-learning-tab"><PersonalDailyBooks /></div>
  </section>
</template>

<style scoped>
.personal-settings { display: grid; gap: 16px; width: min(760px, 100%); margin: 0 auto; }
.personal-settings__form { display: grid; gap: 16px; }
.personal-settings__fields,
.personal-settings__password-fields { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px; }
.personal-settings__fields label,
.personal-settings__password-fields label { display: grid; gap: 8px; min-width: 0; }
.personal-settings__layout-options { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }
.personal-settings__layout-options button {
  display: grid;
  min-height: 92px;
  place-content: center;
  gap: 8px;
  border: 1px solid var(--cd-border);
  background: var(--cd-surface);
  box-shadow: none;
  color: var(--cd-text);
}
.personal-settings__layout-options button.active {
  border-color: var(--cd-primary);
  background: var(--cd-primary-soft);
  color: var(--cd-primary);
}
.personal-settings__password-save { display: flex; margin: 18px 0 0 auto; align-items: center; gap: 7px; min-width: 132px; }
.personal-settings__save { display: inline-flex; justify-self: end; align-items: center; gap: 7px; min-width: 132px; }
@media (max-width: 600px) {
  .personal-settings__fields,
  .personal-settings__password-fields,
  .personal-settings__layout-options { grid-template-columns: 1fr; }
  .personal-settings__layout-options button { min-height: 72px; grid-template-columns: auto auto; align-items: center; }
  .personal-settings__password-save,
  .personal-settings__save { width: 100%; justify-content: center; min-height: 48px; }
}
</style>
