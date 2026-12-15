import { describe, expect, it } from 'vitest';
import {
  buildDependencyRelations,
  buildDependencySvgLayout,
  filterImportHistory,
  filterSharedResources,
  importEventDisplayTitle,
  importEventSourceTitleDiff,
  importHistorySourceGroups,
  strengthMatches,
} from './resourceGovernance';

describe('filterSharedResources', () => {
  const resources = [
    {
      asset_id: 1,
      owner_group: { id: 10 },
      category: 'book',
      title: '基督是一切',
      original_name: '基督是一切-江守道.pdf',
      imported: false,
      updated_at: '2026-08-20T00:00:00Z',
    },
    {
      asset_id: 2,
      owner_group: { id: 20 },
      category: 'video',
      title: '圣经救赎史剧综览',
      original_name: 'overview.mp4',
      imported: true,
      updated_at: '2026-08-26T00:00:00Z',
    },
  ];

  it('filters by owner, category, update date, and import status', () => {
    expect(filterSharedResources(resources, { ownerGroupID: 20 })).toEqual([resources[1]]);
    expect(filterSharedResources(resources, { category: 'book' })).toEqual([resources[0]]);
    expect(filterSharedResources(resources, { updatedFrom: '2026-08-25' })).toEqual([resources[1]]);
    expect(filterSharedResources(resources, { status: 'available' })).toEqual([resources[0]]);
    expect(filterSharedResources(resources, { status: 'imported' })).toEqual([resources[1]]);
  });

  it('filters by keyword and imported asset kind', () => {
    expect(filterSharedResources(resources, { keyword: '江守道' })).toEqual([resources[0]]);
    expect(filterSharedResources([{ ...resources[0], asset_kind: 'imported' }], { status: 'imported' })).toEqual([
      { ...resources[0], asset_kind: 'imported' },
    ]);
  });

  it('filters dynamic ministry attachment categories by the unified attachment category', () => {
    const attachment = { ...resources[0], category: 'ministry-2', title: '小组进展截图' };
    expect(filterSharedResources([attachment], { category: 'ministry_attachment' })).toEqual([attachment]);
    expect(filterSharedResources([attachment], { keyword: 'ministry-2' })).toEqual([attachment]);
  });
});

describe('strengthMatches', () => {
  it('uses the documented weak, medium, and strong bands', () => {
    expect(strengthMatches(2, 'weak')).toBe(true);
    expect(strengthMatches(3, 'weak')).toBe(false);
    expect(strengthMatches(5, 'medium')).toBe(true);
    expect(strengthMatches(6, 'strong')).toBe(true);
    expect(strengthMatches(1, 'all')).toBe(true);
  });
});

describe('import history helpers', () => {
  const history = [
    {
      id: 101,
      target_group_id: 23,
      target_group_name: 'CQ_生命4',
      imported_asset_id: 1316,
      imported_asset_title: '谦卑内在生活 （每日灵修内容）',
      imported_original_name: 'M3-0G101_谦卑内在生活.pdf',
      imported_category: 'book',
      source_asset_id: 905,
      source_group_id: 19,
      source_group_name: 'CQ_生命3',
      source_asset_title: 'M3-0G101_谦卑内在生活',
      source_original_name: 'M3-0G101_谦卑内在生活.pdf',
      source_category: 'book',
      event_type: 'imported',
      actor_user_id: 2,
      actor_name: '合聪',
      created_at: '2026-09-30T14:38:00Z',
    },
    {
      id: 102,
      target_group_id: 23,
      target_group_name: 'CQ_生命4',
      imported_asset_id: 1400,
      imported_asset_title: '罗马书讲义',
      imported_original_name: 'romans.pdf',
      imported_category: 'handout',
      source_asset_id: 800,
      source_group_id: 13,
      source_group_name: 'CQ_真理2',
      source_asset_title: '罗马书讲义',
      source_original_name: 'romans.pdf',
      source_category: 'handout',
      event_type: 'removed',
      actor_user_id: 3,
      actor_name: '嘉慧',
      created_at: '2026-10-02T08:00:00Z',
    },
  ];

  it('filters import history by book title, filename, source group, asset ID, and event type', () => {
    expect(filterImportHistory(history, { keyword: '谦卑' })).toEqual([history[0]]);
    expect(filterImportHistory(history, { keyword: 'M3-0G101 CQ_生命3' })).toEqual([history[0]]);
    expect(filterImportHistory(history, { keyword: '#905' })).toEqual([history[0]]);
    expect(filterImportHistory(history, { sourceGroupID: '13' })).toEqual([history[1]]);
    expect(filterImportHistory(history, { eventType: 'removed' })).toEqual([history[1]]);
  });

  it('derives display titles, rename diff, and unique source groups cleanly including legacy rows', () => {
    expect(importEventDisplayTitle(history[0])).toBe('谦卑内在生活 （每日灵修内容）');
    expect(importEventSourceTitleDiff(history[0])).toBe('M3-0G101_谦卑内在生活');
    expect(importEventSourceTitleDiff(history[1])).toBe('');
    expect(importEventDisplayTitle({ id: 9, imported_asset_id: 55, source_asset_id: 44 })).toBe('资源 #55');
    expect(importHistorySourceGroups(history)).toEqual([
      { id: 19, name: 'CQ_生命3' },
      { id: 13, name: 'CQ_真理2' },
    ]);
  });
});

describe('dependency relation and svg layout helpers', () => {
  const sampleGraph = {
    scope_group_id: 19,
    scope_group_name: 'CQ_生命3',
    nodes: [
      { id: 'group:19', kind: 'group', label: 'CQ_生命3', group_id: 19 },
      { id: 'group:13', kind: 'group', label: 'CQ_真理2', group_id: 13 },
      { id: 'group:23', kind: 'group', label: 'CQ_生命4', group_id: 23 },
      { id: 'group:12', kind: 'group', label: 'CQ_真理1', group_id: 12 },
      { id: 'asset:88', kind: 'asset', label: '旧约导论', type: 'book', group_id: 13, asset_id: 88 },
      { id: 'asset:188', kind: 'asset', label: '旧约导论', type: 'book', group_id: 19, asset_id: 188 },
      { id: 'asset:905', kind: 'asset', label: 'M3-0G101_谦卑内在生活', type: 'book', group_id: 19, asset_id: 905 },
      { id: 'asset:1316', kind: 'asset', label: '谦卑内在生活 （每日灵修内容）', type: 'book', group_id: 23, asset_id: 1316 },
      { id: 'asset:1426', kind: 'asset', label: 'M3-0G101_谦卑内在生活', type: 'passage', group_id: 19, asset_id: 1426 },
      { id: 'asset:1438', kind: 'asset', label: 'M3-0G101_谦卑内在生活', type: 'passage', group_id: 12, asset_id: 1438 },
    ],
    edges: [
      {
        id: 'dependency:1',
        source: 'asset:88',
        target: 'asset:188',
        source_group_id: 13,
        source_group_name: 'CQ_真理2',
        target_group_id: 19,
        target_group_name: 'CQ_生命3',
        source_asset_id: 88,
        source_asset_title: '旧约导论',
        source_original_name: 'ot.pdf',
        target_asset_id: 188,
        target_asset_title: '旧约导论',
        target_original_name: 'ot.pdf',
        category: 'book',
        strength: 1,
        status: 'active',
      },
      {
        id: 'dependency:487',
        source: 'asset:905',
        target: 'asset:1316',
        source_group_id: 19,
        source_group_name: 'CQ_生命3',
        target_group_id: 23,
        target_group_name: 'CQ_生命4',
        source_asset_id: 905,
        source_asset_title: 'M3-0G101_谦卑内在生活',
        source_original_name: 'M3-0G101_谦卑内在生活.pdf',
        target_asset_id: 1316,
        target_asset_title: '谦卑内在生活 （每日灵修内容）',
        target_original_name: 'M3-0G101_谦卑内在生活.pdf',
        category: 'book',
        strength: 2,
        status: 'removed',
      },
      {
        id: 'dependency:515',
        source: 'asset:1426',
        target: 'asset:1438',
        source_group_id: 19,
        source_group_name: 'CQ_生命3',
        target_group_id: 12,
        target_group_name: 'CQ_真理1',
        source_asset_id: 1426,
        source_asset_title: 'M3-0G101_谦卑内在生活',
        source_original_name: 'M3-0G101_谦卑内在生活.pdf',
        target_asset_id: 1438,
        target_asset_title: 'M3-0G101_谦卑内在生活',
        target_original_name: 'M3-0G101_谦卑内在生活.pdf',
        category: 'passage',
        strength: 1,
        status: 'active',
      },
    ],
  };

  it('groups incoming imports by source group and outgoing imports by book, supporting search and status filters', () => {
    const all = buildDependencyRelations(sampleGraph, 19);
    expect(all.scopeGroupName).toBe('CQ_生命3');
    expect(all.incomingByGroup).toHaveLength(1);
    expect(all.incomingByGroup[0].groupName).toBe('CQ_真理2');
    expect(all.outgoingByAsset).toHaveLength(2);
    expect(all.metrics).toEqual({
      total: 3,
      incomingCount: 1,
      outgoingCount: 2,
      sourceGroupCount: 1,
      targetGroupCount: 2,
      activeCount: 2,
      abnormalCount: 1,
    });

    const filtered = buildDependencyRelations(sampleGraph, 19, {
      keyword: '谦卑',
      direction: 'outgoing',
      status: 'abnormal',
    });
    expect(filtered.edges).toHaveLength(1);
    expect(filtered.edges[0].targetGroupName).toBe('CQ_生命4');
    expect(filtered.edges[0].renamed).toBe(true);
  });

  it('falls back to graph nodes when legacy edges omit enriched fields and works without Array.prototype.at', () => {
    const originalAt = Array.prototype.at;
    // Simulate iOS 15.0-15.3 Safari lacking Array.prototype.at.
    Object.defineProperty(Array.prototype, 'at', { value: undefined, configurable: true, writable: true });
    try {
      const legacyGraph = {
        nodes: sampleGraph.nodes,
        edges: [
          {
            id: 'dependency:487',
            source: 'asset:905',
            target: 'asset:1316',
            source_group_id: 19,
            target_group_id: 23,
            strength: 1,
            status: 'removed',
          },
        ],
      };
      const relations = buildDependencyRelations(legacyGraph, 23);
      expect(relations.incomingByGroup).toHaveLength(1);
      expect(relations.incomingByGroup[0].groupName).toBe('CQ_生命3');
      expect(relations.incomingByGroup[0].items[0].targetAssetTitle).toBe('谦卑内在生活 （每日灵修内容）');

      const layout = buildDependencySvgLayout(buildDependencyRelations(sampleGraph, 19));
      expect(layout.hub?.label).toBe('CQ_生命3');
      expect(layout.width).toBeGreaterThan(700);
      expect(layout.height).toBeGreaterThanOrEqual(240);
      expect(layout.links).toHaveLength(3);
    } finally {
      Object.defineProperty(Array.prototype, 'at', { value: originalAt, configurable: true, writable: true });
    }
  });
});
