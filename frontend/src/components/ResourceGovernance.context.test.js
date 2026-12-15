import { createPinia } from 'pinia';
import { createSSRApp } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { beforeEach, expect, it, vi } from 'vitest';
import ResourceGovernance from './ResourceGovernance.vue';
import { useAppStateStore } from '../stores/appState';
const { api, toast, confirmDialog } = vi.hoisted(() => ({ api: vi.fn(), toast: vi.fn(), confirmDialog: vi.fn() }));
vi.mock('../legacy-app', () => ({ api, toast, loadAdminData: vi.fn(), reloadApp: vi.fn() }));
vi.mock('../ui/dialog', () => ({ confirmDialog, promptDialog: vi.fn() }));
beforeEach(() => { vi.resetAllMocks(); api.mockResolvedValue({}); });
async function withGovernance(check) {
  const pinia = createPinia();
  const app = useAppStateStore(pinia);
  app.user = { id: 1 }; app.currentGroupID = 1;
  const component = { ...ResourceGovernance, async setup(props, context) {
    const state = ResourceGovernance.setup(props, context);
    await check(state, app);
    return state;
  } };
  await renderToString(createSSRApp(component).use(pinia));
}
it('ignores governance data arriving after a group switch and clears old import selections', async () => {
  await withGovernance(async (state, app) => {
    const pending = [];
    api.mockImplementation(path => {
      if (app.currentGroupID === 1) return new Promise(resolve => pending.push({ path, resolve }));
      if (path.endsWith('shared-resources')) return Promise.resolve({ resources: [{ asset_id: 22 }] });
      return Promise.resolve({});
    });
    state.selectedSharedAssetIDs.value = [11];
    await state.openImport({ asset_id: 11 });
    const previous = state.loadGovernance();
    app.currentGroupID = 2;
    await state.loadGovernance();
    for (const { path, resolve } of pending) resolve(path.endsWith('shared-resources') ? { resources: [{ asset_id: 11 }] } : {});
    await previous;
    expect(state.sharedResources.value).toEqual([{ asset_id: 22 }]);
    expect(state.importDialog.value).toBeNull();
    expect(state.selectedSharedAssetIDs.value).toEqual([]);
    await state.confirmImport();
    expect(api.mock.calls.some(([path]) => path === '/admin/resource-imports')).toBe(false);
  });
});
it('keeps only the latest graph filters and clears a failed graph with a local message', async () => {
  await withGovernance(async state => {
    let finish; api.mockImplementationOnce(() => new Promise(resolve => { finish = resolve; }));
    const old = state.loadGraph();
    state.depthFilter.value = 1;
    api.mockResolvedValue({ nodes: [{ id: 'latest', kind: 'group' }], edges: [] });
    await state.loadGraph();
    finish({ nodes: [{ id: 'old', kind: 'group' }], edges: [] }); await old;
    expect(state.graph.value.nodes[0].id).toBe('latest');
    api.mockRejectedValueOnce(new Error('graph_failed'));
    await state.loadGraph();
    expect(state.graph.value.nodes).toEqual([]);
    expect(toast).toHaveBeenCalledWith('graph_failed');
  });
});
it('does not send an old group removal after a delayed confirmation', async () => {
  await withGovernance(async (state, app) => {
    let confirm; confirmDialog.mockReturnValue(new Promise(resolve => { confirm = resolve; }));
    const operation = state.removeImport({ id: 11, title: 'Old group asset' });
    app.currentGroupID = 2;
    confirm(true); await operation;
    expect(api.mock.calls.some(([, options]) => options?.method === 'DELETE')).toBe(false);
  });
});
it('does not reopen an old share dialog after switching groups', async () => {
  await withGovernance(async (state, app) => {
    let finish; api.mockImplementationOnce(() => new Promise(resolve => { finish = resolve; }));
    const operation = state.openShare({ id: 11 });
    app.currentGroupID = 2;
    finish({ sharing: { scope: 'private' } }); await operation;
    expect(state.shareDialog.value).toBeNull();
  });
});

it("searches import history by book name, ignores stale responses, and resets filters on group switch", async () => {
  await withGovernance(async (state, app) => {
    let finishFirst;
    api.mockImplementationOnce(() => new Promise(resolve => { finishFirst = resolve; }));
    state.historySearch.value = "谦卑";
    const first = state.loadHistory();
    expect(api).toHaveBeenCalledWith("/admin/resource-import-history?q=%E8%B0%A6%E5%8D%91");

    api.mockResolvedValueOnce({
      events: [{
        id: 2,
        event_type: "imported",
        imported_asset_id: 1438,
        source_asset_id: 1426,
        imported_asset_title: "M3-0G101_谦卑内在生活",
        source_group_id: 19,
        source_group_name: "CQ_生命3",
      }],
    });
    state.historySearch.value = "内在生活";
    await state.loadHistory();
    finishFirst({ events: [{ id: 1, imported_asset_title: "旧搜索结果" }] });
    await first;
    expect(state.historyItems.value.map(item => item.id)).toEqual([2]);
    expect(state.historyServerQuery.value).toBe("内在生活");

    state.historySourceGroupFilter.value = "19";
    state.historyEventFilter.value = "imported";
    state.graphSearch.value = "谦卑";
    state.graphDirectionFilter.value = "incoming";
    state.graphStatusFilter.value = "abnormal";
    app.currentGroupID = 2;
    expect(state.historySearch.value).toBe("");
    expect(state.historyServerQuery.value).toBe("");
    expect(state.historySourceGroupFilter.value).toBe("");
    expect(state.historyEventFilter.value).toBe("all");
    expect(state.graphSearch.value).toBe("");
    expect(state.graphDirectionFilter.value).toBe("all");
    expect(state.graphStatusFilter.value).toBe("all");
  });
});

it("renders enriched import history and dependency relation/svg views without Array.prototype.at", async () => {
  const originalAt = Array.prototype.at;
  // Verify iOS 15.0-15.3 Safari runtime compatibility without Array.prototype.at.
  delete Array.prototype.at;
  try {
    const renderWithState = async (mutate) => {
      const pinia = createPinia();
      const app = useAppStateStore(pinia);
      app.user = { id: 1 };
      app.currentGroupID = 12;
      const component = {
        ...ResourceGovernance,
        async setup(props, context) {
          const state = ResourceGovernance.setup(props, context);
          await mutate(state);
          return state;
        },
      };
      return renderToString(createSSRApp(component).use(pinia));
    };

    const historyHtml = await renderWithState((state) => {
      state.activeView.value = "history";
      state.historyItems.value = [{
        id: 515,
        event_type: "imported",
        imported_asset_id: 1316,
        imported_asset_title: "谦卑内在生活 （每日灵修内容）",
        imported_original_name: "M3-0G101_谦卑内在生活.pdf",
        imported_category: "book",
        source_asset_id: 905,
        source_asset_title: "M3-0G101_谦卑内在生活",
        source_group_id: 19,
        source_group_name: "CQ_生命3",
        actor_user_id: 3,
        actor_name: "cq",
        created_at: "2026-09-30T14:38:00Z",
      }];
    });
    expect(historyHtml).toContain("谦卑内在生活 （每日灵修内容）");
    expect(historyHtml).toContain("原书名：M3-0G101_谦卑内在生活");
    expect(historyHtml).toContain("M3-0G101_谦卑内在生活.pdf");
    expect(historyHtml).toContain("CQ_生命3");

    const sampleGraph = {
      scope_group_id: 12,
      scope_group_name: "CQ_真理1",
      nodes: [
        { id: "group:12", kind: "group", label: "CQ_真理1", group_id: 12 },
        { id: "group:19", kind: "group", label: "CQ_生命3", group_id: 19 },
        { id: "group:21", kind: "group", label: "CQ", group_id: 21 },
      ],
      edges: [
        {
          id: "dep:515",
          source_group_id: 19,
          source_group_name: "CQ_生命3",
          target_group_id: 12,
          target_group_name: "CQ_真理1",
          source_asset_id: 1426,
          source_asset_title: "M3-0G101_谦卑内在生活",
          target_asset_id: 1438,
          target_asset_title: "M3-0G101_谦卑内在生活",
          target_original_name: "M3-0G101_谦卑内在生活.pdf",
          category: "passage",
          status: "active",
          strength: "weak",
        },
        {
          id: "dep:520",
          source_group_id: 12,
          source_group_name: "CQ_真理1",
          target_group_id: 21,
          target_group_name: "CQ",
          source_asset_id: 2001,
          source_asset_title: "罗马书研经讲义",
          target_asset_id: 2002,
          target_asset_title: "罗马书研经讲义（复习）",
          category: "handout",
          status: "removed",
          strength: "medium",
        },
      ],
      metrics: {},
    };

    const relationsHtml = await renderWithState((state) => {
      state.activeView.value = "graph";
      state.graphViewMode.value = "relations";
      state.graph.value = sampleGraph;
    });
    expect(relationsHtml).toContain("本组导入的书籍（按来源小组）");
    expect(relationsHtml).toContain("CQ_生命3");
    expect(relationsHtml).toContain("M3-0G101_谦卑内在生活");
    expect(relationsHtml).toContain("本组被其他小组导入的书籍（按书籍）");
    expect(relationsHtml).toContain("罗马书研经讲义");
    expect(relationsHtml).toContain("对方名称：罗马书研经讲义（复习）");

    const svgHtml = await renderWithState((state) => {
      state.activeView.value = "graph";
      state.graphViewMode.value = "svg";
      state.graph.value = sampleGraph;
    });
    expect(svgHtml).toContain("resource-svg-hub");
    expect(svgHtml).toContain("CQ_真理1");
    expect(svgHtml).toContain("CQ_生命3");
    expect(svgHtml).toContain("M3-0G101_谦卑内在生活");
  } finally {
    Array.prototype.at = originalAt;
  }
});
