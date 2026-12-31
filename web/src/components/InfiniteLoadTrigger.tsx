import { Loader2, RefreshCw } from "lucide-react";
import { useEffect, useRef } from "react";

export interface InfiniteLoadTriggerProps {
	hasNextPage: boolean;
	isFetchingNextPage: boolean;
	isError?: boolean;
	loadedCount: number;
	scrollRoot?: HTMLElement | null;
	onLoadMore: () => void;
	rootMargin?: string;
	compact?: boolean;
}

/**
 * Automatically triggers pagination before the user hits the bottom of the
 * scroll container via IntersectionObserver. Falls back to a manual button
 * only on error retry or environments without IntersectionObserver.
 */
export function InfiniteLoadTrigger({
	hasNextPage,
	isFetchingNextPage,
	isError = false,
	loadedCount,
	scrollRoot = null,
	onLoadMore,
	rootMargin = "360px 0px",
	compact = false,
}: InfiniteLoadTriggerProps) {
	const sentinelRef = useRef<HTMLDivElement | null>(null);
	const onLoadMoreRef = useRef(onLoadMore);
	onLoadMoreRef.current = onLoadMore;

	const supportsIO = typeof IntersectionObserver !== "undefined";

	useEffect(() => {
		const el = sentinelRef.current;
		if (!el || loadedCount === 0 || !hasNextPage || isFetchingNextPage || isError || !supportsIO) {
			return;
		}

		const observer = new IntersectionObserver(
			(entries) => {
				if (entries.some((entry) => entry.isIntersecting)) {
					onLoadMoreRef.current();
				}
			},
			{
				root: scrollRoot,
				rootMargin,
				threshold: 0,
			},
		);
		observer.observe(el);
		return () => observer.disconnect();
	}, [hasNextPage, isFetchingNextPage, isError, scrollRoot, rootMargin, supportsIO, loadedCount]);

	if (loadedCount === 0) {
		return null;
	}

	const padClass = compact ? "py-3 px-3 text-[11px]" : "mt-5 py-3 text-xs";

	return (
		<div
			ref={sentinelRef}
			className={`flex items-center justify-center gap-2 text-center ${padClass}`}
			style={{ color: "var(--fl-muted)" }}
		>
			{isFetchingNextPage ? (
				<>
					<Loader2 className="h-3.5 w-3.5 animate-spin" />
					<span>正在自动加载更多…（已加载 {loadedCount} 条）</span>
				</>
			) : isError ? (
				<button
					type="button"
					onClick={() => onLoadMore()}
					className="inline-flex cursor-pointer items-center gap-1.5 rounded-md border px-3 py-1.5 font-medium transition-colors"
					style={{
						borderColor: "var(--fl-border)",
						background: "var(--fl-surface)",
						color: "var(--fl-danger)",
					}}
				>
					<RefreshCw className="h-3.5 w-3.5" />
					<span>加载失败，点击重试</span>
				</button>
			) : hasNextPage ? (
				supportsIO ? (
					<span>已加载 {loadedCount} 条 · 向下滚动自动加载</span>
				) : (
					<button
						type="button"
						onClick={() => onLoadMore()}
						className="cursor-pointer rounded-md border px-3.5 py-1.5 font-semibold"
						style={{
							borderColor: "var(--fl-border)",
							background: "var(--fl-surface)",
							color: "var(--fl-text)",
						}}
					>
						加载更多（已加载 {loadedCount} 条）
					</button>
				)
			) : (
				<span>已全部加载完，共 {loadedCount} 条</span>
			)}
		</div>
	);
}
