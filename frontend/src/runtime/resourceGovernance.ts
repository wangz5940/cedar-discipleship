import { normalizeResourceCategory } from './resources';

export type SharedResourceFilter = {
  ownerGroupID?: number | string;
  category?: string;
  keyword?: string;
  updatedFrom?: string;
  status?: 'all' | 'available' | 'imported' | string;
};

export type SharedResourceLike = {
  owner_group?: { id?: number };
  category?: string;
  title?: string;
  original_name?: string;
  filename?: string;
  asset_kind?: string;
  imported?: boolean;
  updated_at?: string;
};

export type ImportHistoryItemLike = {
  id: number;
  target_group_id?: number;
  target_group_name?: string;
  imported_asset_id?: number;
  imported_asset_title?: string;
  imported_original_name?: string;
  imported_category?: string;
  source_asset_id?: number;
  source_group_id?: number;
  source_group_name?: string;
  source_asset_title?: string;
  source_original_name?: string;
  source_category?: string;
  event_type?: string;
  actor_user_id?: number;
  actor_name?: string;
  detail?: string;
  created_at?: string;
};

export type ImportHistoryFilter = {
  keyword?: string;
  sourceGroupID?: number | string;
  eventType?: 'all' | 'imported' | 'removed' | string;
};

export type DependencyNodeLike = {
  id: string;
  kind: string;
  label: string;
  type?: string;
  group_id?: number;
  asset_id?: number;
};

export type DependencyEdgeLike = {
  id: string;
  source: string;
  target: string;
  source_group_id?: number;
  source_group_name?: string;
  target_group_id?: number;
  target_group_name?: string;
  source_asset_id?: number;
  source_asset_title?: string;
  source_original_name?: string;
  target_asset_id?: number;
  target_asset_title?: string;
  target_original_name?: string;
  category?: string;
  strength?: number;
  status?: string;
  updated_at?: string;
};

export type DependencyGraphLike = {
  scope_group_id?: number;
  scope_group_name?: string;
  nodes?: DependencyNodeLike[];
  edges?: DependencyEdgeLike[];
  metrics?: {
    imports?: number;
    dependents?: number;
    max_depth?: number;
    broken_references?: number;
  };
};

export type DependencyRelationFilter = {
  keyword?: string;
  direction?: 'all' | 'incoming' | 'outgoing' | string;
  status?: 'all' | 'active' | 'abnormal' | string;
};

export type NormalizedDependencyEdge = {
  id: string;
  sourceGroupID: number;
  sourceGroupName: string;
  targetGroupID: number;
  targetGroupName: string;
  sourceAssetID: number;
  sourceAssetTitle: string;
  sourceOriginalName: string;
  targetAssetID: number;
  targetAssetTitle: string;
  targetOriginalName: string;
  category: string;
  strength: number;
  status: string;
  active: boolean;
  direction: 'incoming' | 'outgoing' | 'internal';
  renamed: boolean;
  updatedAt: string;
};

export type IncomingGroupRelation = {
  groupID: number;
  groupName: string;
  totalCount: number;
  activeCount: number;
  abnormalCount: number;
  items: NormalizedDependencyEdge[];
};

export type OutgoingAssetRelation = {
  assetID: number;
  title: string;
  originalName: string;
  category: string;
  totalCount: number;
  activeCount: number;
  abnormalCount: number;
  items: NormalizedDependencyEdge[];
};

export type OutgoingGroupRelation = {
  groupID: number;
  groupName: string;
  totalCount: number;
  activeCount: number;
  abnormalCount: number;
  items: NormalizedDependencyEdge[];
};

export type DependencyRelationView = {
  scopeGroupID: number;
  scopeGroupName: string;
  edges: NormalizedDependencyEdge[];
  incomingEdges: NormalizedDependencyEdge[];
  outgoingEdges: NormalizedDependencyEdge[];
  incomingByGroup: IncomingGroupRelation[];
  outgoingByAsset: OutgoingAssetRelation[];
  outgoingByGroup: OutgoingGroupRelation[];
  metrics: {
    total: number;
    incomingCount: number;
    outgoingCount: number;
    sourceGroupCount: number;
    targetGroupCount: number;
    activeCount: number;
    abnormalCount: number;
  };
};

export type DependencySvgHeader = {
  id: string;
  x: number;
  y: number;
  width: number;
  height: number;
  label: string;
  countText: string;
  side: 'incoming' | 'outgoing';
};

export type DependencySvgBox = {
  id: string;
  x: number;
  y: number;
  width: number;
  height: number;
  title: string;
  subtitle: string;
  tooltip: string;
  status: string;
  side: 'incoming' | 'outgoing';
};

export type DependencySvgLink = {
  id: string;
  path: string;
  status: string;
  tooltip: string;
};

export type DependencySvgLayout = {
  width: number;
  height: number;
  hub: {
    x: number;
    y: number;
    width: number;
    height: number;
    label: string;
    subtitle: string;
  } | null;
  headers: DependencySvgHeader[];
  boxes: DependencySvgBox[];
  links: DependencySvgLink[];
};

function normalizedText(value: unknown): string {
  return String(value || '').toLowerCase().replace(/\s+/g, ' ').trim();
}

function searchTokens(keyword: unknown): string[] {
  const cleaned = normalizedText(keyword);
  if (!cleaned) return [];
  return cleaned.split(' ').filter(Boolean);
}

function matchesAllTokens(searchable: string, tokens: string[]): boolean {
  for (let i = 0; i < tokens.length; i += 1) {
    const token = tokens[i];
    const bare = token.charAt(0) === '#' ? token.slice(1) : token;
    if (!searchable.includes(token) && (!bare || !searchable.includes(bare))) {
      return false;
    }
  }
  return true;
}

function parseNodeAssetID(nodeID: string): number {
  const match = /^asset:(\d+)$/.exec(String(nodeID || ''));
  return match ? Number(match[1]) : 0;
}

export function truncateGraphLabel(value: string, maxChars: number): string {
  const text = String(value || '').trim();
  const chars = Array.from(text);
  if (chars.length <= maxChars) return text;
  if (maxChars <= 1) return chars.slice(0, maxChars).join('');
  return `${chars.slice(0, maxChars - 1).join('')}…`;
}

export function dependencyStatusLabel(status?: string): string {
  const labels: Record<string, string> = {
    active: '有效',
    broken: '失效',
    revoked: '已撤销',
    removed: '已移除',
  };
  return labels[String(status || '')] || String(status || '未知');
}

export function filterSharedResources<T extends SharedResourceLike>(
  items: T[],
  filter: SharedResourceFilter,
): T[] {
  const keyword = normalizedText(filter.keyword);
  return items.filter((item) => {
    const imported = Boolean(item.imported || item.asset_kind === 'imported');
    const category = normalizeResourceCategory(item.category);
    const searchable = normalizedText([
      item.title,
      item.original_name,
      item.filename,
      item.category,
      category,
    ].filter(Boolean).join(' '));
    if (filter.ownerGroupID && Number(item.owner_group?.id) !== Number(filter.ownerGroupID)) return false;
    if (filter.category && category !== normalizeResourceCategory(filter.category)) return false;
    if (filter.status === 'imported' && !imported) return false;
    if (filter.status === 'available' && imported) return false;
    if (filter.updatedFrom && String(item.updated_at || '').slice(0, 10) < filter.updatedFrom) return false;
    if (keyword && !searchable.includes(keyword)) return false;
    return true;
  });
}

export function strengthMatches(value: number, filter: string): boolean {
  switch (filter) {
    case 'weak':
      return value >= 1 && value <= 2;
    case 'medium':
      return value >= 3 && value <= 5;
    case 'strong':
      return value >= 6;
    default:
      return true;
  }
}

export function importEventTypeLabel(eventType?: string): string {
  if (eventType === 'imported') return '已导入';
  if (eventType === 'removed') return '已移除';
  return String(eventType || '未知');
}

export function importEventDisplayTitle(item: ImportHistoryItemLike): string {
  const candidates = [
    item.imported_asset_title,
    item.source_asset_title,
    item.imported_original_name,
    item.source_original_name,
  ];
  for (let i = 0; i < candidates.length; i += 1) {
    const text = String(candidates[i] || '').trim();
    if (text) return text;
  }
  if (item.imported_asset_id) return `资源 #${item.imported_asset_id}`;
  if (item.source_asset_id) return `资源 #${item.source_asset_id}`;
  return '未命名资源';
}

export function importEventSourceTitleDiff(item: ImportHistoryItemLike): string {
  const importedTitle = String(item.imported_asset_title || '').trim();
  const sourceTitle = String(item.source_asset_title || '').trim();
  if (!importedTitle || !sourceTitle || importedTitle === sourceTitle) return '';
  return sourceTitle;
}

export function importEventFileName(item: ImportHistoryItemLike): string {
  return String(item.imported_original_name || item.source_original_name || '').trim();
}

export function importEventCategory(item: ImportHistoryItemLike): string {
  return normalizeResourceCategory(item.imported_category || item.source_category || '');
}

export function importHistorySourceGroups(items: ImportHistoryItemLike[]): Array<{ id: number; name: string }> {
  const map = new Map<number, string>();
  for (let i = 0; i < items.length; i += 1) {
    const item = items[i];
    const id = Number(item.source_group_id || 0);
    const name = String(item.source_group_name || '').trim();
    if (id > 0 && name && !map.has(id)) {
      map.set(id, name);
    }
  }
  return Array.from(map.entries())
    .map(([id, name]) => ({ id, name }))
    .sort((a, b) => a.name.localeCompare(b.name, 'zh-CN'));
}

export function filterImportHistory<T extends ImportHistoryItemLike>(
  items: T[],
  filter: ImportHistoryFilter = {},
): T[] {
  const tokens = searchTokens(filter.keyword);
  const sourceGroupID = Number(filter.sourceGroupID || 0);
  const eventType = String(filter.eventType || 'all');
  return items.filter((item) => {
    if (sourceGroupID > 0 && Number(item.source_group_id || 0) !== sourceGroupID) {
      return false;
    }
    if (eventType && eventType !== 'all' && String(item.event_type || '') !== eventType) {
      return false;
    }
    if (tokens.length > 0) {
      const searchable = normalizedText([
        item.imported_asset_title,
        item.source_asset_title,
        item.imported_original_name,
        item.source_original_name,
        item.source_group_name,
        item.target_group_name,
        item.actor_name,
        item.imported_category,
        item.source_category,
        item.event_type,
        importEventTypeLabel(item.event_type),
        item.source_asset_id ? `#${item.source_asset_id} ${item.source_asset_id}` : '',
        item.imported_asset_id ? `#${item.imported_asset_id} ${item.imported_asset_id}` : '',
      ].filter(Boolean).join(' '));
      if (!matchesAllTokens(searchable, tokens)) {
        return false;
      }
    }
    return true;
  });
}

export function buildDependencyRelations(
  graph: DependencyGraphLike | null | undefined,
  fallbackScopeGroupID = 0,
  filter: DependencyRelationFilter = {},
): DependencyRelationView {
  const nodes = Array.isArray(graph?.nodes) ? graph.nodes : [];
  const rawEdges = Array.isArray(graph?.edges) ? graph.edges : [];
  const nodeByID = new Map<string, DependencyNodeLike>();
  const groupNameByID = new Map<number, string>();
  for (let i = 0; i < nodes.length; i += 1) {
    const node = nodes[i];
    nodeByID.set(node.id, node);
    if (node.kind === 'group' && Number(node.group_id) > 0 && node.label) {
      groupNameByID.set(Number(node.group_id), node.label);
    }
  }

  const scopeGroupID = Number(graph?.scope_group_id || fallbackScopeGroupID || 0);
  const scopeGroupName = String(
    graph?.scope_group_name
    || groupNameByID.get(scopeGroupID)
    || (scopeGroupID > 0 ? `小组 #${scopeGroupID}` : '当前小组'),
  );

  const tokens = searchTokens(filter.keyword);
  const directionFilter = String(filter.direction || 'all');
  const statusFilter = String(filter.status || 'all');

  const normalizedEdges: NormalizedDependencyEdge[] = [];
  for (let i = 0; i < rawEdges.length; i += 1) {
    const edge = rawEdges[i];
    const sourceNode = nodeByID.get(edge.source);
    const targetNode = nodeByID.get(edge.target);
    const sourceGroupID = Number(edge.source_group_id || sourceNode?.group_id || 0);
    const targetGroupID = Number(edge.target_group_id || targetNode?.group_id || 0);
    const sourceAssetID = Number(edge.source_asset_id || sourceNode?.asset_id || parseNodeAssetID(edge.source));
    const targetAssetID = Number(edge.target_asset_id || targetNode?.asset_id || parseNodeAssetID(edge.target));
    const sourceGroupName = String(
      edge.source_group_name
      || groupNameByID.get(sourceGroupID)
      || (sourceGroupID > 0 ? `小组 #${sourceGroupID}` : '未知小组'),
    );
    const targetGroupName = String(
      edge.target_group_name
      || groupNameByID.get(targetGroupID)
      || (targetGroupID > 0 ? `小组 #${targetGroupID}` : '未知小组'),
    );
    const sourceAssetTitle = String(
      edge.source_asset_title
      || sourceNode?.label
      || edge.source_original_name
      || (sourceAssetID > 0 ? `资源 #${sourceAssetID}` : '未命名资源'),
    ).trim();
    const targetAssetTitle = String(
      edge.target_asset_title
      || targetNode?.label
      || edge.target_original_name
      || sourceAssetTitle,
    ).trim();
    const sourceOriginalName = String(edge.source_original_name || '').trim();
    const targetOriginalName = String(edge.target_original_name || '').trim();
    const category = normalizeResourceCategory(edge.category || targetNode?.type || sourceNode?.type || '');
    const status = String(edge.status || 'active');
    const active = status === 'active';

    let direction: 'incoming' | 'outgoing' | 'internal' = 'incoming';
    if (scopeGroupID > 0) {
      if (targetGroupID === scopeGroupID && sourceGroupID !== scopeGroupID) {
        direction = 'incoming';
      } else if (sourceGroupID === scopeGroupID && targetGroupID !== scopeGroupID) {
        direction = 'outgoing';
      } else if (sourceGroupID === scopeGroupID && targetGroupID === scopeGroupID) {
        direction = 'internal';
      }
    }

    if (directionFilter === 'incoming' && direction !== 'incoming') continue;
    if (directionFilter === 'outgoing' && direction !== 'outgoing') continue;
    if (statusFilter === 'active' && !active) continue;
    if (statusFilter === 'abnormal' && active) continue;

    if (tokens.length > 0) {
      const searchable = normalizedText([
        sourceAssetTitle,
        targetAssetTitle,
        sourceOriginalName,
        targetOriginalName,
        sourceGroupName,
        targetGroupName,
        category,
        status,
        dependencyStatusLabel(status),
        sourceAssetID ? `#${sourceAssetID} ${sourceAssetID}` : '',
        targetAssetID ? `#${targetAssetID} ${targetAssetID}` : '',
      ].filter(Boolean).join(' '));
      if (!matchesAllTokens(searchable, tokens)) continue;
    }

    normalizedEdges.push({
      id: edge.id,
      sourceGroupID,
      sourceGroupName,
      targetGroupID,
      targetGroupName,
      sourceAssetID,
      sourceAssetTitle,
      sourceOriginalName,
      targetAssetID,
      targetAssetTitle,
      targetOriginalName,
      category,
      strength: Number(edge.strength || 1),
      status,
      active,
      direction,
      renamed: Boolean(sourceAssetTitle && targetAssetTitle && sourceAssetTitle !== targetAssetTitle),
      updatedAt: String(edge.updated_at || ''),
    });
  }

  const incomingEdges = normalizedEdges.filter((edge) => edge.direction === 'incoming' || edge.direction === 'internal');
  const outgoingEdges = normalizedEdges.filter((edge) => edge.direction === 'outgoing');

  const incomingGroupMap = new Map<number, IncomingGroupRelation>();
  for (let i = 0; i < incomingEdges.length; i += 1) {
    const edge = incomingEdges[i];
    let group = incomingGroupMap.get(edge.sourceGroupID);
    if (!group) {
      group = {
        groupID: edge.sourceGroupID,
        groupName: edge.sourceGroupName,
        totalCount: 0,
        activeCount: 0,
        abnormalCount: 0,
        items: [],
      };
      incomingGroupMap.set(edge.sourceGroupID, group);
    }
    group.totalCount += 1;
    if (edge.active) group.activeCount += 1;
    else group.abnormalCount += 1;
    group.items.push(edge);
  }
  const incomingByGroup = Array.from(incomingGroupMap.values())
    .map((group) => ({
      ...group,
      items: group.items.slice().sort((a, b) => {
        if (a.active !== b.active) return a.active ? -1 : 1;
        const titleCmp = a.targetAssetTitle.localeCompare(b.targetAssetTitle, 'zh-CN');
        if (titleCmp !== 0) return titleCmp;
        return a.targetAssetID - b.targetAssetID;
      }),
    }))
    .sort((a, b) => {
      if (b.activeCount !== a.activeCount) return b.activeCount - a.activeCount;
      if (b.totalCount !== a.totalCount) return b.totalCount - a.totalCount;
      return a.groupName.localeCompare(b.groupName, 'zh-CN');
    });

  const outgoingAssetMap = new Map<number, OutgoingAssetRelation>();
  const outgoingGroupMap = new Map<number, OutgoingGroupRelation>();
  for (let i = 0; i < outgoingEdges.length; i += 1) {
    const edge = outgoingEdges[i];
    let asset = outgoingAssetMap.get(edge.sourceAssetID);
    if (!asset) {
      asset = {
        assetID: edge.sourceAssetID,
        title: edge.sourceAssetTitle,
        originalName: edge.sourceOriginalName || edge.targetOriginalName,
        category: edge.category,
        totalCount: 0,
        activeCount: 0,
        abnormalCount: 0,
        items: [],
      };
      outgoingAssetMap.set(edge.sourceAssetID, asset);
    }
    asset.totalCount += 1;
    if (edge.active) asset.activeCount += 1;
    else asset.abnormalCount += 1;
    asset.items.push(edge);

    let targetGroup = outgoingGroupMap.get(edge.targetGroupID);
    if (!targetGroup) {
      targetGroup = {
        groupID: edge.targetGroupID,
        groupName: edge.targetGroupName,
        totalCount: 0,
        activeCount: 0,
        abnormalCount: 0,
        items: [],
      };
      outgoingGroupMap.set(edge.targetGroupID, targetGroup);
    }
    targetGroup.totalCount += 1;
    if (edge.active) targetGroup.activeCount += 1;
    else targetGroup.abnormalCount += 1;
    targetGroup.items.push(edge);
  }

  const outgoingByAsset = Array.from(outgoingAssetMap.values())
    .map((asset) => ({
      ...asset,
      items: asset.items.slice().sort((a, b) => {
        if (a.active !== b.active) return a.active ? -1 : 1;
        const groupCmp = a.targetGroupName.localeCompare(b.targetGroupName, 'zh-CN');
        if (groupCmp !== 0) return groupCmp;
        return a.targetAssetID - b.targetAssetID;
      }),
    }))
    .sort((a, b) => {
      if (b.activeCount !== a.activeCount) return b.activeCount - a.activeCount;
      if (b.totalCount !== a.totalCount) return b.totalCount - a.totalCount;
      return a.title.localeCompare(b.title, 'zh-CN');
    });

  const outgoingByGroup = Array.from(outgoingGroupMap.values())
    .map((group) => ({
      ...group,
      items: group.items.slice().sort((a, b) => {
        if (a.active !== b.active) return a.active ? -1 : 1;
        const titleCmp = a.sourceAssetTitle.localeCompare(b.sourceAssetTitle, 'zh-CN');
        if (titleCmp !== 0) return titleCmp;
        return a.targetAssetID - b.targetAssetID;
      }),
    }))
    .sort((a, b) => {
      if (b.activeCount !== a.activeCount) return b.activeCount - a.activeCount;
      if (b.totalCount !== a.totalCount) return b.totalCount - a.totalCount;
      return a.groupName.localeCompare(b.groupName, 'zh-CN');
    });

  let activeCount = 0;
  let abnormalCount = 0;
  for (let i = 0; i < normalizedEdges.length; i += 1) {
    if (normalizedEdges[i].active) activeCount += 1;
    else abnormalCount += 1;
  }

  return {
    scopeGroupID,
    scopeGroupName,
    edges: normalizedEdges,
    incomingEdges,
    outgoingEdges,
    incomingByGroup,
    outgoingByAsset,
    outgoingByGroup,
    metrics: {
      total: normalizedEdges.length,
      incomingCount: incomingEdges.length,
      outgoingCount: outgoingEdges.length,
      sourceGroupCount: incomingByGroup.length,
      targetGroupCount: outgoingByGroup.length,
      activeCount,
      abnormalCount,
    },
  };
}

export function buildDependencySvgLayout(relations: DependencyRelationView): DependencySvgLayout {
  if (!relations.edges.length) {
    return { width: 720, height: 220, hub: null, headers: [], boxes: [], links: [] };
  }

  const boxWidth = 264;
  const boxHeight = 54;
  const rowGap = 12;
  const headerHeight = 28;
  const headerBottomGap = 8;
  const groupGap = 18;
  const hubWidth = 204;
  const hubHeight = 76;
  const colGap = 86;
  const padX = 24;
  const padY = 24;

  const hasIncoming = relations.incomingByGroup.length > 0;
  const hasOutgoing = relations.outgoingByGroup.length > 0;

  const leftX = padX;
  const hubX = hasIncoming ? leftX + boxWidth + colGap : padX;
  const rightX = hubX + hubWidth + colGap;
  const totalWidth = hasOutgoing
    ? rightX + boxWidth + padX
    : hubX + hubWidth + padX;

  const headers: DependencySvgHeader[] = [];
  const boxes: DependencySvgBox[] = [];
  const links: DependencySvgLink[] = [];

  let leftY = padY;
  const incomingAnchors: Array<{ edge: NormalizedDependencyEdge; x: number; y: number }> = [];
  for (let g = 0; g < relations.incomingByGroup.length; g += 1) {
    const group = relations.incomingByGroup[g];
    headers.push({
      id: `in-group-${group.groupID}`,
      x: leftX,
      y: leftY,
      width: boxWidth,
      height: headerHeight,
      label: truncateGraphLabel(`来自 ${group.groupName}`, 18),
      countText: `${group.totalCount} 本`,
      side: 'incoming',
    });
    leftY += headerHeight + headerBottomGap;
    for (let i = 0; i < group.items.length; i += 1) {
      const edge = group.items[i];
      const statusText = dependencyStatusLabel(edge.status);
      const renameHint = edge.renamed ? ` · 原名不同` : '';
      const tooltipLines = [
        `${edge.targetAssetTitle} (#${edge.targetAssetID})`,
        `来源：${edge.sourceGroupName} · ${edge.sourceAssetTitle} (#${edge.sourceAssetID})`,
        edge.sourceOriginalName ? `文件：${edge.sourceOriginalName}` : '',
        `状态：${statusText}`,
      ].filter(Boolean);
      boxes.push({
        id: `in-${edge.id}`,
        x: leftX,
        y: leftY,
        width: boxWidth,
        height: boxHeight,
        title: truncateGraphLabel(edge.targetAssetTitle, 19),
        subtitle: `#${edge.sourceAssetID} → #${edge.targetAssetID} · ${statusText}${renameHint}`,
        tooltip: tooltipLines.join('\n'),
        status: edge.status,
        side: 'incoming',
      });
      incomingAnchors.push({ edge, x: leftX + boxWidth, y: leftY + boxHeight / 2 });
      leftY += boxHeight + rowGap;
    }
    leftY += groupGap - rowGap;
  }

  let rightY = padY;
  const outgoingAnchors: Array<{ edge: NormalizedDependencyEdge; x: number; y: number }> = [];
  for (let g = 0; g < relations.outgoingByGroup.length; g += 1) {
    const group = relations.outgoingByGroup[g];
    headers.push({
      id: `out-group-${group.groupID}`,
      x: rightX,
      y: rightY,
      width: boxWidth,
      height: headerHeight,
      label: truncateGraphLabel(`导入至 ${group.groupName}`, 18),
      countText: `${group.totalCount} 本`,
      side: 'outgoing',
    });
    rightY += headerHeight + headerBottomGap;
    for (let i = 0; i < group.items.length; i += 1) {
      const edge = group.items[i];
      const statusText = dependencyStatusLabel(edge.status);
      const renameHint = edge.renamed ? ` · 对方已改名` : '';
      const tooltipLines = [
        `${edge.sourceAssetTitle} (#${edge.sourceAssetID})`,
        `导入方：${edge.targetGroupName} · ${edge.targetAssetTitle} (#${edge.targetAssetID})`,
        edge.sourceOriginalName ? `文件：${edge.sourceOriginalName}` : '',
        `状态：${statusText}`,
      ].filter(Boolean);
      boxes.push({
        id: `out-${edge.id}`,
        x: rightX,
        y: rightY,
        width: boxWidth,
        height: boxHeight,
        title: truncateGraphLabel(edge.sourceAssetTitle, 19),
        subtitle: `#${edge.sourceAssetID} → #${edge.targetAssetID} · ${statusText}${renameHint}`,
        tooltip: tooltipLines.join('\n'),
        status: edge.status,
        side: 'outgoing',
      });
      outgoingAnchors.push({ edge, x: rightX, y: rightY + boxHeight / 2 });
      rightY += boxHeight + rowGap;
    }
    rightY += groupGap - rowGap;
  }

  const contentHeight = Math.max(
    hasIncoming ? leftY - groupGap + padY : 0,
    hasOutgoing ? rightY - groupGap + padY : 0,
    hubHeight + padY * 2,
    240,
  );
  const hubY = Math.max(padY, Math.min((contentHeight - hubHeight) / 2, 180));
  const hubCenterY = hubY + hubHeight / 2;

  for (let i = 0; i < incomingAnchors.length; i += 1) {
    const anchor = incomingAnchors[i];
    const targetX = hubX - 2;
    const targetY = hubCenterY;
    const dx = Math.max(32, (targetX - anchor.x) * 0.5);
    links.push({
      id: `link-in-${anchor.edge.id}`,
      path: `M ${anchor.x} ${anchor.y} C ${anchor.x + dx} ${anchor.y}, ${targetX - dx} ${targetY}, ${targetX} ${targetY}`,
      status: anchor.edge.status,
      tooltip: `${anchor.edge.sourceGroupName}「${anchor.edge.sourceAssetTitle}」→ ${relations.scopeGroupName}（${dependencyStatusLabel(anchor.edge.status)}）`,
    });
  }

  for (let i = 0; i < outgoingAnchors.length; i += 1) {
    const anchor = outgoingAnchors[i];
    const startX = hubX + hubWidth;
    const startY = hubCenterY;
    const targetX = anchor.x - 2;
    const dx = Math.max(32, (targetX - startX) * 0.5);
    links.push({
      id: `link-out-${anchor.edge.id}`,
      path: `M ${startX} ${startY} C ${startX + dx} ${startY}, ${targetX - dx} ${anchor.y}, ${targetX} ${anchor.y}`,
      status: anchor.edge.status,
      tooltip: `${relations.scopeGroupName}「${anchor.edge.sourceAssetTitle}」→ ${anchor.edge.targetGroupName}（${dependencyStatusLabel(anchor.edge.status)}）`,
    });
  }

  return {
    width: totalWidth,
    height: Math.ceil(contentHeight),
    hub: {
      x: hubX,
      y: hubY,
      width: hubWidth,
      height: hubHeight,
      label: truncateGraphLabel(relations.scopeGroupName, 14),
      subtitle: `导入 ${relations.metrics.incomingCount} · 被导入 ${relations.metrics.outgoingCount}`,
    },
    headers,
    boxes,
    links,
  };
}
