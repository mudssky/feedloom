import { useVirtualizer } from "@tanstack/react-virtual";
import { ArrowDown, ArrowUp, ArrowUpDown, Copy, Lock, Star } from "lucide-react";
import { useEffect, useMemo, useRef } from "react";
import { TablePaginator } from "../components/TablePaginator";
import {
	formatBytes,
	formatMetricLabel,
	formatMetricsLine,
	formatRelativeTime,
	getPrimaryResourceAction,
} from "../lib/format";
import type { EntryViewContext } from "./registry";

const ROW_HEIGHT = 44;

function readNumericMetric(
	metrics: Record<string, unknown>,
	extra: Record<string, unknown>,
	key: string,
): number | null {
	const mv = metrics[key];
	if (typeof mv === "number" && Number.isFinite(mv)) return mv;
	const ev = extra[key];
	if (typeof ev === "number" && Number.isFinite(ev)) return ev;
	return null;
}

function formatMetricCell(key: string, val: number | null): string {
	if (val === null) return "—";
	if (key === "size_bytes") return formatBytes(val) || "—";
	return val.toLocaleString();
}

export function ListView({
	entries,
	sourceNames,
	selectedEntryIds,
	sort,
	sortMetric,
	sortDir,
	availableMetrics,
	page,
	pageSize,
	totalCount,
	isFetchingPage,
	onPageChange,
	onPageSizeChange,
	onSortField,
	onToggleSelectEntry,
	onSetSelectedEntries,
	onOpenEntry,
	onToggleStar,
	onPrimaryAction,
}: EntryViewContext) {
	const scrollRef = useRef<HTMLDivElement | null>(null);
	const selectedSet = useMemo(() => new Set(selectedEntryIds), [selectedEntryIds]);

	// Pick up to 2 primary numeric metrics for dedicated sortable table columns (e.g. seeders, size_bytes).
	const metricColumns = useMemo(() => {
		const preferred = ["seeders", "size_bytes"];
		const out: string[] = [];
		for (const key of preferred) {
			if (availableMetrics.includes(key)) out.push(key);
		}
		for (const key of availableMetrics) {
			if (out.length >= 2) break;
			if (!out.includes(key)) out.push(key);
		}
		return out;
	}, [availableMetrics]);

	const virtualizer = useVirtualizer({
		count: entries.length,
		getScrollElement: () => scrollRef.current,
		estimateSize: () => ROW_HEIGHT,
		overscan: 8,
	});

	// Scroll table back to top when page or sort changes.
	const scrollResetKey = `${page}|${pageSize}|${sort}|${sortMetric ?? ""}|${sortDir}`;
	const lastResetKeyRef = useRef(scrollResetKey);
	useEffect(() => {
		if (lastResetKeyRef.current === scrollResetKey) return;
		lastResetKeyRef.current = scrollResetKey;
		if (scrollRef.current) {
			scrollRef.current.scrollTop = 0;
		}
	}, [scrollResetKey]);

	const allPageSelected = entries.length > 0 && entries.every((entry) => selectedSet.has(entry.id));

	const toggleSelectAllPage = () => {
		if (allPageSelected) {
			onSetSelectedEntries([]);
		} else {
			onSetSelectedEntries(entries.map((e) => e.id));
		}
	};

	const renderSortIcon = (active: boolean) => {
		if (!active) return <ArrowUpDown className="h-3 w-3 opacity-50" />;
		return sortDir === "desc" ? <ArrowDown className="h-3 w-3" /> : <ArrowUp className="h-3 w-3" />;
	};

	const gridTemplate =
		metricColumns.length === 2
			? "36px 108px minmax(260px, 1fr) 76px 76px 86px 96px 136px"
			: metricColumns.length === 1
				? "36px 108px minmax(280px, 1fr) 78px 92px 96px 136px"
				: "36px 116px minmax(300px, 1fr) 82px 104px 140px";

	const virtualItems = virtualizer.getVirtualItems();

	return (
		<div className="flex h-full flex-col overflow-hidden p-3 pb-3">
			<div
				className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-xl border"
				style={{
					borderColor: "var(--fl-border)",
					background: "var(--fl-surface)",
				}}
			>
				{/* Fixed Header */}
				<div
					className="grid h-9 shrink-0 select-none items-center border-b px-3 text-[11.5px] font-semibold"
					style={{
						gridTemplateColumns: gridTemplate,
						borderColor: "var(--fl-border)",
						background: "var(--fl-raised)",
						color: "var(--fl-muted)",
					}}
				>
					<div className="flex items-center justify-center">
						<input
							type="checkbox"
							aria-label="全选当前页"
							checked={allPageSelected}
							onChange={toggleSelectAllPage}
							className="h-3.5 w-3.5 cursor-pointer accent-[var(--fl-accent)]"
						/>
					</div>
					<div>来源</div>
					<div className="pr-3">条目与标签</div>

					<button
						type="button"
						onClick={() => onSortField("heat")}
						className="inline-flex cursor-pointer items-center gap-1 text-left"
						style={{
							color: sortMetric === null && sort === "heat" ? "var(--fl-accent)" : undefined,
						}}
					>
						<span>热度</span>
						{renderSortIcon(sortMetric === null && sort === "heat")}
					</button>

					{metricColumns.map((metricKey) => {
						const active = sortMetric === metricKey;
						return (
							<button
								key={metricKey}
								type="button"
								onClick={() => onSortField({ metric: metricKey })}
								className="inline-flex cursor-pointer items-center gap-1 text-left"
								style={{ color: active ? "var(--fl-accent)" : undefined }}
							>
								<span className="truncate">{formatMetricLabel(metricKey)}</span>
								{renderSortIcon(active)}
							</button>
						);
					})}

					<button
						type="button"
						onClick={() => onSortField("time")}
						className="inline-flex cursor-pointer items-center gap-1 text-left"
						style={{
							color: sortMetric === null && sort === "time" ? "var(--fl-accent)" : undefined,
						}}
					>
						<span>时间</span>
						{renderSortIcon(sortMetric === null && sort === "time")}
					</button>

					<div className="text-right">快捷直取</div>
				</div>

				{/* Fixed-44px Virtualized Scroll Viewport */}
				<div ref={scrollRef} className="min-h-0 flex-1 overflow-x-auto overflow-y-auto">
					{entries.length === 0 ? (
						<div className="py-16 text-center text-sm" style={{ color: "var(--fl-muted)" }}>
							当前筛选条件下暂无条目。
						</div>
					) : (
						<div
							style={{
								height: `${virtualizer.getTotalSize()}px`,
								width: "100%",
								minWidth: "820px",
								position: "relative",
							}}
						>
							{virtualItems.map((vRow) => {
								const entry = entries[vRow.index];
								if (!entry) return null;
								const action = getPrimaryResourceAction(entry);
								const sourceLabel = sourceNames[entry.source_id] ?? entry.source_id;
								const locked = entry.lock.kind !== "none" && !entry.lock.unlocked;
								const isSelected = selectedSet.has(entry.id);
								const fallbackMetrics =
									metricColumns.length === 0 ? formatMetricsLine(entry.metrics) : "";

								return (
									<div
										key={entry.id}
										className="absolute top-0 left-0 grid w-full items-center border-b px-3 text-xs transition-colors hover:bg-black/[0.025] dark:hover:bg-white/[0.03]"
										style={{
											height: `${ROW_HEIGHT}px`,
											transform: `translateY(${vRow.start}px)`,
											gridTemplateColumns: gridTemplate,
											borderColor: "var(--fl-rule)",
											background: isSelected ? "var(--fl-info-soft)" : undefined,
										}}
									>
										<div className="flex items-center justify-center">
											<input
												type="checkbox"
												aria-label={`勾选 ${entry.title}`}
												checked={isSelected}
												onChange={() => onToggleSelectEntry(entry.id)}
												className="h-3.5 w-3.5 cursor-pointer accent-[var(--fl-accent)]"
											/>
										</div>

										<div className="pr-2">
											<span
												className="inline-block max-w-[96px] truncate rounded px-1.5 py-0.5 text-[11px] font-medium"
												style={{ background: "var(--fl-inset)", color: "var(--fl-muted)" }}
												title={sourceLabel}
											>
												{sourceLabel}
											</span>
										</div>

										<button
											type="button"
											onClick={() => onOpenEntry(entry)}
											className="flex h-full min-w-0 cursor-pointer items-center gap-1.5 pr-3 text-left"
										>
											{locked && (
												<Lock className="h-3 w-3 shrink-0" style={{ color: "var(--fl-warn)" }} />
											)}
											<span
												className="truncate text-[13px] font-semibold"
												style={{
													color: entry.is_read ? "var(--fl-muted)" : "var(--fl-text)",
													fontWeight: entry.is_read ? 400 : 600,
												}}
												title={entry.title}
											>
												{entry.title}
											</span>
											{entry.tags.slice(0, 2).map((tag) => (
												<span
													key={tag}
													className="hidden shrink-0 rounded-full px-1.5 py-0.5 text-[10.5px] xl:inline-block"
													style={{ background: "var(--fl-inset)", color: "var(--fl-muted)" }}
												>
													{tag}
												</span>
											))}
											{fallbackMetrics && (
												<span
													className="hidden shrink-0 text-[11px] 2xl:inline-block"
													style={{ color: "var(--fl-muted)" }}
												>
													{fallbackMetrics}
												</span>
											)}
										</button>

										<div
											className="font-mono-num text-xs font-semibold"
											style={{ color: "var(--fl-warn)" }}
										>
											{entry.heat_score.toFixed(1)}
										</div>

										{metricColumns.map((metricKey) => {
											const val = readNumericMetric(entry.metrics, entry.extra, metricKey);
											return (
												<div
													key={metricKey}
													className="font-mono-num truncate pr-2 text-xs"
													style={{
														color:
															metricKey === "seeders" && val && val > 0
																? "var(--fl-accent)"
																: "var(--fl-muted)",
														fontWeight: metricKey === "seeders" && val && val > 0 ? 600 : 400,
													}}
												>
													{formatMetricCell(metricKey, val)}
												</div>
											);
										})}

										<div
											className="font-mono-num whitespace-nowrap text-[11.5px]"
											style={{ color: "var(--fl-muted)" }}
										>
											{formatRelativeTime(entry.published_at)}
										</div>

										<div className="flex items-center justify-end gap-1.5 whitespace-nowrap">
											{action && (
												<button
													type="button"
													onClick={() => onPrimaryAction(entry)}
													className="inline-flex h-6 cursor-pointer items-center gap-1 rounded px-2 text-[11px] font-semibold"
													style={
														action.kind === "locked"
															? { background: "var(--fl-warn-soft)", color: "var(--fl-warn)" }
															: { background: "var(--fl-accent)", color: "var(--fl-accent-fg)" }
													}
												>
													{action.kind === "locked" ? (
														<Lock className="h-2.5 w-2.5" />
													) : (
														<Copy className="h-2.5 w-2.5" />
													)}
													{action.label}
												</button>
											)}
											<button
												type="button"
												aria-label={entry.is_starred ? "取消收藏" : "收藏"}
												onClick={() => onToggleStar(entry)}
												className="inline-flex h-6 w-6 cursor-pointer items-center justify-center rounded border"
												style={{
													borderColor: "var(--fl-border)",
													color: entry.is_starred ? "var(--fl-warn)" : "var(--fl-muted)",
												}}
											>
												<Star
													className="h-3 w-3"
													fill={entry.is_starred ? "currentColor" : "none"}
												/>
											</button>
										</div>
									</div>
								);
							})}
						</div>
					)}
				</div>

				{/* Fixed Bottom Paginator */}
				<TablePaginator
					page={page}
					pageSize={pageSize}
					totalCount={totalCount}
					itemCountOnPage={entries.length}
					isFetching={isFetchingPage}
					onPageChange={onPageChange}
					onPageSizeChange={onPageSizeChange}
				/>
			</div>
		</div>
	);
}
