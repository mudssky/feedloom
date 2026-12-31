import { ArrowUp } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Toaster, toast } from "sonner";
import {
	type EntrySummary,
	useAccounts,
	useBulkMarkRead,
	useEntries,
	useEntriesPage,
	useSources,
	useSubscriptions,
	useUpdateEntryState,
} from "./api/client";
import { EntryDetailDrawer } from "./components/EntryDetailDrawer";
import { InfiniteLoadTrigger } from "./components/InfiniteLoadTrigger";
import { Sidebar } from "./components/Sidebar";
import { SubscriptionModal } from "./components/SubscriptionModal";
import { Toolbar } from "./components/Toolbar";
import { computeDateBounds, copyToClipboard, getPrimaryResourceAction } from "./lib/format";
import { useUIStore } from "./store/ui";
import { registerBuiltinViews } from "./views/registerBuiltinViews";
import { entryViewRegistry } from "./views/registry";

registerBuiltinViews();

export function App() {
	const scope = useUIStore((s) => s.scope);
	const view = useUIStore((s) => s.view);
	const selectedSources = useUIStore((s) => s.selectedSources);
	const timeWindow = useUIStore((s) => s.timeWindow);
	const dateFrom = useUIStore((s) => s.dateFrom);
	const dateTo = useUIStore((s) => s.dateTo);
	const sort = useUIStore((s) => s.sort);
	const sortMetric = useUIStore((s) => s.sortMetric);
	const sortDir = useUIStore((s) => s.sortDir);
	const unreadOnly = useUIStore((s) => s.unreadOnly);
	const starredFilter = useUIStore((s) => s.starredFilter);
	const hasResourcesOnly = useUIStore((s) => s.hasResourcesOnly);
	const lockedOnly = useUIStore((s) => s.lockedOnly);
	const query = useUIStore((s) => s.query);
	const page = useUIStore((s) => s.page);
	const pageSize = useUIStore((s) => s.pageSize);
	const selectedEntryIds = useUIStore((s) => s.selectedEntryIds);
	const splitEntryId = useUIStore((s) => s.splitEntryId);

	const setPage = useUIStore((s) => s.setPage);
	const setPageSize = useUIStore((s) => s.setPageSize);
	const setSortField = useUIStore((s) => s.setSortField);
	const toggleSelectEntry = useUIStore((s) => s.toggleSelectEntry);
	const setSelectedEntries = useUIStore((s) => s.setSelectedEntries);
	const clearSelectedEntries = useUIStore((s) => s.clearSelectedEntries);
	const openDrawer = useUIStore((s) => s.openDrawer);
	const setSplitEntryId = useUIStore((s) => s.setSplitEntryId);

	const { data: sources = [] } = useSources();
	const { data: subscriptions = [] } = useSubscriptions();
	const { data: accounts = [] } = useAccounts();

	const sourceNames = useMemo(() => {
		const map: Record<string, string> = {};
		for (const s of sources) map[s.id] = s.display_name;
		return map;
	}, [sources]);

	const subscriptionId = scope.startsWith("sub:") ? scope.slice(4) : undefined;
	const activeSubSourceId = useMemo(() => {
		if (!subscriptionId) return undefined;
		return subscriptions.find((s) => s.id === subscriptionId)?.source_id;
	}, [subscriptionId, subscriptions]);

	// Collect numeric primary_metrics declared by active (or all) sources for dynamic sorting & table columns.
	const availableMetrics = useMemo(() => {
		const targetSources =
			activeSubSourceId !== undefined
				? sources.filter((s) => s.id === activeSubSourceId)
				: selectedSources.length > 0
					? sources.filter((s) => selectedSources.includes(s.id))
					: sources;
		const seen = new Set<string>();
		const out: string[] = [];
		for (const src of targetSources) {
			const rawMetrics = src.display_hints?.primary_metrics;
			if (!Array.isArray(rawMetrics)) continue;
			for (const m of rawMetrics) {
				if (typeof m === "string" && m && !seen.has(m)) {
					seen.add(m);
					out.push(m);
				}
			}
		}
		return out;
	}, [sources, selectedSources, activeSubSourceId]);

	const { since, until } = useMemo(
		() => computeDateBounds(timeWindow, dateFrom, dateTo),
		[timeWindow, dateFrom, dateTo],
	);

	const activeViewDef = entryViewRegistry.get(view) ?? entryViewRegistry.list()[0];
	const isPageMode = Boolean(activeViewDef?.usesPagePagination);
	const ownsScrollViewport = Boolean(activeViewDef?.supportsInlineDetail || isPageMode);

	const baseQueryInput = useMemo(
		() => ({
			sourceIds: selectedSources.length > 0 ? selectedSources : undefined,
			subscriptionId,
			unreadOnly,
			starredOnly: scope === "starred" || starredFilter,
			hasResources: hasResourcesOnly || undefined,
			lockUnlocked: scope === "locked" || lockedOnly ? false : undefined,
			since,
			until,
			query,
			sort,
			sortDir,
			sortMetric,
		}),
		[
			selectedSources,
			subscriptionId,
			unreadOnly,
			scope,
			starredFilter,
			hasResourcesOnly,
			lockedOnly,
			since,
			until,
			query,
			sort,
			sortDir,
			sortMetric,
		],
	);

	const pageQuery = useEntriesPage({ ...baseQueryInput, page, pageSize }, isPageMode);
	const cursorQuery = useEntries(baseQueryInput, !isPageMode);

	const updateState = useUpdateEntryState();
	const bulkMarkRead = useBulkMarkRead();

	const entries = useMemo(() => {
		if (isPageMode) {
			return pageQuery.data?.items ?? [];
		}
		return cursorQuery.data?.pages.flatMap((p) => p.items) ?? [];
	}, [isPageMode, pageQuery.data, cursorQuery.data]);

	const totalCount = isPageMode ? (pageQuery.data?.total_count ?? entries.length) : entries.length;
	const isInitialLoading = isPageMode ? pageQuery.isLoading : cursorQuery.isLoading;
	const activeError = isPageMode ? pageQuery.error : cursorQuery.error;

	const [scrollContainer, setScrollContainer] = useState<HTMLDivElement | null>(null);
	const [showScrollTop, setShowScrollTop] = useState(false);

	const handleLoadMore = useCallback(() => {
		if (!isPageMode && cursorQuery.hasNextPage && !cursorQuery.isFetchingNextPage) {
			void cursorQuery.fetchNextPage();
		}
	}, [isPageMode, cursorQuery]);

	useEffect(() => {
		if (!scrollContainer || ownsScrollViewport) {
			setShowScrollTop(false);
			return;
		}
		const onScroll = () => {
			setShowScrollTop(scrollContainer.scrollTop > 480);
		};
		onScroll();
		scrollContainer.addEventListener("scroll", onScroll, { passive: true });
		return () => scrollContainer.removeEventListener("scroll", onScroll);
	}, [scrollContainer, ownsScrollViewport]);

	// Reset flow scroll position to top when filter criteria or view changes.
	const filterKey = `${scope}|${view}|${selectedSources.join(",")}|${timeWindow}|${dateFrom}|${dateTo}|${sort}|${sortMetric ?? ""}|${sortDir}|${unreadOnly}|${starredFilter}|${hasResourcesOnly}|${lockedOnly}|${query}`;
	const lastFilterKeyRef = useRef(filterKey);
	useEffect(() => {
		if (lastFilterKeyRef.current === filterKey) return;
		lastFilterKeyRef.current = filterKey;
		if (scrollContainer) {
			scrollContainer.scrollTop = 0;
		}
	}, [scrollContainer, filterKey]);

	const handleOpenEntry = (entry: EntrySummary) => {
		if (!entry.is_read) {
			updateState.mutate({ entryId: entry.id, body: { is_read: true } });
		}
		if (activeViewDef?.supportsInlineDetail) {
			setSplitEntryId(entry.id);
		} else {
			openDrawer(entry.id);
		}
	};

	const handleToggleStar = (entry: EntrySummary) => {
		updateState.mutate(
			{ entryId: entry.id, body: { is_starred: !entry.is_starred } },
			{
				onSuccess: () => toast.success(entry.is_starred ? "已取消收藏" : "已加入收藏"),
			},
		);
	};

	const handlePrimaryAction = (entry: EntrySummary) => {
		const act = getPrimaryResourceAction(entry);
		if (!act) return;
		if (act.kind === "locked") {
			handleOpenEntry(entry);
			return;
		}
		if (act.copyText) {
			void copyToClipboard(act.copyText).then((ok) => {
				if (ok) toast.success(`已复制：${act.label}`);
				else toast.info(act.copyText);
			});
		}
	};

	const handleBulkMarkRead = () => {
		bulkMarkRead.mutate(
			{ subscription_id: subscriptionId },
			{
				onSuccess: (res) => toast.success(`已标记 ${res.updated} 条为已读`),
				onError: (err) => toast.error(`操作失败：${err.message}`),
			},
		);
	};

	const handleBatchMarkReadSelected = () => {
		if (selectedEntryIds.length === 0) return;
		bulkMarkRead.mutate(
			{ entry_ids: selectedEntryIds },
			{
				onSuccess: (res) => {
					toast.success(`已将勾选的 ${res.updated} 条标记为已读`);
					clearSelectedEntries();
				},
				onError: (err) => toast.error(`批量已读失败：${err.message}`),
			},
		);
	};

	const handleBatchStarSelected = () => {
		const targets = entries.filter((e) => selectedEntryIds.includes(e.id) && !e.is_starred);
		if (targets.length === 0) {
			toast.info("勾选条目均已收藏");
			return;
		}
		for (const entry of targets) {
			updateState.mutate({ entryId: entry.id, body: { is_starred: true } });
		}
		toast.success(`已批量收藏 ${targets.length} 条`);
	};

	const handleBatchCopySelected = () => {
		const links: string[] = [];
		for (const entry of entries) {
			if (!selectedEntryIds.includes(entry.id)) continue;
			const act = getPrimaryResourceAction(entry);
			if (act?.copyText) links.push(act.copyText);
		}
		if (links.length === 0) {
			toast.info("勾选条目中没有可直接复制的下载资源");
			return;
		}
		void copyToClipboard(links.join("\n")).then((ok) => {
			if (ok) toast.success(`已复制 ${links.length} 条资源链接`);
			else toast.error("剪贴板写入失败");
		});
	};

	return (
		<div className="flex h-screen overflow-hidden">
			<Sidebar sources={sources} subscriptions={subscriptions} accounts={accounts} />

			<main className="flex min-w-0 flex-1 flex-col overflow-hidden">
				<Toolbar
					sources={sources}
					availableMetrics={availableMetrics}
					onBulkMarkRead={handleBulkMarkRead}
					onBatchMarkReadSelected={handleBatchMarkReadSelected}
					onBatchStarSelected={handleBatchStarSelected}
					onBatchCopySelected={handleBatchCopySelected}
					isMarkingRead={bulkMarkRead.isPending}
				/>

				<div
					ref={setScrollContainer}
					className={
						ownsScrollViewport
							? "min-h-0 flex-1 overflow-hidden"
							: "relative min-h-0 flex-1 overflow-y-auto p-4 pb-10"
					}
				>
					{isInitialLoading && (
						<div className="py-16 text-center text-sm" style={{ color: "var(--fl-muted)" }}>
							正在加载内容流…
						</div>
					)}

					{activeError && (
						<div className="py-16 text-center text-sm" style={{ color: "var(--fl-danger)" }}>
							加载失败：{activeError.message}
						</div>
					)}

					{!isInitialLoading && !activeError && entries.length === 0 && !isPageMode && (
						<div className="py-16 text-center text-sm" style={{ color: "var(--fl-muted)" }}>
							当前筛选条件下暂无条目。点击左侧「新增」添加 RSS 或等待外部 Worker 同步入库。
						</div>
					)}

					{!isInitialLoading &&
						!activeError &&
						(entries.length > 0 || isPageMode) &&
						activeViewDef?.render({
							entries,
							sourceNames,
							selectedId: splitEntryId,
							selectedEntryIds,
							sort,
							sortMetric,
							sortDir,
							availableMetrics,
							page,
							pageSize,
							totalCount,
							isFetchingPage: pageQuery.isFetching,
							hasNextPage: cursorQuery.hasNextPage,
							isFetchingNextPage: cursorQuery.isFetchingNextPage,
							isFetchNextPageError: cursorQuery.isFetchNextPageError,
							onLoadMore: handleLoadMore,
							onPageChange: setPage,
							onPageSizeChange: setPageSize,
							onSortField: setSortField,
							onToggleSelectEntry: toggleSelectEntry,
							onSetSelectedEntries: setSelectedEntries,
							onOpenEntry: handleOpenEntry,
							onToggleStar: handleToggleStar,
							onPrimaryAction: handlePrimaryAction,
						})}

					{!ownsScrollViewport && entries.length > 0 && (
						<InfiniteLoadTrigger
							hasNextPage={cursorQuery.hasNextPage}
							isFetchingNextPage={cursorQuery.isFetchingNextPage}
							isError={cursorQuery.isFetchNextPageError}
							loadedCount={entries.length}
							scrollRoot={scrollContainer}
							onLoadMore={handleLoadMore}
						/>
					)}

					{!ownsScrollViewport && showScrollTop && (
						<button
							type="button"
							aria-label="回到顶部"
							onClick={() => scrollContainer?.scrollTo({ top: 0, behavior: "smooth" })}
							className="fixed right-6 bottom-6 z-20 inline-flex cursor-pointer items-center gap-1.5 rounded-full border px-3.5 py-2 text-xs font-semibold shadow-md transition-opacity"
							style={{
								borderColor: "var(--fl-border)",
								background: "var(--fl-surface)",
								color: "var(--fl-text)",
							}}
						>
							<ArrowUp className="h-3.5 w-3.5" />
							<span>回顶</span>
						</button>
					)}
				</div>
			</main>

			<EntryDetailDrawer sourceNames={sourceNames} />
			<SubscriptionModal sources={sources} />
			<Toaster position="bottom-right" richColors closeButton />
		</div>
	);
}
