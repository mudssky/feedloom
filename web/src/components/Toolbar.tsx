import {
	ArrowDownWideNarrow,
	ArrowUpNarrowWide,
	Calendar,
	CheckCheck,
	Columns2,
	Copy,
	Filter,
	Layers,
	LayoutGrid,
	List,
	Rows3,
	Search,
	Star,
	X,
} from "lucide-react";
import { useMemo, useState } from "react";
import type { Source, ViewMode } from "../api/client";
import { formatMetricLabel } from "../lib/format";
import { type TimeWindow, useUIStore } from "../store/ui";
import { entryViewRegistry } from "../views/registry";
import { FilterPopover, PopoverOption } from "./FilterPopover";

interface Props {
	sources: Source[];
	availableMetrics: string[];
	onBulkMarkRead: () => void;
	onBatchMarkReadSelected: () => void;
	onBatchStarSelected: () => void;
	onBatchCopySelected: () => void;
	isMarkingRead: boolean;
}

const VIEW_ICONS: Record<ViewMode, React.ReactNode> = {
	list: <List className="h-3.5 w-3.5" />,
	masonry: <LayoutGrid className="h-3.5 w-3.5" />,
	stream: <Rows3 className="h-3.5 w-3.5" />,
	split: <Columns2 className="h-3.5 w-3.5" />,
};

const TIME_PRESETS: Array<{ id: Exclude<TimeWindow, "custom">; label: string }> = [
	{ id: "all", label: "全部时间" },
	{ id: "24h", label: "最近 24 小时" },
	{ id: "7d", label: "最近 7 天" },
	{ id: "14d", label: "最近 14 天" },
	{ id: "30d", label: "最近 30 天" },
];

export function Toolbar({
	sources,
	availableMetrics,
	onBulkMarkRead,
	onBatchMarkReadSelected,
	onBatchStarSelected,
	onBatchCopySelected,
	isMarkingRead,
}: Props) {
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
	const selectedEntryIds = useUIStore((s) => s.selectedEntryIds);

	const setView = useUIStore((s) => s.setView);
	const toggleSourceFilter = useUIStore((s) => s.toggleSourceFilter);
	const clearSourceFilters = useUIStore((s) => s.clearSourceFilters);
	const setTimeWindow = useUIStore((s) => s.setTimeWindow);
	const setCustomDateRange = useUIStore((s) => s.setCustomDateRange);
	const setSortField = useUIStore((s) => s.setSortField);
	const toggleUnreadOnly = useUIStore((s) => s.toggleUnreadOnly);
	const toggleStarredFilter = useUIStore((s) => s.toggleStarredFilter);
	const toggleHasResourcesOnly = useUIStore((s) => s.toggleHasResourcesOnly);
	const toggleLockedOnly = useUIStore((s) => s.toggleLockedOnly);
	const clearStatusFilters = useUIStore((s) => s.clearStatusFilters);
	const setQuery = useUIStore((s) => s.setQuery);
	const clearSelectedEntries = useUIStore((s) => s.clearSelectedEntries);
	const clearAllFilters = useUIStore((s) => s.clearAllFilters);

	const [sourceSearch, setSourceSearch] = useState("");
	const [draftFrom, setDraftFrom] = useState(dateFrom);
	const [draftTo, setDraftTo] = useState(dateTo);

	const registeredViews = entryViewRegistry.list();
	const sourceNameMap = useMemo(() => {
		const map = new Map<string, string>();
		for (const s of sources) map.set(s.id, s.display_name);
		return map;
	}, [sources]);

	const filteredSources = useMemo(() => {
		const q = sourceSearch.trim().toLowerCase();
		if (!q) return sources;
		return sources.filter(
			(s) => s.display_name.toLowerCase().includes(q) || s.id.toLowerCase().includes(q),
		);
	}, [sources, sourceSearch]);

	const statusCount =
		Number(unreadOnly) + Number(starredFilter) + Number(hasResourcesOnly) + Number(lockedOnly);

	const timeLabel = useMemo(() => {
		if (timeWindow === "custom") {
			return `${dateFrom || "不限"} ~ ${dateTo || "今"}`;
		}
		return TIME_PRESETS.find((t) => t.id === timeWindow)?.label ?? "全部时间";
	}, [timeWindow, dateFrom, dateTo]);

	const sortLabel = useMemo(() => {
		const arrow = sortDir === "desc" ? "↓" : "↑";
		if (sortMetric) {
			return `排序：${formatMetricLabel(sortMetric)} ${arrow}`;
		}
		return `排序：${sort === "heat" ? "综合热度" : "发布时间"} ${arrow}`;
	}, [sort, sortMetric, sortDir]);

	const activeChips = useMemo(() => {
		const chips: Array<{ key: string; label: string; onRemove: () => void }> = [];
		if (query.trim()) {
			chips.push({
				key: "query",
				label: `搜索：${query.trim()}`,
				onRemove: () => setQuery(""),
			});
		}
		for (const id of selectedSources) {
			chips.push({
				key: `src:${id}`,
				label: `来源：${sourceNameMap.get(id) ?? id}`,
				onRemove: () => toggleSourceFilter(id),
			});
		}
		if (timeWindow !== "all") {
			chips.push({
				key: "time",
				label: `时间：${timeLabel}`,
				onRemove: () => setTimeWindow("all"),
			});
		}
		if (unreadOnly) {
			chips.push({ key: "st:unread", label: "仅看未读", onRemove: toggleUnreadOnly });
		}
		if (starredFilter) {
			chips.push({ key: "st:star", label: "已收藏", onRemove: toggleStarredFilter });
		}
		if (hasResourcesOnly) {
			chips.push({ key: "st:res", label: "含下载资源", onRemove: toggleHasResourcesOnly });
		}
		if (lockedOnly) {
			chips.push({ key: "st:lock", label: "待解锁收费帖", onRemove: toggleLockedOnly });
		}
		return chips;
	}, [
		query,
		selectedSources,
		sourceNameMap,
		timeWindow,
		timeLabel,
		unreadOnly,
		starredFilter,
		hasResourcesOnly,
		lockedOnly,
		setQuery,
		toggleSourceFilter,
		setTimeWindow,
		toggleUnreadOnly,
		toggleStarredFilter,
		toggleHasResourcesOnly,
		toggleLockedOnly,
	]);

	return (
		<>
			<header
				className="flex flex-col gap-2 border-b px-4 py-2.5"
				style={{
					background: "var(--fl-surface)",
					borderColor: "var(--fl-border)",
				}}
			>
				{/* Row 1: Compact Popover filter group + view switcher */}
				<div className="flex flex-wrap items-center justify-between gap-2">
					<div className="flex min-w-[260px] flex-1 flex-wrap items-center gap-1.5">
						<div className="relative min-w-[200px] max-w-[280px] flex-1">
							<Search
								className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2"
								style={{ color: "var(--fl-muted)" }}
							/>
							<input
								type="search"
								value={query}
								onChange={(ev) => setQuery(ev.target.value)}
								placeholder="搜索标题 / 作者（中日英子串）…"
								className="h-8 w-full rounded-md border pr-3 pl-8 text-xs outline-none focus:ring-2"
								style={{
									borderColor: "var(--fl-border)",
									background: "var(--fl-raised)",
									color: "var(--fl-text)",
								}}
							/>
						</div>

						{/* Source Multi-Select Popover */}
						<FilterPopover
							label="来源"
							icon={<Layers className="h-3.5 w-3.5" />}
							badgeCount={selectedSources.length}
							active={selectedSources.length > 0}
							minWidth={240}
						>
							{() => (
								<div className="flex flex-col gap-1">
									<div className="flex items-center justify-between px-1.5 pb-0.5 text-[11px] font-semibold">
										<span style={{ color: "var(--fl-muted)" }}>来源（多选）</span>
										{selectedSources.length > 0 && (
											<button
												type="button"
												onClick={clearSourceFilters}
												className="cursor-pointer underline"
												style={{ color: "var(--fl-muted)" }}
											>
												清空
											</button>
										)}
									</div>
									{sources.length > 5 && (
										<input
											type="search"
											value={sourceSearch}
											onChange={(ev) => setSourceSearch(ev.target.value)}
											placeholder="过滤来源…"
											className="mb-1 h-7 w-full rounded-md border px-2 text-xs outline-none"
											style={{
												borderColor: "var(--fl-border)",
												background: "var(--fl-raised)",
												color: "var(--fl-text)",
											}}
										/>
									)}
									<div className="max-h-56 overflow-y-auto">
										{filteredSources.length === 0 ? (
											<div
												className="px-2 py-3 text-center text-xs"
												style={{ color: "var(--fl-muted)" }}
											>
												无匹配来源
											</div>
										) : (
											filteredSources.map((src) => (
												<PopoverOption
													key={src.id}
													multi
													label={src.display_name}
													selected={selectedSources.includes(src.id)}
													trailing={
														<span className="text-[10.5px] opacity-65">
															{src.worker_status === "online" || src.worker_status === "builtin"
																? "在线"
																: src.worker_status}
														</span>
													}
													onClick={() => toggleSourceFilter(src.id)}
												/>
											))
										)}
									</div>
								</div>
							)}
						</FilterPopover>

						{/* Time Range Picker Popover */}
						<FilterPopover
							label={`时间：${timeLabel}`}
							icon={<Calendar className="h-3.5 w-3.5" />}
							active={timeWindow !== "all"}
							minWidth={268}
						>
							{(close) => (
								<div className="flex flex-col gap-1">
									<div
										className="px-1.5 pb-0.5 text-[11px] font-semibold"
										style={{ color: "var(--fl-muted)" }}
									>
										快捷时间范围
									</div>
									{TIME_PRESETS.map((t) => (
										<PopoverOption
											key={t.id}
											label={t.label}
											selected={timeWindow === t.id}
											onClick={() => {
												setTimeWindow(t.id);
												setDraftFrom("");
												setDraftTo("");
												close();
											}}
										/>
									))}
									<div className="my-1 h-px" style={{ background: "var(--fl-rule)" }} />
									<div
										className="px-1.5 text-[11px] font-semibold"
										style={{ color: "var(--fl-muted)" }}
									>
										自定义日期区间
									</div>
									<div className="grid grid-cols-2 gap-1.5 px-1 py-1">
										<label
											className="flex flex-col gap-0.5 text-[11px]"
											style={{ color: "var(--fl-muted)" }}
										>
											开始
											<input
												type="date"
												value={draftFrom}
												onChange={(ev) => setDraftFrom(ev.target.value)}
												className="h-7 rounded-md border px-1.5 text-[11.5px]"
												style={{
													borderColor: "var(--fl-border)",
													background: "var(--fl-raised)",
													color: "var(--fl-text)",
												}}
											/>
										</label>
										<label
											className="flex flex-col gap-0.5 text-[11px]"
											style={{ color: "var(--fl-muted)" }}
										>
											结束
											<input
												type="date"
												value={draftTo}
												onChange={(ev) => setDraftTo(ev.target.value)}
												className="h-7 rounded-md border px-1.5 text-[11.5px]"
												style={{
													borderColor: "var(--fl-border)",
													background: "var(--fl-raised)",
													color: "var(--fl-text)",
												}}
											/>
										</label>
									</div>
									<div className="flex justify-end gap-1.5 px-1 pt-1">
										<button
											type="button"
											onClick={() => {
												setDraftFrom("");
												setDraftTo("");
												setTimeWindow("all");
												close();
											}}
											className="h-7 cursor-pointer rounded-md border px-2.5 text-[11.5px]"
											style={{
												borderColor: "var(--fl-border)",
												background: "var(--fl-surface)",
												color: "var(--fl-muted)",
											}}
										>
											重置
										</button>
										<button
											type="button"
											onClick={() => {
												setCustomDateRange(draftFrom, draftTo);
												close();
											}}
											className="h-7 cursor-pointer rounded-md px-2.5 text-[11.5px] font-semibold"
											style={{
												background: "var(--fl-accent)",
												color: "var(--fl-accent-fg)",
											}}
										>
											应用区间
										</button>
									</div>
								</div>
							)}
						</FilterPopover>

						{/* Status Multi-Select Popover */}
						<FilterPopover
							label="状态"
							icon={<Filter className="h-3.5 w-3.5" />}
							badgeCount={statusCount}
							active={statusCount > 0}
							minWidth={210}
						>
							{() => (
								<div className="flex flex-col gap-0.5">
									<div className="flex items-center justify-between px-1.5 pb-1 text-[11px] font-semibold">
										<span style={{ color: "var(--fl-muted)" }}>条目状态（多选）</span>
										{statusCount > 0 && (
											<button
												type="button"
												onClick={clearStatusFilters}
												className="cursor-pointer underline"
												style={{ color: "var(--fl-muted)" }}
											>
												清空
											</button>
										)}
									</div>
									<PopoverOption
										multi
										label="仅看未读"
										selected={unreadOnly}
										onClick={toggleUnreadOnly}
									/>
									<PopoverOption
										multi
										label="已收藏"
										selected={starredFilter}
										onClick={toggleStarredFilter}
									/>
									<PopoverOption
										multi
										label="含下载资源"
										selected={hasResourcesOnly}
										onClick={toggleHasResourcesOnly}
									/>
									<PopoverOption
										multi
										label="待解锁收费帖"
										selected={lockedOnly}
										onClick={toggleLockedOnly}
									/>
								</div>
							)}
						</FilterPopover>

						{/* Unified Sort Popover (bidirectional sync with ListView column headers) */}
						<FilterPopover
							label={sortLabel}
							icon={
								sortDir === "desc" ? (
									<ArrowDownWideNarrow className="h-3.5 w-3.5" />
								) : (
									<ArrowUpNarrowWide className="h-3.5 w-3.5" />
								)
							}
							active={sortMetric !== null || sort !== "time" || sortDir !== "desc"}
							minWidth={236}
						>
							{(close) => (
								<div className="flex flex-col gap-0.5">
									<div
										className="px-1.5 pb-1 text-[11px] font-semibold"
										style={{ color: "var(--fl-muted)" }}
									>
										通用排序（再次点击切换升/降序）
									</div>
									<PopoverOption
										label="发布时间"
										selected={sortMetric === null && sort === "time"}
										trailing={
											sortMetric === null && sort === "time" ? (
												<span className="font-mono-num text-[11px]">
													{sortDir === "desc" ? "↓ 降序" : "↑ 升序"}
												</span>
											) : null
										}
										onClick={() => {
											setSortField("time");
											close();
										}}
									/>
									<PopoverOption
										label="综合热度"
										selected={sortMetric === null && sort === "heat"}
										trailing={
											sortMetric === null && sort === "heat" ? (
												<span className="font-mono-num text-[11px]">
													{sortDir === "desc" ? "↓ 降序" : "↑ 升序"}
												</span>
											) : null
										}
										onClick={() => {
											setSortField("heat");
											close();
										}}
									/>
									{availableMetrics.length > 0 && (
										<>
											<div className="my-1 h-px" style={{ background: "var(--fl-rule)" }} />
											<div
												className="px-1.5 pb-1 text-[11px] font-semibold"
												style={{ color: "var(--fl-muted)" }}
											>
												源级扩展指标排序
											</div>
											{availableMetrics.map((metric) => {
												const active = sortMetric === metric;
												return (
													<PopoverOption
														key={metric}
														label={formatMetricLabel(metric)}
														selected={active}
														trailing={
															active ? (
																<span className="font-mono-num text-[11px]">
																	{sortDir === "desc" ? "↓ 降序" : "↑ 升序"}
																</span>
															) : null
														}
														onClick={() => {
															setSortField({ metric });
															close();
														}}
													/>
												);
											})}
										</>
									)}
								</div>
							)}
						</FilterPopover>
					</div>

					<div className="flex items-center gap-2">
						<div
							role="tablist"
							aria-label="视图切换"
							className="inline-flex items-center gap-0.5 rounded-md border p-0.5"
							style={{ borderColor: "var(--fl-border)", background: "var(--fl-inset)" }}
						>
							{registeredViews.map((v) => {
								const active = view === v.id;
								return (
									<button
										key={v.id}
										type="button"
										role="tab"
										aria-selected={active}
										onClick={() => setView(v.id)}
										className="inline-flex cursor-pointer items-center gap-1 rounded px-2.5 py-1 text-xs font-medium transition-colors"
										style={
											active
												? {
														background: "var(--fl-surface)",
														color: "var(--fl-accent)",
														fontWeight: 600,
													}
												: { color: "var(--fl-muted)" }
										}
									>
										{VIEW_ICONS[v.id]}
										{v.label}
									</button>
								);
							})}
						</div>

						<button
							type="button"
							disabled={isMarkingRead}
							onClick={onBulkMarkRead}
							className="inline-flex h-8 cursor-pointer items-center gap-1 rounded-md border px-2.5 text-xs font-medium disabled:opacity-50"
							style={{
								borderColor: "var(--fl-border)",
								background: "var(--fl-surface)",
								color: "var(--fl-muted)",
							}}
						>
							<CheckCheck className="h-3.5 w-3.5" />
							当前标已读
						</button>
					</div>
				</div>

				{/* Row 2: Active Filter Chips (only shown when filters are active) */}
				{activeChips.length > 0 && (
					<div className="flex flex-wrap items-center gap-1.5 pt-0.5">
						{activeChips.map((chip) => (
							<span
								key={chip.key}
								className="inline-flex h-6 items-center gap-1 rounded-full px-2.5 text-[11.5px] font-medium"
								style={{
									background: "var(--fl-accent-soft)",
									color: "var(--fl-accent)",
								}}
							>
								<span>{chip.label}</span>
								<button
									type="button"
									aria-label={`移除 ${chip.label}`}
									onClick={chip.onRemove}
									className="cursor-pointer rounded-full p-0.5 opacity-75 hover:opacity-100"
								>
									<X className="h-3 w-3" />
								</button>
							</span>
						))}
						<button
							type="button"
							onClick={clearAllFilters}
							className="cursor-pointer px-1.5 text-[11.5px] underline"
							style={{ color: "var(--fl-muted)" }}
						>
							清空全部筛选
						</button>
					</div>
				)}
			</header>

			{/* Row 3: Independent Batch Action Bar appended below filter header (never covers filter rows) */}
			{selectedEntryIds.length > 0 && (
				<div
					className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-1.5 text-xs font-semibold"
					style={{
						background: "var(--fl-info-soft)",
						borderColor: "var(--fl-border)",
						color: "var(--fl-info)",
					}}
				>
					<span>已勾选 {selectedEntryIds.length} 条</span>
					<div className="flex flex-wrap items-center gap-1.5">
						<button
							type="button"
							disabled={isMarkingRead}
							onClick={onBatchMarkReadSelected}
							className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-md border px-2.5 text-[11.5px] font-medium disabled:opacity-50"
							style={{
								borderColor: "var(--fl-border)",
								background: "var(--fl-surface)",
								color: "var(--fl-text)",
							}}
						>
							<CheckCheck className="h-3.5 w-3.5" />
							批量标已读
						</button>
						<button
							type="button"
							onClick={onBatchStarSelected}
							className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-md border px-2.5 text-[11.5px] font-medium"
							style={{
								borderColor: "var(--fl-border)",
								background: "var(--fl-surface)",
								color: "var(--fl-text)",
							}}
						>
							<Star className="h-3.5 w-3.5" />
							批量收藏
						</button>
						<button
							type="button"
							onClick={onBatchCopySelected}
							className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-md border px-2.5 text-[11.5px] font-medium"
							style={{
								borderColor: "var(--fl-border)",
								background: "var(--fl-surface)",
								color: "var(--fl-text)",
							}}
						>
							<Copy className="h-3.5 w-3.5" />
							复制已选资源
						</button>
						<button
							type="button"
							onClick={clearSelectedEntries}
							className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-md border px-2.5 text-[11.5px] font-medium"
							style={{
								borderColor: "var(--fl-border)",
								background: "var(--fl-surface)",
								color: "var(--fl-muted)",
							}}
						>
							取消勾选
						</button>
					</div>
				</div>
			)}
		</>
	);
}
