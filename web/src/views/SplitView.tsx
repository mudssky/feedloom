import { useVirtualizer } from "@tanstack/react-virtual";
import { Lock, Star } from "lucide-react";
import { useEffect, useState } from "react";
import { useEntryDetail } from "../api/client";
import { EntryDetailContent } from "../components/EntryDetailContent";
import { InfiniteLoadTrigger } from "../components/InfiniteLoadTrigger";
import { formatRelativeTime } from "../lib/format";
import type { EntryViewContext } from "./registry";

const SPLIT_ITEM_HEIGHT = 76;

export function SplitView({
	entries,
	sourceNames,
	selectedId,
	hasNextPage,
	isFetchingNextPage,
	isFetchNextPageError,
	onLoadMore,
	onOpenEntry,
	onToggleStar,
	onPrimaryAction,
}: EntryViewContext) {
	const [listEl, setListEl] = useState<HTMLDivElement | null>(null);
	const activeId =
		selectedId && entries.some((e) => e.id === selectedId) ? selectedId : (entries[0]?.id ?? null);
	const { data: detail, isLoading } = useEntryDetail(activeId);

	const virtualizer = useVirtualizer({
		count: entries.length,
		getScrollElement: () => listEl,
		estimateSize: () => SPLIT_ITEM_HEIGHT,
		overscan: 8,
	});

	useEffect(() => {
		const onKey = (ev: KeyboardEvent) => {
			const tag = (ev.target as HTMLElement | null)?.tagName;
			if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return;
			if (entries.length === 0) return;

			const idx = Math.max(
				0,
				entries.findIndex((e) => e.id === activeId),
			);
			if (ev.key === "j" || ev.key === "J") {
				const nextIdx = Math.min(entries.length - 1, idx + 1);
				const next = entries[nextIdx];
				if (next) {
					onOpenEntry(next);
					virtualizer.scrollToIndex(nextIdx, { align: "auto" });
				}
				if (nextIdx >= entries.length - 6 && hasNextPage && !isFetchingNextPage) {
					onLoadMore();
				}
			} else if (ev.key === "k" || ev.key === "K") {
				const prevIdx = Math.max(0, idx - 1);
				const prev = entries[prevIdx];
				if (prev) {
					onOpenEntry(prev);
					virtualizer.scrollToIndex(prevIdx, { align: "auto" });
				}
			} else if (ev.key === "s" || ev.key === "S") {
				const curr = entries[idx];
				if (curr) onToggleStar(curr);
			} else if (ev.key === "c" || ev.key === "C") {
				const curr = entries[idx];
				if (curr) onPrimaryAction(curr);
			}
		};
		window.addEventListener("keydown", onKey);
		return () => window.removeEventListener("keydown", onKey);
	}, [
		entries,
		activeId,
		hasNextPage,
		isFetchingNextPage,
		onLoadMore,
		onOpenEntry,
		onToggleStar,
		onPrimaryAction,
		virtualizer,
	]);

	const virtualItems = virtualizer.getVirtualItems();

	return (
		<div className="grid h-full grid-cols-1 overflow-hidden md:grid-cols-[360px_minmax(0,1fr)]">
			<div
				ref={setListEl}
				className="flex flex-col overflow-y-auto border-r"
				style={{
					borderColor: "var(--fl-border)",
					background: "var(--fl-surface)",
				}}
			>
				<div
					className="sticky top-0 z-10 flex shrink-0 items-center justify-between border-b px-3.5 py-2 text-[11px]"
					style={{
						borderColor: "var(--fl-rule)",
						background: "var(--fl-raised)",
						color: "var(--fl-muted)",
					}}
				>
					<span>已加载 {entries.length} 条</span>
					<span className="font-mono-num">J/K 切帖 · S 收藏 · C 复制</span>
				</div>

				<div
					style={{
						height: `${virtualizer.getTotalSize()}px`,
						width: "100%",
						position: "relative",
						flexShrink: 0,
					}}
				>
					{virtualItems.map((vRow) => {
						const entry = entries[vRow.index];
						if (!entry) return null;
						const isSelected = entry.id === activeId;
						const thumb = entry.cover_url || entry.preview_images[0]?.origin_url;
						const locked = entry.lock.kind !== "none" && !entry.lock.unlocked;
						return (
							<button
								key={entry.id}
								type="button"
								onClick={() => onOpenEntry(entry)}
								className="absolute top-0 left-0 flex w-full cursor-pointer items-start gap-2.5 border-b px-3.5 py-2.5 text-left transition-colors"
								style={{
									height: `${SPLIT_ITEM_HEIGHT}px`,
									transform: `translateY(${vRow.start}px)`,
									borderColor: "var(--fl-rule)",
									background: isSelected ? "var(--fl-accent-soft)" : "transparent",
									borderLeft: isSelected ? "3px solid var(--fl-accent)" : "3px solid transparent",
								}}
							>
								{thumb && (
									<img
										src={thumb}
										alt=""
										loading="lazy"
										className="h-11 w-14 shrink-0 rounded object-cover"
										style={{ background: "var(--fl-inset)" }}
									/>
								)}
								<div className="min-w-0 flex-1">
									<div
										className="line-clamp-2 text-[13px] font-semibold leading-snug"
										style={{ color: entry.is_read ? "var(--fl-muted)" : "var(--fl-text)" }}
									>
										{entry.title}
									</div>
									<div
										className="mt-1 flex items-center justify-between gap-2 text-[11px]"
										style={{ color: "var(--fl-muted)" }}
									>
										<span className="truncate">
											{sourceNames[entry.source_id] ?? entry.source_id} ·{" "}
											{formatRelativeTime(entry.published_at)}
										</span>
										<span className="inline-flex shrink-0 items-center gap-1">
											{locked && <Lock className="h-3 w-3" style={{ color: "var(--fl-warn)" }} />}
											{entry.is_starred && (
												<Star
													className="h-3 w-3"
													style={{ color: "var(--fl-warn)" }}
													fill="currentColor"
												/>
											)}
											<span className="font-mono-num">{entry.heat_score.toFixed(0)}</span>
										</span>
									</div>
								</div>
							</button>
						);
					})}
				</div>

				<InfiniteLoadTrigger
					compact
					hasNextPage={hasNextPage}
					isFetchingNextPage={isFetchingNextPage}
					isError={isFetchNextPageError}
					loadedCount={entries.length}
					scrollRoot={listEl}
					onLoadMore={onLoadMore}
				/>
			</div>

			<div className="overflow-y-auto p-6" style={{ background: "var(--fl-bg)" }}>
				<div
					className="mx-auto max-w-3xl rounded-xl border p-6"
					style={{
						borderColor: "var(--fl-border)",
						background: "var(--fl-surface)",
					}}
				>
					{isLoading && (
						<div className="py-12 text-center text-sm" style={{ color: "var(--fl-muted)" }}>
							加载详情中…
						</div>
					)}
					{!isLoading && detail && (
						<EntryDetailContent
							entry={detail}
							sourceLabel={sourceNames[detail.source_id] ?? detail.source_id}
						/>
					)}
					{!isLoading && !detail && (
						<div className="py-12 text-center text-sm" style={{ color: "var(--fl-muted)" }}>
							选择左侧任意条目即可在此阅读完整详情。
						</div>
					)}
				</div>
			</div>
		</div>
	);
}
