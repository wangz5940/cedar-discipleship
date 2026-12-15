<script setup>
import { vDialogFocus } from '../ui/dialogFocus';
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { storeToRefs } from 'pinia';
import {
  Check,
  ChevronLeft,
  ChevronRight,
  GitBranch,
  History,
  Import,
  Pencil,
  RefreshCw,
  Search,
  Share2,
  Tags,
  Trash2,
  X,
} from '@lucide/vue';
import { api, loadAdminData, reloadApp, toast } from '../legacy-app';
import { confirmDialog, promptDialog } from '../ui/dialog';
import {
  buildDependencyRelations,
  buildDependencySvgLayout,
  filterImportHistory,
  filterSharedResources,
  importEventCategory,
  importEventDisplayTitle,
  importEventFileName,
  importEventSourceTitleDiff,
  importEventTypeLabel,
  importHistorySourceGroups,
} from '../runtime/resourceGovernance';
import {
  normalizeResourceCategory,
  resourceCategoriesForFiles,
  resourceCategoryLabel,
  resourceCategorySort,
} from '../runtime/resources';
import { useAppStateStore } from '../stores/appState';
import DateField from './ui/DateField.vue';
import MobileCardCollection from './ui/MobileCardCollection.vue';
import OvcmRootResources from './OvcmRootResources.vue';

const app = useAppStateStore();
const { currentGroupID, resources, learningConfig } = storeToRefs(app);
const contextKey = computed(() => `${app.user?.id || 0}:${currentGroupID.value || 0}`);
let contextRevision = 0;
let governanceRequest = 0;
let historyRequest = 0;
let graphRequest = 0;
const downloadSettingsBusy = ref(false);
async function setResourceDownloads(enabled) {
  const revision = contextRevision;
  downloadSettingsBusy.value = true;
  try {
    const result = await api('/admin/resource-download', { method: 'PUT', body: JSON.stringify({ enabled }) });
    if (revision !== contextRevision) return;
    await reloadApp();
    if (revision !== contextRevision) return;
    toast(result.enabled ? '本组资料允许下载' : '本组资料仅供在线学习');
  } catch (error) {
    if (revision === contextRevision) toast(error.message);
  } finally {
    if (revision === contextRevision) downloadSettingsBusy.value = false;
  }
}

const activeView = ref('owned');
const ownedCategoryFilter = ref('');
const loading = ref(false);
const refreshing = ref(false);
const groups = ref([]);
const sharedResources = ref([]);
const historyItems = ref([]);
const historyLoading = ref(false);
const historySearch = ref('');
const historyServerQuery = ref('');
const historySourceGroupFilter = ref('');
const historyEventFilter = ref('all');
const graph = ref({ nodes: [], edges: [], metrics: {} });
const ownerFilter = ref('');
const typeFilter = ref('');
const dateFilter = ref('');
const statusFilter = ref('all');
const strengthFilter = ref('all');
const depthFilter = ref(3);
const graphGroupFilter = ref('');
const graphSearch = ref('');
const graphDirectionFilter = ref('all');
const graphStatusFilter = ref('all');
const graphViewMode = ref('relations');
const shareDialog = ref(null);
const importDialog = ref(null);
const batchShareDialog = ref(null);
const batchDeleteDialog = ref(null);
const batchImportDialog = ref(null);
const categoryDialog = ref(null);
const selectedAssetIDs = ref([]);
const selectedSharedAssetIDs = ref([]);
const batchBusy = ref(false);
const batchProgress = ref('');
const renamingAssetID = ref(0);
const changingCategoryAssetID = ref(0);

const views = [
  { key: 'owned', label: '本组资源', icon: Share2 },
  { key: 'shared', label: '共享资源', icon: Import },
  { key: 'history', label: '导入历史', icon: History },
  { key: 'graph', label: '依赖图谱', icon: GitBranch },
];

const databaseResources = computed(() => resources.value.filter((item) => Number(item.id) > 0));
const ownedResources = computed(() => databaseResources.value.filter((item) => item.asset_kind !== 'imported'));
const importedResources = computed(() => databaseResources.value.filter((item) => item.asset_kind === 'imported'));
const ownedCategories = computed(() => [...new Set(databaseResources.value.map((item) => normalizeResourceCategory(item.category)).filter(Boolean))].sort(resourceCategorySort));
const visibleDatabaseResources = computed(() => ownedCategoryFilter.value
  ? databaseResources.value.filter((item) => normalizeResourceCategory(item.category) === ownedCategoryFilter.value)
  : databaseResources.value);
const selectedAssets = computed(() => databaseResources.value.filter((item) => selectedAssetIDs.value.includes(Number(item.id))));
const selectedOwnedAssets = computed(() => ownedResources.value.filter((item) => selectedAssetIDs.value.includes(Number(item.id))));
const selectedSharedResources = computed(() => sharedResources.value.filter((item) => selectedSharedAssetIDs.value.includes(Number(item.asset_id))));
const resourceTypes = computed(() => [...new Set(sharedResources.value
  .map((item) => normalizeResourceCategory(item.category))
  .filter(Boolean))].sort(resourceCategorySort));
const visibleSharedResources = computed(() => filterSharedResources(sharedResources.value, {
  ownerGroupID: ownerFilter.value,
  category: typeFilter.value,
  updatedFrom: dateFilter.value,
  status: statusFilter.value,
}));
const selectedVisibleSharedResources = computed(() => visibleSharedResources.value.filter((item) => selectedSharedAssetIDs.value.includes(Number(item.asset_id))));
const allAssetsSelected = computed(() => visibleDatabaseResources.value.length > 0 && visibleDatabaseResources.value.every((item) => selectedAssetIDs.value.includes(Number(item.id))));
const allSharedSelected = computed(() => visibleSharedResources.value.length > 0 && visibleSharedResources.value.every((item) => selectedSharedAssetIDs.value.includes(Number(item.asset_id))));
const batchShareDisabled = computed(() => selectedOwnedAssets.value.length === 0 || batchBusy.value);
const batchDeleteDisabled = computed(() => selectedAssets.value.length === 0 || batchBusy.value);
const batchImportDisabled = computed(() => selectedSharedResources.value.length === 0 || batchBusy.value);

const historySourceGroups = computed(() => importHistorySourceGroups(historyItems.value));
const visibleHistoryItems = computed(() => filterImportHistory(historyItems.value, {
  keyword: historySearch.value,
  sourceGroupID: historySourceGroupFilter.value,
  eventType: historyEventFilter.value,
}));
const hasHistoryFilters = computed(() => Boolean(
  historySearch.value.trim()
  || historyServerQuery.value
  || historySourceGroupFilter.value
  || historyEventFilter.value !== 'all',
));
const graphResourceTypes = computed(() => {
  const categories = [
    ...sharedResources.value.map((item) => normalizeResourceCategory(item.category)),
    ...databaseResources.value.map((item) => normalizeResourceCategory(item.category)),
    ...(graph.value.edges || []).map((edge) => normalizeResourceCategory(edge.category)),
  ].filter(Boolean);
  return [...new Set(categories)].sort(resourceCategorySort);
});
const dependencyRelations = computed(() => buildDependencyRelations(
  graph.value,
  Number(graphGroupFilter.value || currentGroupID.value || 0),
  {
    keyword: graphSearch.value,
    direction: graphDirectionFilter.value,
    status: graphStatusFilter.value,
  },
));
const hasGraphFilters = computed(() => Boolean(
  graphSearch.value.trim()
  || graphDirectionFilter.value !== 'all'
  || graphStatusFilter.value !== 'all'
  || typeFilter.value
  || strengthFilter.value !== 'all',
));
const graphSvgLayout = computed(() => buildDependencySvgLayout(dependencyRelations.value));

function formatDate(value) {
  if (!value) return '—';
  return new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value));
}

function formatSize(value) {
  const size = Number(value || 0);
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${(size / 1024 / 1024).toFixed(1)} MB`;
}

function categoryLabel(category) {
  return resourceCategoryLabel(category);
}

function assetRemovalErrorMessage(error) {
  return error?.message === 'asset_in_use'
    ? '资源正在用于学习任务，请先调整任务后再移除'
    : error?.message;
}

function statusText(status) {
  return {
    active: '有效',
    broken: '失效',
    revoked: '已撤销',
    removed: '已移除',
    unread: '未读',
    read: '已读',
    resolved: '已处理',
  }[status] || status || '未知';
}

async function loadGovernance() {
  if (!currentGroupID.value) return;
  const revision = contextRevision;
  const request = ++governanceRequest;
  const historyReq = ++historyRequest;
  loading.value = true;
  try {
    const [groupResult, sharedResult, historyResult] = await Promise.all([
      api('/admin/resource-groups'),
      api('/admin/shared-resources'),
      api('/admin/resource-import-history'),
    ]);
    if (revision !== contextRevision || request !== governanceRequest) return;
    groups.value = groupResult.study_groups || [];
    sharedResources.value = sharedResult.resources || [];
    if (historyReq === historyRequest) {
      historyItems.value = historyResult.events || [];
      historyServerQuery.value = '';
    }
    await loadGraph();
  } catch (error) {
    if (revision === contextRevision && request === governanceRequest) toast(error.message);
  } finally {
    if (revision === contextRevision && request === governanceRequest) loading.value = false;
  }
}

async function loadHistory(keyword = historySearch.value) {
  if (!currentGroupID.value) return;
  const revision = contextRevision;
  const request = ++historyRequest;
  const trimmed = String(keyword || '').trim();
  const query = new URLSearchParams();
  if (trimmed) query.set('q', trimmed);
  const path = query.toString()
    ? `/admin/resource-import-history?${query}`
    : '/admin/resource-import-history';
  historyLoading.value = true;
  try {
    const result = await api(path);
    if (revision !== contextRevision || request !== historyRequest) return;
    historyItems.value = result.events || [];
    historyServerQuery.value = trimmed;
  } catch (error) {
    if (revision === contextRevision && request === historyRequest) toast(error.message);
  } finally {
    if (revision === contextRevision && request === historyRequest) historyLoading.value = false;
  }
}

function clearHistorySearch() {
  historySearch.value = '';
  if (historyServerQuery.value) {
    void loadHistory('');
  }
}

function resetHistoryFilters() {
  historySearch.value = '';
  historySourceGroupFilter.value = '';
  historyEventFilter.value = 'all';
  if (historyServerQuery.value) {
    void loadHistory('');
  }
}

function resetGraphFilters() {
  graphSearch.value = '';
  graphDirectionFilter.value = 'all';
  graphStatusFilter.value = 'all';
  const needsReload = Boolean(typeFilter.value || strengthFilter.value !== 'all');
  typeFilter.value = '';
  strengthFilter.value = 'all';
  if (needsReload) {
    void loadGraph();
  }
}

async function refreshResources() {
  const revision = contextRevision;
  if (refreshing.value || loading.value) return;
  refreshing.value = true;
  try {
    // Keep the Pinia resource snapshot, admin library and governance views in sync.
    await Promise.all([
      reloadApp(),
      loadAdminData(true),
    ]);
    if (revision !== contextRevision) return;
    await loadGovernance();
    if (revision !== contextRevision) return;
    toast('资源已刷新');
  } catch (error) {
    if (revision !== contextRevision) return;
    toast(error.message);
  } finally {
    if (revision === contextRevision) {
      refreshing.value = false;
    }
  }
}

function setAssetSelected(assetID, checked) {
  const id = Number(assetID);
  const next = new Set(selectedAssetIDs.value);
  if (checked) next.add(id);
  else next.delete(id);
  selectedAssetIDs.value = [...next];
}

function setAllAssetsSelected(checked) {
  const visibleIDs = visibleDatabaseResources.value.map((item) => Number(item.id));
  selectedAssetIDs.value = checked
    ? [...new Set([...selectedAssetIDs.value, ...visibleIDs])]
    : selectedAssetIDs.value.filter((id) => !visibleIDs.includes(Number(id)));
}

function setSharedSelected(assetID, checked) {
  const id = Number(assetID);
  const next = new Set(selectedSharedAssetIDs.value);
  if (checked) next.add(id);
  else next.delete(id);
  selectedSharedAssetIDs.value = [...next];
}

function setAllSharedSelected(checked) {
  const visibleIDs = visibleSharedResources.value.map((item) => Number(item.asset_id));
  if (!checked) {
    selectedSharedAssetIDs.value = selectedSharedAssetIDs.value.filter((id) => !visibleIDs.includes(Number(id)));
    return;
  }
  selectedSharedAssetIDs.value = [...new Set([...selectedSharedAssetIDs.value, ...visibleIDs])];
}

function clearAssetSelection() {
  selectedAssetIDs.value = [];
}

function clearSharedSelection() {
  selectedSharedAssetIDs.value = [];
}

function openBatchShare() {
  if (!selectedOwnedAssets.value.length) {
    toast('请选择本组自有资源');
    return;
  }
  batchShareDialog.value = {
    assets: [...selectedOwnedAssets.value],
    scope: 'all_groups',
    consumerGroupIDs: [],
  };
}

function toggleBatchShareGroup(groupID) {
  const dialog = batchShareDialog.value;
  if (!dialog) return;
  const next = new Set(dialog.consumerGroupIDs);
  if (next.has(groupID)) next.delete(groupID);
  else next.add(groupID);
  dialog.consumerGroupIDs = [...next];
}

async function saveBatchShare() {
  const revision = contextRevision;
  const dialog = batchShareDialog.value;
  if (!dialog || batchBusy.value) return;
  batchBusy.value = true;
  batchProgress.value = `正在更新 ${dialog.assets.length} 个资源的共享权限…`;
  try {
    const result = await api('/admin/resource-batch/sharing', {
      method: 'PUT',
      body: JSON.stringify({
        asset_ids: dialog.assets.map((item) => item.id),
        scope: dialog.scope,
        consumer_group_ids: dialog.scope === 'selected_groups' ? dialog.consumerGroupIDs : [],
      }),
    });
    if (revision !== contextRevision) return;
    batchShareDialog.value = null;
    clearAssetSelection();
    toast(`已更新 ${result.result?.count || dialog.assets.length} 个资源`);
    await loadGovernance();
    if (revision !== contextRevision) return;
  } catch (error) {
    if (revision !== contextRevision) return;
    toast(error.message);
  } finally {
    if (revision === contextRevision) {
      batchBusy.value = false;
      batchProgress.value = '';
    }
  }
}

function openBatchDelete() {
  if (!selectedAssets.value.length) {
    toast('请选择要删除的资源');
    return;
  }
  batchDeleteDialog.value = {
    assets: [...selectedAssets.value],
  };
}

async function confirmBatchDelete() {
  const revision = contextRevision;
  const dialog = batchDeleteDialog.value;
  if (!dialog || batchBusy.value) return;
  batchBusy.value = true;
  batchProgress.value = `正在删除 ${dialog.assets.length} 个资源…`;
  try {
    const result = await api('/admin/resource-batch/assets', {
      method: 'DELETE',
      body: JSON.stringify({
        asset_ids: dialog.assets.map((item) => item.id),
      }),
    });
    if (revision !== contextRevision) return;
    batchDeleteDialog.value = null;
    clearAssetSelection();
    toast(`已删除 ${result.result?.count || dialog.assets.length} 个资源`);
    await reloadApp();
    if (revision !== contextRevision) return;
    await loadAdminData(true);
    if (revision !== contextRevision) return;
    await loadGovernance();
    if (revision !== contextRevision) return;
  } catch (error) {
    if (revision !== contextRevision) return;
    toast(assetRemovalErrorMessage(error));
  } finally {
    if (revision === contextRevision) {
      batchBusy.value = false;
      batchProgress.value = '';
    }
  }
}

function openBatchImport() {
  if (!selectedSharedResources.value.length) {
    toast('请选择要导入的共享资源');
    return;
  }
  batchImportDialog.value = {
    resources: [...selectedSharedResources.value],
  };
}

async function confirmBatchImport() {
  const revision = contextRevision;
  const dialog = batchImportDialog.value;
  if (!dialog || batchBusy.value) return;
  batchBusy.value = true;
  batchProgress.value = `正在导入 ${dialog.resources.length} 个共享资源…`;
  try {
    const result = await api('/admin/resource-batch/imports', {
      method: 'POST',
      body: JSON.stringify({
        source_asset_ids: dialog.resources.map((item) => item.asset_id),
      }),
    });
    if (revision !== contextRevision) return;
    batchImportDialog.value = null;
    clearSharedSelection();
    toast(`已导入 ${result.result?.count || dialog.resources.length} 个资源`);
    await reloadApp();
    if (revision !== contextRevision) return;
    await loadAdminData(true);
    if (revision !== contextRevision) return;
    await loadGovernance();
    if (revision !== contextRevision) return;
  } catch (error) {
    if (revision !== contextRevision) return;
    toast(error.message);
  } finally {
    if (revision === contextRevision) {
      batchBusy.value = false;
      batchProgress.value = '';
    }
  }
}

async function loadGraph() {
  if (!currentGroupID.value) return;
  const revision = contextRevision;
  const request = ++graphRequest;
  const query = new URLSearchParams({
    strength: strengthFilter.value,
    depth: String(depthFilter.value || 3),
  });
  if (graphGroupFilter.value) query.set('group_id', graphGroupFilter.value);
  if (typeFilter.value) query.set('type', typeFilter.value);
  try {
    const result = await api(`/admin/resource-dependencies/graph?${query}`);
    if (revision === contextRevision && request === graphRequest) graph.value = result;
  } catch (error) {
    if (revision !== contextRevision || request !== graphRequest) return;
    graph.value = { nodes: [], edges: [], metrics: {} };
    toast(error.message);
  }
}

async function openShare(asset) {
  const revision = contextRevision;
  try {
    const result = await api(`/admin/assets/${asset.id}/sharing`);
    if (revision !== contextRevision) return;
    shareDialog.value = {
      asset,
      scope: result.sharing?.scope || 'private',
      consumerGroupIDs: [...(result.sharing?.consumer_group_ids || [])],
    };
  } catch (error) {
    if (revision !== contextRevision) return;
    toast(error.message);
  }
}

function toggleShareGroup(groupID) {
  const dialog = shareDialog.value;
  if (!dialog) return;
  const next = new Set(dialog.consumerGroupIDs);
  if (next.has(groupID)) next.delete(groupID);
  else next.add(groupID);
  dialog.consumerGroupIDs = [...next];
}

async function saveShare() {
  const revision = contextRevision;
  const dialog = shareDialog.value;
  if (!dialog) return;
  try {
    await api(`/admin/assets/${dialog.asset.id}/sharing`, {
      method: 'PUT',
      body: JSON.stringify({
        scope: dialog.scope,
        consumer_group_ids: dialog.scope === 'selected_groups' ? dialog.consumerGroupIDs : [],
      }),
    });
    if (revision !== contextRevision) return;
    shareDialog.value = null;
    toast('共享范围已更新');
    await loadGovernance();
    if (revision !== contextRevision) return;
  } catch (error) {
    if (revision !== contextRevision) return;
    toast(error.message);
  }
}

async function renameAsset(asset) {
  const revision = contextRevision;
  const imported = asset.asset_kind === 'imported';
  const title = await promptDialog({
    title: '重命名资料',
    message: imported
      ? '此资料导入自其他小组，修改名称只影响当前小组。'
      : '此资料属于当前小组，修改名称会同步到仍在使用该资料的导入小组。',
    defaultValue: asset.title,
    placeholder: '资料名称',
    confirmLabel: '保存名称',
  });
  if (revision !== contextRevision) return;
  if (title === null || title === asset.title) return;
  renamingAssetID.value = Number(asset.id);
  try {
    await api(`/admin/assets/${asset.id}/title`, {
      method: 'PUT',
      body: JSON.stringify({ title }),
    });
    if (revision !== contextRevision) return;
    await Promise.all([
      reloadApp(),
      loadAdminData(true),
    ]);
    if (revision !== contextRevision) return;
    await loadGovernance();
    if (revision !== contextRevision) return;
    toast('资料名称已更新');
  } catch (error) {
    if (revision !== contextRevision) return;
    toast(error.message === 'invalid_asset_title' ? '资料名称不能为空、不能换行，且最多 255 个字符' : error.message);
  } finally {
    if (revision === contextRevision) {
      renamingAssetID.value = 0;
    }
  }
}

function openCategoryDialog(asset) {
  const options = resourceCategoriesForFiles([asset.original_name]);
  if (!options.length) {
    toast('当前文件格式没有可用的资源分类');
    return;
  }
  const currentCategory = normalizeResourceCategory(asset.category);
  categoryDialog.value = {
    asset,
    assets: [asset],
    batch: false,
    category: options.some((item) => item.key === currentCategory) ? currentCategory : '',
    options,
  };
}

function openBatchCategory() {
  const assets = [...selectedAssets.value];
  if (!assets.length) {
    toast('请选择要修改类型的资源');
    return;
  }
  const options = resourceCategoriesForFiles(assets.map((asset) => asset.original_name));
  if (!options.length) {
    toast('所选文件没有共同适用的文件类型，请按格式分批选择');
    return;
  }
  const categories = new Set(assets.map((asset) => normalizeResourceCategory(asset.category)));
  const currentCategory = categories.size === 1 ? [...categories][0] : '';
  categoryDialog.value = {
    asset: assets[0],
    assets,
    batch: true,
    category: options.some((item) => item.key === currentCategory) ? currentCategory : '',
    options,
  };
}

async function saveAssetCategory() {
  const revision = contextRevision;
  const dialog = categoryDialog.value;
  if (!dialog?.category || changingCategoryAssetID.value) return;
  changingCategoryAssetID.value = dialog.batch ? -1 : Number(dialog.asset.id);
  if (dialog.batch) {
    batchBusy.value = true;
    batchProgress.value = `正在修改 ${dialog.assets.length} 个资源的文件类型…`;
  }
  try {
    const result = await api(dialog.batch
      ? '/admin/resource-batch/category'
      : `/admin/assets/${dialog.asset.id}/category`, {
      method: 'PUT',
      body: JSON.stringify(dialog.batch
        ? { asset_ids: dialog.assets.map((item) => item.id), category: dialog.category }
        : { category: dialog.category }),
    });
    if (revision !== contextRevision) return;
    categoryDialog.value = null;
    if (dialog.batch) clearAssetSelection();
    await Promise.all([
      reloadApp(),
      loadAdminData(true),
    ]);
    if (revision !== contextRevision) return;
    await loadGovernance();
    if (revision !== contextRevision) return;
    toast(dialog.batch
      ? `已修改 ${result.result?.count || dialog.assets.length} 个资源的文件类型`
      : '文件类型已更新');
  } catch (error) {
    if (revision !== contextRevision) return;
    const messages = {
      invalid_asset_category: '请选择有效的文件类型',
      asset_category_file_mismatch: '所选文件类型不支持该文件格式',
    };
    toast(messages[error.message] || error.message);
  } finally {
    if (revision === contextRevision) {
      changingCategoryAssetID.value = 0;
      batchBusy.value = false;
      batchProgress.value = '';
    }
  }
}

async function openImport(resource) {
  importDialog.value = {
    resource,
    step: 1,
    preview: null,
    confirming: false,
  };
}

async function importNext() {
  const revision = contextRevision;
  const dialog = importDialog.value;
  if (!dialog) return;
  if (dialog.step === 1) {
    try {
      const result = await api('/admin/resource-imports/preview', {
        method: 'POST',
        body: JSON.stringify({
          source_asset_id: dialog.resource.asset_id,
        }),
      });
      if (revision !== contextRevision) return;
      dialog.preview = result.preview;
      dialog.step = 2;
    } catch (error) {
    if (revision !== contextRevision) return;
      toast(error.message);
    }
    return;
  }
  if (dialog.step === 2) dialog.step = 3;
}

async function confirmImport() {
  const revision = contextRevision;
  const dialog = importDialog.value;
  if (!dialog || dialog.confirming) return;
  dialog.confirming = true;
  try {
    await api('/admin/resource-imports', {
      method: 'POST',
      body: JSON.stringify({
        source_asset_id: dialog.resource.asset_id,
      }),
    });
    if (revision !== contextRevision) return;
    importDialog.value = null;
    toast('资源已导入当前小组');
    await reloadApp();
    if (revision !== contextRevision) return;
    await loadAdminData(true);
    if (revision !== contextRevision) return;
    await loadGovernance();
    if (revision !== contextRevision) return;
  } catch (error) {
    if (revision !== contextRevision) return;
    toast(error.message);
  } finally {
    if (revision === contextRevision) {
      if (importDialog.value) importDialog.value.confirming = false;
    }
  }
}

async function removeImport(asset) {
  const revision = contextRevision;
  const confirmed = await confirmDialog({
    title: '移除导入资源',
    message: `确认移除已导入资源“${asset.title}”？`,
    tone: 'danger',
    confirmLabel: '确认移除',
  });
  if (revision !== contextRevision) return;
  if (!confirmed) return;
  try {
    await api(`/admin/resource-imports/${asset.id}`, { method: 'DELETE' });
    if (revision !== contextRevision) return;
    toast('导入资源已移除');
    await reloadApp();
    if (revision !== contextRevision) return;
    await loadGovernance();
    if (revision !== contextRevision) return;
  } catch (error) {
    if (revision !== contextRevision) return;
    toast(assetRemovalErrorMessage(error));
  }
}

watch(contextKey, () => {
  contextRevision += 1;
  governanceRequest += 1;
  historyRequest += 1;
  graphRequest += 1;
  groups.value = [];
  sharedResources.value = [];
  historyItems.value = [];
  historyLoading.value = false;
  historySearch.value = '';
  historyServerQuery.value = '';
  historySourceGroupFilter.value = '';
  historyEventFilter.value = 'all';
  graphSearch.value = '';
  graphDirectionFilter.value = 'all';
  graphStatusFilter.value = 'all';
  graph.value = { nodes: [], edges: [], metrics: {} };
  selectedAssetIDs.value = [];
  selectedSharedAssetIDs.value = [];
  for (const dialog of [shareDialog, importDialog, batchShareDialog, batchDeleteDialog, batchImportDialog, categoryDialog]) dialog.value = null;
  loading.value = false;
  refreshing.value = false;
  downloadSettingsBusy.value = false;
  batchBusy.value = false;
  batchProgress.value = '';
  renamingAssetID.value = 0;
  changingCategoryAssetID.value = 0;
  void loadGovernance();
}, { flush: 'sync' });
onBeforeUnmount(() => { contextRevision += 1; });
watch([strengthFilter, depthFilter, graphGroupFilter], loadGraph);
onMounted(loadGovernance);
</script>

<template>
  <section class="resource-governance">
    <header class="resource-governance-head">
      <div>
        <h2>资源库管理</h2>
      </div>
      <div class="resource-governance-actions">
        <button class="ghost resource-icon-button" type="button" :disabled="refreshing || loading" title="刷新资源数据" aria-label="刷新资源数据" @click="refreshResources">
          <RefreshCw :size="17" :class="{ spin: refreshing || loading }" />
        </button>
      </div>
    </header>

    <label class="admin-toggle">
      <input type="checkbox" :checked="learningConfig?.resource_download_enabled !== false" :disabled="downloadSettingsBusy" @change="setResourceDownloads($event.target.checked)" />
      <span>允许下载本组资料</span>
    </label>

    <nav class="resource-governance-tabs" role="tablist">
      <button
        v-for="view in views"
        :key="view.key"
        :class="{ active: activeView === view.key }"
        type="button"
        role="tab"
        :aria-selected="activeView === view.key"
        @click="activeView = view.key"
      >
        <component :is="view.icon" :size="16" />{{ view.label }}
      </button>
    </nav>

    <div v-if="loading" class="empty">正在加载资源治理数据…</div>

    <template v-else-if="activeView === 'owned'">
      <div class="resource-filter-bar">
        <label>资源分类
          <select v-model="ownedCategoryFilter" aria-label="筛选本组资源分类">
            <option value="">全部分类</option>
            <option v-for="category in ownedCategories" :key="category" :value="category">{{ categoryLabel(category) }}</option>
          </select>
        </label>
      </div>
      <div class="resource-batch-toolbar">
        <label class="resource-row-check">
          <input type="checkbox" :checked="allAssetsSelected" @change="setAllAssetsSelected($event.target.checked)" />
          <span>全选当前分类</span>
        </label>
        <span class="muted">已选 {{ selectedAssets.length }} 项，自有 {{ selectedOwnedAssets.length }} 项</span>
        <div class="resource-batch-actions">
          <button class="secondary" type="button" :disabled="batchShareDisabled" @click="openBatchShare"><Share2 :size="15" />批量权限</button>
          <button class="secondary" type="button" :disabled="!selectedAssets.length || batchBusy" @click="openBatchCategory"><Tags :size="15" />批量修改类型</button>
          <button class="danger" type="button" :disabled="batchDeleteDisabled" @click="openBatchDelete"><Trash2 :size="15" />批量删除</button>
          <button class="ghost" type="button" :disabled="!selectedAssets.length || batchBusy" @click="clearAssetSelection">清空</button>
        </div>
      </div>
      <div v-if="batchProgress" class="resource-batch-progress"><RefreshCw :size="15" />{{ batchProgress }}</div>
      <MobileCardCollection class="resource-masonry" :items="visibleDatabaseResources" :item-key="(asset) => asset.id" mode="masonry" aria-label="本组资源">
        <template #default="{ item: asset }">
          <article class="resource-stack-card">
            <header><label><input type="checkbox" :checked="selectedAssetIDs.includes(Number(asset.id))" @change="setAssetSelected(asset.id, $event.target.checked)" /><span>选择</span></label><span class="pill">{{ categoryLabel(asset.category) }}</span></header>
            <div class="resource-stack-copy"><strong>{{ asset.title }}</strong><small>{{ asset.original_name }}</small></div>
            <dl><div><dt>归属</dt><dd>{{ asset.asset_kind === 'imported' ? '已导入' : '本组自有' }}</dd></div><div><dt>更新</dt><dd>{{ formatDate(asset.updated_at) }}</dd></div></dl>
            <div class="resource-stack-actions">
              <button class="ghost resource-icon-button" type="button" title="重命名资料" aria-label="重命名资料" :disabled="renamingAssetID === Number(asset.id)" @click="renameAsset(asset)"><Pencil :size="16" /></button>
              <button class="ghost resource-icon-button" type="button" title="修改资料分类" aria-label="修改资料分类" :disabled="changingCategoryAssetID === Number(asset.id)" @click="openCategoryDialog(asset)"><Tags :size="16" /></button>
              <button v-if="asset.asset_kind === 'imported'" class="danger" type="button" @click="removeImport(asset)"><Trash2 :size="15" />移除导入</button>
              <button v-else class="secondary" type="button" @click="openShare(asset)"><Share2 :size="15" />共享权限</button>
            </div>
          </article>
        </template>
        <template #empty>当前分类暂无资源。</template>
      </MobileCardCollection>
    </template>

    <template v-else-if="activeView === 'shared'">
      <div class="resource-filter-bar">
        <select v-model="ownerFilter"><option value="">全部来源小组</option><option v-for="group in groups" :key="group.id" :value="group.id">{{ group.name }}</option></select>
        <select v-model="typeFilter"><option value="">全部资源类型</option><option v-for="type in resourceTypes" :key="type" :value="type">{{ categoryLabel(type) }}</option></select>
        <DateField v-model="dateFilter" label="最早更新时间" clearable />
        <select v-model="statusFilter"><option value="all">全部状态</option><option value="available">未导入</option><option value="imported">已导入</option></select>
      </div>
      <div class="resource-batch-toolbar">
        <label class="resource-row-check">
          <input type="checkbox" :checked="allSharedSelected" @change="setAllSharedSelected($event.target.checked)" />
          <span>全选当前筛选</span>
        </label>
        <span class="muted">已选 {{ selectedSharedResources.length }} 项，当前筛选 {{ selectedVisibleSharedResources.length }} 项</span>
        <div class="resource-batch-actions">
          <button class="secondary" type="button" :disabled="batchImportDisabled" @click="openBatchImport"><Import :size="15" />批量导入</button>
          <button class="ghost" type="button" :disabled="!selectedSharedResources.length || batchBusy" @click="clearSharedSelection">清空</button>
        </div>
      </div>
      <div v-if="batchProgress" class="resource-batch-progress"><RefreshCw :size="15" />{{ batchProgress }}</div>
      <MobileCardCollection class="resource-masonry" :items="visibleSharedResources" :item-key="(item) => item.asset_id" mode="masonry" aria-label="共享资源">
        <template #default="{ item }">
          <article class="resource-stack-card">
            <header><label><input type="checkbox" :checked="selectedSharedAssetIDs.includes(Number(item.asset_id))" @change="setSharedSelected(item.asset_id, $event.target.checked)" /><span>选择</span></label><span :class="item.imported ? 'resource-imported-badge' : 'pill'">{{ item.imported ? '已导入' : '可导入' }}</span></header>
            <div class="resource-stack-copy"><strong>{{ item.title }}</strong><small>{{ item.original_name }} · {{ formatSize(item.file_size) }}</small></div>
            <dl><div><dt>来源</dt><dd>{{ item.owner_group?.name }}</dd></div><div><dt>更新</dt><dd>{{ formatDate(item.updated_at) }}</dd></div></dl>
            <button class="secondary" type="button" @click="openImport(item)">{{ item.imported ? '重新导入' : '导入资源' }}</button>
          </article>
        </template>
        <template #empty>没有符合筛选条件的共享资源。</template>
      </MobileCardCollection>
      <OvcmRootResources />
    </template>

    <template v-else-if="activeView === 'history'">
      <div class="resource-history-tools">
        <form class="resource-search-field" role="search" @submit.prevent="loadHistory()">
          <button class="resource-search-field__icon" type="submit" aria-label="按书籍名搜索导入历史" :disabled="historyLoading">
            <Search :size="16" />
          </button>
          <input
            v-model="historySearch"
            class="resource-search-field__input"
            type="search"
            placeholder="搜索书籍名、文件名、来源小组或资源 ID"
            aria-label="搜索导入历史"
          />
          <button
            v-if="historySearch || historyServerQuery"
            class="resource-search-field__clear"
            type="button"
            aria-label="清空搜索"
            @click="clearHistorySearch"
          >
            <X :size="15" />
          </button>
        </form>
        <select v-model="historySourceGroupFilter" aria-label="按来源小组筛选">
          <option value="">全部来源小组</option>
          <option v-for="group in historySourceGroups" :key="group.id" :value="String(group.id)">{{ group.name }}</option>
        </select>
        <select v-model="historyEventFilter" aria-label="按操作类型筛选">
          <option value="all">全部操作</option>
          <option value="imported">已导入</option>
          <option value="removed">已移除</option>
        </select>
      </div>
      <div class="resource-view-summary">
        <span class="muted">
          <template v-if="historyLoading">正在搜索导入历史…</template>
          <template v-else-if="hasHistoryFilters">匹配 {{ visibleHistoryItems.length }} / {{ historyItems.length }} 条记录</template>
          <template v-else>共 {{ historyItems.length }} 条导入记录</template>
        </span>
        <button v-if="hasHistoryFilters" class="ghost resource-inline-reset" type="button" @click="resetHistoryFilters">清空筛选</button>
      </div>
      <MobileCardCollection class="resource-masonry" :items="visibleHistoryItems" :item-key="(item) => item.id" mode="masonry" aria-label="导入历史">
        <template #default="{ item }">
          <article class="resource-stack-card resource-stack-card--history">
            <header class="resource-history-badges">
              <span :class="['resource-status-badge', item.event_type === 'imported' ? 'resource-status-badge--active' : 'resource-status-badge--muted']">
                {{ importEventTypeLabel(item.event_type) }}
              </span>
              <span v-if="importEventCategory(item)" class="pill">{{ categoryLabel(importEventCategory(item)) }}</span>
            </header>
            <div class="resource-stack-copy">
              <strong>{{ importEventDisplayTitle(item) }}</strong>
              <small v-if="importEventSourceTitleDiff(item)">原书名：{{ importEventSourceTitleDiff(item) }}</small>
              <small v-if="importEventFileName(item)">{{ importEventFileName(item) }}</small>
            </div>
            <dl class="resource-history-meta">
              <div>
                <dt>来源小组</dt>
                <dd>{{ item.source_group_name || '未知小组' }} · #{{ item.source_asset_id }}</dd>
              </div>
              <div>
                <dt>本组资源</dt>
                <dd>#{{ item.imported_asset_id }}</dd>
              </div>
              <div>
                <dt>操作人与时间</dt>
                <dd>{{ item.actor_name || `#${item.actor_user_id}` }} · {{ formatDate(item.created_at) }}</dd>
              </div>
            </dl>
          </article>
        </template>
        <template #empty>{{ hasHistoryFilters ? '没有符合筛选条件的导入记录。' : '暂无导入历史。' }}</template>
      </MobileCardCollection>
    </template>

    <template v-else>
      <div class="resource-graph-toolbar">
        <div class="resource-search-field" role="search">
          <span class="resource-search-field__icon" aria-hidden="true"><Search :size="16" /></span>
          <input
            v-model="graphSearch"
            class="resource-search-field__input"
            type="search"
            placeholder="按书籍名、文件名或小组名筛选"
            aria-label="搜索依赖关系"
          />
          <button
            v-if="graphSearch"
            class="resource-search-field__clear"
            type="button"
            aria-label="清空搜索"
            @click="graphSearch = ''"
          >
            <X :size="15" />
          </button>
        </div>
        <select v-model="graphGroupFilter" aria-label="选择查看小组">
          <option value="">当前小组</option>
          <option v-for="group in groups" :key="group.id" :value="group.id">{{ group.name }}</option>
        </select>
        <select v-model="typeFilter" aria-label="按资源类型筛选" @change="loadGraph">
          <option value="">全部资源类型</option>
          <option v-for="type in graphResourceTypes" :key="type" :value="type">{{ categoryLabel(type) }}</option>
        </select>
        <select v-model="graphStatusFilter" aria-label="按引用状态筛选">
          <option value="all">全部状态</option>
          <option value="active">仅有效</option>
          <option value="abnormal">失效 / 已撤销 / 已移除</option>
        </select>
      </div>
      <div class="resource-graph-subbar">
        <div class="segmented-control" role="group" aria-label="导入方向">
          <button
            v-for="item in [['all','全部关系'],['incoming','本组导入自其他组'],['outgoing','被其他组导入']]"
            :key="item[0]"
            :class="{ active: graphDirectionFilter === item[0] }"
            type="button"
            @click="graphDirectionFilter = item[0]"
          >
            {{ item[1] }}
          </button>
        </div>
        <div class="resource-graph-subbar-right">
          <div class="segmented-control" role="group" aria-label="引用强度">
            <button v-for="item in [['all','全部强度'],['weak','弱'],['medium','中'],['strong','强']]" :key="item[0]" :class="{ active: strengthFilter === item[0] }" type="button" @click="strengthFilter = item[0]">{{ item[1] }}</button>
          </div>
          <label class="resource-depth-input"><span>深度</span><input v-model.number="depthFilter" type="number" min="1" max="6" /></label>
          <div class="segmented-control" role="group" aria-label="展示模式">
            <button :class="{ active: graphViewMode === 'relations' }" type="button" @click="graphViewMode = 'relations'">关系视图</button>
            <button :class="{ active: graphViewMode === 'svg' }" type="button" @click="graphViewMode = 'svg'">连线图谱</button>
          </div>
        </div>
      </div>
      <div class="resource-metrics">
        <div><strong>{{ dependencyRelations.metrics.incomingCount }}</strong><span>本组导入书籍</span></div>
        <div><strong>{{ dependencyRelations.metrics.sourceGroupCount }}</strong><span>来源小组数</span></div>
        <div><strong>{{ dependencyRelations.metrics.outgoingCount }}</strong><span>被其他组导入</span></div>
        <div><strong>{{ dependencyRelations.metrics.abnormalCount }}</strong><span>失效 / 已移除</span></div>
      </div>
      <div class="resource-view-summary">
        <span class="muted">当前视角：{{ dependencyRelations.scopeGroupName }} · 共 {{ dependencyRelations.metrics.total }} 条导入关系</span>
        <button v-if="hasGraphFilters" class="ghost resource-inline-reset" type="button" @click="resetGraphFilters">清空筛选</button>
      </div>

      <div v-if="graphViewMode === 'relations'" class="resource-relations-view">
        <div v-if="!dependencyRelations.edges.length" class="resource-relations-empty">
          {{ hasGraphFilters ? '当前筛选条件下没有匹配的导入关系。' : '当前小组暂无跨组导入依赖关系。' }}
        </div>
        <template v-else>
          <section v-if="graphDirectionFilter !== 'outgoing'" class="resource-relation-section">
            <header class="resource-relation-section-head">
              <h3>本组导入的书籍（按来源小组）</h3>
              <span class="muted">{{ dependencyRelations.incomingByGroup.length }} 个来源小组 · {{ dependencyRelations.incomingEdges.length }} 本</span>
            </header>
            <div v-if="!dependencyRelations.incomingByGroup.length" class="resource-relations-empty">
              {{ dependencyRelations.scopeGroupName }} 暂无从其他小组导入的书籍。
            </div>
            <div v-else class="resource-relation-groups">
              <article v-for="group in dependencyRelations.incomingByGroup" :key="group.groupID" class="resource-relation-group">
                <header class="resource-relation-group-head">
                  <div class="resource-relation-route">
                    <strong>{{ group.groupName }}</strong>
                    <span class="resource-relation-arrow" aria-hidden="true">→</span>
                    <span>{{ dependencyRelations.scopeGroupName }}</span>
                  </div>
                  <div class="resource-relation-counts">
                    <span class="resource-status-badge resource-status-badge--active">有效 {{ group.activeCount }}</span>
                    <span v-if="group.abnormalCount" class="resource-status-badge resource-status-badge--danger">异常 {{ group.abnormalCount }}</span>
                  </div>
                </header>
                <ul class="resource-relation-list">
                  <li v-for="edge in group.items" :key="edge.id" class="resource-relation-row">
                    <div class="resource-relation-main">
                      <div class="resource-relation-title-line">
                        <strong>{{ edge.targetAssetTitle }}</strong>
                        <span v-if="edge.category" class="pill">{{ categoryLabel(edge.category) }}</span>
                        <span :class="['resource-status-badge', edge.active ? 'resource-status-badge--active' : 'resource-status-badge--danger']">
                          {{ statusText(edge.status) }}
                        </span>
                      </div>
                      <p v-if="edge.renamed" class="resource-relation-sub">来源原名：{{ edge.sourceAssetTitle }}</p>
                      <p class="resource-relation-sub">
                        <span v-if="edge.targetOriginalName || edge.sourceOriginalName">{{ edge.targetOriginalName || edge.sourceOriginalName }} · </span>
                        来源 #{{ edge.sourceAssetID }} → 本组 #{{ edge.targetAssetID }}
                      </p>
                    </div>
                  </li>
                </ul>
              </article>
            </div>
          </section>

          <section v-if="graphDirectionFilter !== 'incoming'" class="resource-relation-section">
            <header class="resource-relation-section-head">
              <h3>本组被其他小组导入的书籍（按书籍）</h3>
              <span class="muted">{{ dependencyRelations.outgoingByAsset.length }} 本书籍 · {{ dependencyRelations.outgoingEdges.length }} 次导入</span>
            </header>
            <div v-if="!dependencyRelations.outgoingByAsset.length" class="resource-relations-empty">
              {{ dependencyRelations.scopeGroupName }} 的书籍暂无被其他小组导入。
            </div>
            <div v-else class="resource-relation-groups">
              <article v-for="asset in dependencyRelations.outgoingByAsset" :key="asset.assetID" class="resource-relation-group">
                <header class="resource-relation-group-head">
                  <div class="resource-relation-route">
                    <strong>{{ asset.title }}</strong>
                    <span v-if="asset.category" class="pill">{{ categoryLabel(asset.category) }}</span>
                    <span class="muted">#{{ asset.assetID }}</span>
                  </div>
                  <div class="resource-relation-counts">
                    <span class="resource-status-badge resource-status-badge--active">有效 {{ asset.activeCount }} 组</span>
                    <span v-if="asset.abnormalCount" class="resource-status-badge resource-status-badge--danger">异常 {{ asset.abnormalCount }} 组</span>
                  </div>
                </header>
                <p v-if="asset.originalName" class="resource-relation-file">{{ asset.originalName }}</p>
                <ul class="resource-relation-list">
                  <li v-for="edge in asset.items" :key="edge.id" class="resource-relation-row">
                    <div class="resource-relation-main">
                      <div class="resource-relation-title-line">
                        <strong>{{ edge.targetGroupName }}</strong>
                        <span :class="['resource-status-badge', edge.active ? 'resource-status-badge--active' : 'resource-status-badge--danger']">
                          {{ statusText(edge.status) }}
                        </span>
                      </div>
                      <p class="resource-relation-sub">
                        <span v-if="edge.renamed">对方名称：{{ edge.targetAssetTitle }} · </span>
                        对方资源 #{{ edge.targetAssetID }}
                      </p>
                    </div>
                  </li>
                </ul>
              </article>
            </div>
          </section>
        </template>
      </div>

      <template v-else>
        <p class="resource-graph-legend">实线表示有效引用，虚线表示失效、已撤销或已移除；支持横纵滚动查看完整图谱，悬停节点可查看完整书名与来源。</p>
        <div class="resource-graph-canvas">
          <div v-if="!graphSvgLayout.hub" class="resource-relations-empty">
            {{ hasGraphFilters ? '当前筛选条件下没有匹配的导入关系。' : '当前小组暂无跨组导入依赖关系。' }}
          </div>
          <svg
            v-else
            :width="graphSvgLayout.width"
            :height="graphSvgLayout.height"
            :viewBox="`0 0 ${graphSvgLayout.width} ${graphSvgLayout.height}`"
            role="img"
            aria-label="资源依赖图谱"
          >
            <defs>
              <marker id="resource-arrow" markerWidth="8" markerHeight="8" refX="7" refY="3" orient="auto">
                <path d="M0,0 L0,6 L7,3 z" />
              </marker>
              <marker id="resource-arrow-danger" markerWidth="8" markerHeight="8" refX="7" refY="3" orient="auto">
                <path d="M0,0 L0,6 L7,3 z" />
              </marker>
            </defs>
            <path
              v-for="link in graphSvgLayout.links"
              :key="link.id"
              :d="link.path"
              :class="`resource-edge status-${link.status}`"
              :marker-end="link.status === 'active' ? 'url(#resource-arrow)' : 'url(#resource-arrow-danger)'"
            >
              <title>{{ link.tooltip }}</title>
            </path>
            <g v-for="header in graphSvgLayout.headers" :key="header.id" class="resource-svg-group-pill">
              <rect :x="header.x" :y="header.y" :width="header.width" :height="header.height" rx="6" />
              <text :x="header.x + 10" :y="header.y + 18" class="resource-svg-group-label">{{ header.label }}</text>
              <text :x="header.x + header.width - 10" :y="header.y + 18" text-anchor="end" class="resource-svg-group-count">{{ header.countText }}</text>
            </g>
            <g v-for="box in graphSvgLayout.boxes" :key="box.id" :class="`resource-svg-book status-${box.status}`">
              <title>{{ box.tooltip }}</title>
              <rect :x="box.x" :y="box.y" :width="box.width" :height="box.height" rx="8" />
              <text :x="box.x + 12" :y="box.y + 22" class="resource-svg-book-title">{{ box.title }}</text>
              <text :x="box.x + 12" :y="box.y + 41" class="resource-svg-book-sub">{{ box.subtitle }}</text>
            </g>
            <g class="resource-svg-hub">
              <rect :x="graphSvgLayout.hub.x" :y="graphSvgLayout.hub.y" :width="graphSvgLayout.hub.width" :height="graphSvgLayout.hub.height" rx="10" />
              <text :x="graphSvgLayout.hub.x + graphSvgLayout.hub.width / 2" :y="graphSvgLayout.hub.y + 32" text-anchor="middle" class="resource-svg-hub-title">{{ graphSvgLayout.hub.label }}</text>
              <text :x="graphSvgLayout.hub.x + graphSvgLayout.hub.width / 2" :y="graphSvgLayout.hub.y + 54" text-anchor="middle" class="resource-svg-hub-sub">{{ graphSvgLayout.hub.subtitle }}</text>
            </g>
          </svg>
        </div>
      </template>
    </template>

    <div v-if="categoryDialog" class="modal-backdrop" @click.self="categoryDialog = null">
      <section v-dialog-focus="() => { if (!changingCategoryAssetID) categoryDialog = null; }" class="resource-dialog" role="dialog" aria-modal="true" :aria-label="categoryDialog.batch ? '批量修改文件类型' : '修改文件类型'">
        <header><div><span class="eyebrow">{{ categoryDialog.batch ? '批量修改类型' : '修改文件类型' }}</span><h3>{{ categoryDialog.batch ? `${categoryDialog.assets.length} 个资源` : categoryDialog.asset.title }}</h3></div><button class="ghost resource-icon-button" type="button" aria-label="关闭文件类型弹窗" :disabled="changingCategoryAssetID" @click="categoryDialog = null"><X :size="18" /></button></header>
        <div class="resource-dialog-body">
          <p v-if="categoryDialog.batch">所选文件会在一次操作中改为相同类型；自有资源会同步到仍在使用该资料的导入小组。</p>
          <p v-else>{{ categoryDialog.asset.asset_kind === 'imported' ? '修改只影响当前小组的导入资源。' : '修改会同步到仍在使用该资料的导入小组。' }}</p>
          <label class="resource-category-field">
            <span>文件类型</span>
            <select v-model="categoryDialog.category">
              <option disabled value="">请选择文件类型</option>
              <option v-for="category in categoryDialog.options" :key="category.key" :value="category.key">{{ category.label }}</option>
            </select>
          </label>
        </div>
        <footer><button class="ghost" type="button" :disabled="changingCategoryAssetID" @click="categoryDialog = null">取消</button><button type="button" :disabled="!categoryDialog.category || (!categoryDialog.batch && categoryDialog.category === normalizeResourceCategory(categoryDialog.asset.category)) || changingCategoryAssetID" @click="saveAssetCategory">保存类型</button></footer>
      </section>
    </div>

    <div v-if="shareDialog" class="modal-backdrop" @click.self="shareDialog = null">
      <section v-dialog-focus="() => { shareDialog = null; }" class="resource-dialog" role="dialog" aria-modal="true" aria-label="共享权限">
        <header><div><span class="eyebrow">共享权限</span><h3>{{ shareDialog.asset.title }}</h3></div><button class="ghost resource-icon-button" type="button" aria-label="关闭共享权限弹窗" @click="shareDialog = null"><X :size="18" /></button></header>
        <div class="segmented-control resource-scope-control">
          <button v-for="scope in [['private','仅本组'],['selected_groups','指定小组'],['all_groups','所有小组']]" :key="scope[0]" :class="{ active: shareDialog.scope === scope[0] }" type="button" @click="shareDialog.scope = scope[0]">{{ scope[1] }}</button>
        </div>
        <div v-if="shareDialog.scope === 'selected_groups'" class="resource-group-checks">
          <label v-for="group in groups" :key="group.id"><input type="checkbox" :checked="shareDialog.consumerGroupIDs.includes(group.id)" @change="toggleShareGroup(group.id)" /><span>{{ group.name }}</span></label>
        </div>
        <footer><button class="ghost" type="button" @click="shareDialog = null">取消</button><button type="button" @click="saveShare">保存共享范围</button></footer>
      </section>
    </div>

    <div v-if="batchShareDialog" class="modal-backdrop" @click.self="batchShareDialog = null">
      <section v-dialog-focus="() => { if (!batchBusy) batchShareDialog = null; }" class="resource-dialog" role="dialog" aria-modal="true" aria-label="批量设置资源权限">
        <header><div><span class="eyebrow">批量权限</span><h3>{{ batchShareDialog.assets.length }} 个自有资源</h3></div><button class="ghost resource-icon-button" type="button" aria-label="关闭批量权限弹窗" :disabled="batchBusy" @click="batchShareDialog = null"><X :size="18" /></button></header>
        <div class="segmented-control resource-scope-control">
          <button v-for="scope in [['private','仅本组'],['selected_groups','指定小组'],['all_groups','所有小组']]" :key="scope[0]" :class="{ active: batchShareDialog.scope === scope[0] }" type="button" @click="batchShareDialog.scope = scope[0]">{{ scope[1] }}</button>
        </div>
        <div v-if="batchShareDialog.scope === 'selected_groups'" class="resource-group-checks">
          <label v-for="group in groups" :key="group.id"><input type="checkbox" :checked="batchShareDialog.consumerGroupIDs.includes(group.id)" @change="toggleBatchShareGroup(group.id)" /><span>{{ group.name }}</span></label>
        </div>
        <div class="resource-dialog-body">
          <ul class="resource-confirm-list">
            <li v-for="asset in batchShareDialog.assets.slice(0, 8)" :key="asset.id"><strong>{{ asset.title }}</strong><span>{{ categoryLabel(asset.category) }} · #{{ asset.id }}</span></li>
          </ul>
          <p v-if="batchShareDialog.assets.length > 8">另有 {{ batchShareDialog.assets.length - 8 }} 个资源。</p>
        </div>
        <footer><button class="ghost" type="button" :disabled="batchBusy" @click="batchShareDialog = null">取消</button><button type="button" :disabled="batchBusy" @click="saveBatchShare">保存批量权限</button></footer>
      </section>
    </div>

    <div v-if="batchDeleteDialog" class="modal-backdrop" @click.self="batchDeleteDialog = null">
      <section v-dialog-focus="() => { if (!batchBusy) batchDeleteDialog = null; }" class="resource-dialog" role="dialog" aria-modal="true" aria-label="批量删除资源">
        <header><div><span class="eyebrow">批量删除</span><h3>{{ batchDeleteDialog.assets.length }} 个资源</h3></div><button class="ghost resource-icon-button" type="button" aria-label="关闭批量删除弹窗" :disabled="batchBusy" @click="batchDeleteDialog = null"><X :size="18" /></button></header>
        <div class="resource-dialog-body">
          <p>自有资源将从本组资料库移除并撤销共享；已导入资源将移除引用。</p>
          <ul class="resource-confirm-list">
            <li v-for="asset in batchDeleteDialog.assets" :key="asset.id">
              <strong>{{ asset.title }}</strong>
              <span>{{ asset.asset_kind === 'imported' ? '已导入' : '本组自有' }} · {{ categoryLabel(asset.category) }} · #{{ asset.id }}</span>
            </li>
          </ul>
        </div>
        <footer><button class="ghost" type="button" :disabled="batchBusy" @click="batchDeleteDialog = null">取消</button><button class="danger" type="button" :disabled="batchBusy" @click="confirmBatchDelete">确认删除</button></footer>
      </section>
    </div>

    <div v-if="batchImportDialog" class="modal-backdrop" @click.self="batchImportDialog = null">
      <section v-dialog-focus="() => { if (!batchBusy) batchImportDialog = null; }" class="resource-dialog" role="dialog" aria-modal="true" aria-label="批量导入资源">
        <header><div><span class="eyebrow">批量导入</span><h3>{{ batchImportDialog.resources.length }} 个共享资源</h3></div><button class="ghost resource-icon-button" type="button" aria-label="关闭批量导入弹窗" :disabled="batchBusy" @click="batchImportDialog = null"><X :size="18" /></button></header>
        <div class="resource-dialog-body">
          <p>任一资源失效或无权限时，全部导入都会取消。</p>
          <ul class="resource-confirm-list">
            <li v-for="resource in batchImportDialog.resources.slice(0, 10)" :key="resource.asset_id">
              <strong>{{ resource.title }}</strong>
              <span>{{ resource.owner_group?.name }} · {{ categoryLabel(resource.category) }} · #{{ resource.asset_id }}</span>
            </li>
          </ul>
          <p v-if="batchImportDialog.resources.length > 10">另有 {{ batchImportDialog.resources.length - 10 }} 个资源。</p>
        </div>
        <footer><button class="ghost" type="button" :disabled="batchBusy" @click="batchImportDialog = null">取消</button><button type="button" :disabled="batchBusy" @click="confirmBatchImport">确认导入</button></footer>
      </section>
    </div>

    <div v-if="importDialog" class="modal-backdrop" @click.self="importDialog = null">
      <section v-dialog-focus="() => { if (!importDialog?.confirming) importDialog = null; }" class="resource-dialog resource-import-dialog" role="dialog" aria-modal="true" aria-label="导入资源">
        <header><div><span class="eyebrow">导入资源</span><h3>{{ importDialog.resource.title }}</h3></div><button class="ghost resource-icon-button" type="button" aria-label="关闭导入资源弹窗" @click="importDialog = null"><X :size="18" /></button></header>
        <div class="resource-import-steps"><span v-for="step in 3" :key="step" :class="{ active: importDialog.step >= step }">{{ step }}</span></div>
        <div v-if="importDialog.step === 1" class="resource-dialog-body">
          <h4>权限验证</h4>
          <p>来源：{{ importDialog.resource.owner_group?.name }}</p>
          <p>资源上传后内容不可修改；来源组更新内容时会上传为新的独立资源。</p>
        </div>
        <div v-else-if="importDialog.step === 2" class="resource-dialog-body">
          <h4>依赖确认</h4>
          <div class="resource-validation-result"><Check :size="18" /><span>共享权限和来源资源有效</span></div>
          <p>当前导入为直接逻辑引用，不复制文件，也不允许再次转授权。</p>
          <p v-if="importDialog.preview?.conflicts?.length">冲突：{{ importDialog.preview.conflicts.join('、') }}</p>
        </div>
        <div v-else class="resource-dialog-body">
          <h4>确认写入当前小组</h4>
          <dl><dt>资源</dt><dd>{{ importDialog.resource.title }}</dd><dt>来源</dt><dd>{{ importDialog.resource.owner_group?.name }}</dd><dt>引用</dt><dd>resource://team/{{ importDialog.resource.owner_group?.code }}/assets/{{ importDialog.resource.asset_id }}</dd></dl>
        </div>
        <footer>
          <button v-if="importDialog.step > 1" class="ghost icon-text-button" type="button" @click="importDialog.step--"><ChevronLeft :size="16" />上一步</button>
          <span></span>
          <button v-if="importDialog.step < 3" class="secondary icon-text-button" type="button" @click="importNext">下一步<ChevronRight :size="16" /></button>
          <button v-else type="button" :disabled="importDialog.confirming" @click="confirmImport">确认导入</button>
        </footer>
      </section>
    </div>
  </section>
</template>

<style scoped>
.resource-governance { min-width: 0; }
.resource-governance-tabs { display: flex; max-width: 100%; flex-wrap: wrap; }
.resource-governance-tabs button { flex: 0 0 auto; min-height: 44px; white-space: nowrap; }
.resource-icon-button { min-width: 44px; min-height: 44px; }
.resource-batch-toolbar { position: sticky; left: 0; max-width: 100%; }
.resource-batch-actions button { min-height: 44px; }
.resource-dialog {
  width: min(560px, calc(100vw - 32px));
  max-width: 100%;
  max-height: calc(100dvh - 32px);
  overflow: auto;
  overscroll-behavior: contain;
}
.resource-dialog header { align-items: flex-start; }
.resource-dialog header > div { min-width: 0; }
.resource-dialog h3 { overflow-wrap: anywhere; }
.resource-dialog footer { position: sticky; bottom: 0; z-index: 2; background: var(--cd-surface, #fff); }
.resource-dialog footer button { min-height: 44px; }
.resource-masonry :deep(.mobile-card-collection__masonry) { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 320px), 1fr)); gap: 14px; }
.resource-masonry :deep(.mobile-card-collection__item) { display: block; margin-bottom: 0; }
.resource-stack-card { display: grid; grid-template-rows: auto minmax(0, 1fr) auto auto; gap: 10px; height: 100%; padding: 16px; overflow: hidden; border: 1px solid var(--cd-border); border-radius: var(--cd-radius-card); background: var(--cd-surface); box-shadow: var(--cd-shadow-card); }
.resource-stack-card header { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.resource-stack-card header label { display: flex; align-items: center; gap: 6px; font-size: 12px; }
.resource-stack-copy { min-width: 0; }
.resource-stack-copy strong, .resource-stack-copy small { display: block; overflow-wrap: anywhere; }
.resource-stack-copy small { margin-top: 4px; color: var(--cd-muted); font-size: 11px; }
.resource-stack-card dl { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; margin: 0; }
.resource-stack-card dl > div { padding: 8px; border-radius: 8px; background: var(--cd-surface-subtle); }
.resource-stack-card dt { color: var(--cd-muted); font-size: 10px; }
.resource-stack-card dd { margin: 3px 0 0; overflow-wrap: anywhere; font-size: 12px; font-weight: 700; }
.resource-stack-actions { display: grid; grid-template-columns: repeat(2, 44px) minmax(0, 1fr); gap: 8px; }
.resource-stack-actions button { min-height: 42px; }
.resource-category-field { display: grid; gap: 6px; }
.resource-stack-card--history { grid-template-rows: auto minmax(0, 1fr) auto; }
.resource-history-badges { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.resource-history-meta { grid-template-columns: 1fr; }
.resource-history-tools,
.resource-graph-toolbar {
  display: grid;
  grid-template-columns: minmax(220px, 1.8fr) repeat(2, minmax(150px, 1fr));
  gap: 10px;
  margin-bottom: 10px;
}
.resource-graph-toolbar {
  grid-template-columns: minmax(220px, 1.8fr) repeat(3, minmax(140px, 1fr));
}
.resource-history-tools select,
.resource-graph-toolbar select {
  min-height: 44px;
  border-radius: var(--cd-radius-base);
}
.resource-search-field {
  display: flex;
  align-items: center;
  min-width: 0;
  min-height: 44px;
  border: 1px solid var(--cd-border);
  border-radius: var(--cd-radius-base);
  background: var(--cd-surface);
  transition: border-color 0.15s ease, box-shadow 0.15s ease;
}
.resource-search-field:focus-within {
  border-color: var(--cd-primary);
  box-shadow: 0 0 0 var(--cd-focus-width) var(--cd-focus-ring);
}
.resource-search-field__icon,
.resource-search-field__clear {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  width: 44px;
  min-width: 44px;
  min-height: 44px;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--cd-muted);
}
.resource-search-field input.resource-search-field__input:not([type="checkbox"]):not([type="radio"]):not([type="range"]) {
  flex: 1 1 auto;
  width: 100%;
  min-width: 0;
  min-height: 42px;
  padding: 0 4px;
  border: 0;
  background: transparent;
  color: var(--cd-text);
  font-size: 16px;
  box-shadow: none;
  outline: none;
}
.resource-search-field input.resource-search-field__input:focus,
.resource-search-field input.resource-search-field__input:focus-visible {
  border: 0;
  background: transparent;
  box-shadow: none;
  outline: none;
}
.resource-view-summary {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin: 4px 0 12px;
  font-size: 13px;
}
.resource-inline-reset {
  min-height: 36px;
  padding: 4px 12px;
  font-size: 13px;
}
.resource-status-badge {
  display: inline-flex;
  align-items: center;
  padding: 2px 9px;
  border-radius: var(--cd-radius-pill);
  font-size: 12px;
  font-weight: 600;
  line-height: 1.4;
  white-space: nowrap;
}
.resource-status-badge--active {
  background: var(--cd-status-soft);
  color: var(--cd-status-strong);
  border: 1px solid var(--cd-status-border);
}
.resource-status-badge--danger {
  background: #fdeceb;
  color: var(--cd-danger);
  border: 1px solid rgb(179 66 62 / 26%);
}
.resource-status-badge--muted {
  background: var(--cd-surface-subtle);
  color: var(--cd-text-secondary);
  border: 1px solid var(--cd-border);
}
.resource-graph-subbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 12px;
}
.resource-graph-subbar-right {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}
.resource-graph-subbar .segmented-control button {
  min-height: 44px;
}
.resource-relations-view {
  display: grid;
  gap: 20px;
}
.resource-relation-section {
  display: grid;
  gap: 12px;
}
.resource-relation-section-head {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}
.resource-relation-section-head h3 {
  margin: 0;
  font-size: 16px;
  color: var(--cd-text);
}
.resource-relation-groups {
  display: grid;
  gap: 12px;
}
.resource-relation-group {
  border: 1px solid var(--cd-border);
  border-radius: var(--cd-radius-card);
  background: var(--cd-surface);
  overflow: hidden;
}
.resource-relation-group-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 12px 14px;
  border-bottom: 1px solid var(--cd-border);
  background: var(--cd-surface-subtle);
}
.resource-relation-route {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  min-width: 0;
  color: var(--cd-text);
}
.resource-relation-route strong {
  overflow-wrap: anywhere;
  color: var(--cd-primary);
}
.resource-relation-arrow {
  color: var(--cd-muted);
  font-weight: 700;
}
.resource-relation-counts {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}
.resource-relation-file {
  margin: 0;
  padding: 8px 14px 0;
  color: var(--cd-muted);
  font-size: 12px;
  overflow-wrap: anywhere;
}
.resource-relation-list {
  list-style: none;
  margin: 0;
  padding: 0;
}
.resource-relation-row {
  padding: 11px 14px;
  border-top: 1px solid var(--cd-border);
}
.resource-relation-row:first-child {
  border-top: 0;
}
.resource-relation-main {
  display: grid;
  gap: 4px;
  min-width: 0;
}
.resource-relation-title-line {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.resource-relation-title-line strong {
  font-size: 14px;
  color: var(--cd-text);
  overflow-wrap: anywhere;
}
.resource-relation-sub {
  margin: 0;
  color: var(--cd-muted);
  font-size: 12px;
  overflow-wrap: anywhere;
}
.resource-relations-empty {
  padding: 24px 16px;
  border: 1px dashed var(--cd-border);
  border-radius: var(--cd-radius-base);
  background: var(--cd-surface);
  color: var(--cd-muted);
  text-align: center;
  font-size: 14px;
}
.resource-graph-legend {
  margin: 0 0 8px;
  color: var(--cd-muted);
  font-size: 12px;
}
.resource-svg-group-pill rect {
  fill: var(--cd-primary-soft);
  stroke: var(--cd-border-strong);
  stroke-width: 1;
}
.resource-svg-group-label {
  fill: var(--cd-primary);
  font-size: 12px;
  font-weight: 700;
}
.resource-svg-group-count {
  fill: var(--cd-muted);
  font-size: 11px;
  font-weight: 600;
}
.resource-svg-book rect {
  fill: var(--cd-surface);
  stroke: var(--cd-border-strong);
  stroke-width: 1.25;
}
.resource-svg-book.status-broken rect,
.resource-svg-book.status-revoked rect,
.resource-svg-book.status-removed rect {
  stroke: var(--cd-danger);
  stroke-dasharray: 4 3;
  fill: #fff8f7;
}
.resource-svg-book-title {
  fill: var(--cd-text);
  font-size: 12px;
  font-weight: 700;
}
.resource-svg-book-sub {
  fill: var(--cd-muted);
  font-size: 11px;
}
.resource-svg-hub rect {
  fill: var(--cd-primary);
  stroke: var(--cd-primary);
}
.resource-svg-hub-title {
  fill: var(--cd-on-primary);
  font-size: 14px;
  font-weight: 700;
}
.resource-svg-hub-sub {
  fill: var(--cd-on-primary-muted);
  font-size: 11px;
}
:deep(.resource-edge.status-removed) {
  stroke: var(--cd-danger);
  stroke-dasharray: 5 4;
}
:deep(#resource-arrow-danger path) {
  fill: var(--cd-danger);
}
@media (min-width: 1024px) {
  .resource-masonry :deep(.mobile-card-collection__masonry) { grid-template-columns: minmax(0, 1fr); gap: 8px; }
  .resource-stack-card {
    grid-template-columns: minmax(120px, .8fr) minmax(180px, 1.6fr) minmax(180px, 1fr) auto;
    grid-template-rows: auto;
    align-items: center;
    min-height: 68px;
    padding: 10px 12px;
    border-radius: 6px;
    box-shadow: none;
  }
  .resource-stack-card header { justify-content: flex-start; }
  .resource-stack-copy strong, .resource-stack-copy small,
  .resource-stack-card dd { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .resource-stack-card dl { min-width: 0; }
  .resource-stack-card dl > div { min-width: 0; padding: 6px 8px; }
  .resource-stack-actions { display: flex; justify-content: flex-end; white-space: nowrap; }
  .resource-stack-card--history { grid-template-columns: minmax(140px, .85fr) minmax(200px, 1.5fr) minmax(300px, 1.9fr); grid-template-rows: auto; }
  .resource-history-meta { grid-template-columns: minmax(130px, 1.1fr) minmax(76px, .55fr) minmax(150px, 1.25fr); }
}
@media (max-width: 980px) {
  .resource-history-tools,
  .resource-graph-toolbar { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .resource-history-tools .resource-search-field,
  .resource-graph-toolbar .resource-search-field { grid-column: 1 / -1; }
}
@media (max-width: 767px) {
  .resource-governance-head, .resource-batch-toolbar, .resource-filter-bar, .resource-graph-tools { align-items: stretch; flex-wrap: wrap; }
  .resource-history-tools,
  .resource-graph-toolbar { grid-template-columns: 1fr; }
  .resource-graph-subbar,
  .resource-graph-subbar-right { align-items: stretch; width: 100%; }
  .resource-graph-subbar .segmented-control { width: 100%; }
  .resource-batch-actions { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); width: 100%; }
  .resource-batch-actions button:last-child { grid-column: 1 / -1; }
  .resource-governance-tabs { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 6px; }
  .resource-governance-tabs button { width: 100%; justify-content: center; white-space: normal; }
  .modal-backdrop { padding: 12px; }
  .resource-dialog { width: 100%; max-height: calc(100dvh - 24px); }
  .resource-dialog footer { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; }
  .resource-dialog footer > span { display: none; }
  .resource-scope-control { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); overflow: visible; }
  .resource-scope-control button { min-height: 44px; white-space: normal; }
}
</style>
