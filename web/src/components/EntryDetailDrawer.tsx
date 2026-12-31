import { Star, X } from "lucide-react";
import { useEffect } from "react";
import { useEntryDetail, useUpdateEntryState } from "../api/client";
import { useUIStore } from "../store/ui";
import { EntryDetailContent } from "./EntryDetailContent";

interface Props {
	sourceNames: Record<string, string>;
}

export function EntryDetailDrawer({ sourceNames }: Props) {
	const entryId = useUIStore((s) => s.drawerEntryId);
	const closeDrawer = useUIStore((s) => s.closeDrawer);
	const { data: entry, isLoading, error } = useEntryDetail(entryId);
	const updateState = useUpdateEntryState();

	useEffect(() => {
		const onKey = (ev: KeyboardEvent) => {
			if (ev.key === "Escape") closeDrawer();
		};
		window.addEventListener("keydown", onKey);
		return () => window.removeEventListener("keydown", onKey);
	}, [closeDrawer]);

	if (!entryId) return null;

	return (
		<>
			<button
				type="button"
				aria-label="关闭抽屉遮罩"
				onClick={closeDrawer}
				className="fixed inset-0 z-40 cursor-default bg-black/40"
			/>
			<aside
				aria-label="条目详情抽屉"
				className="fixed top-0 right-0 bottom-0 z-50 flex w-[min(740px,94vw)] flex-col border-l shadow-2xl"
				style={{
					background: "var(--fl-surface)",
					borderColor: "var(--fl-border)",
				}}
			>
				<header
					className="flex items-center justify-between gap-2 border-b px-4 py-3"
					style={{
						borderColor: "var(--fl-rule)",
						background: "var(--fl-raised)",
					}}
				>
					<span className="truncate text-sm font-semibold">
						{entry ? `${sourceNames[entry.source_id] ?? entry.source_id} · 详情` : "加载详情…"}
					</span>
					<div className="flex items-center gap-2">
						{entry && (
							<button
								type="button"
								onClick={() =>
									updateState.mutate({
										entryId: entry.id,
										body: { is_starred: !entry.is_starred },
									})
								}
								className="inline-flex cursor-pointer items-center gap-1 rounded-md border px-2.5 py-1 text-xs font-medium"
								style={{
									borderColor: "var(--fl-border)",
									background: "var(--fl-surface)",
								}}
							>
								<Star className="h-3.5 w-3.5" fill={entry.is_starred ? "currentColor" : "none"} />
								{entry.is_starred ? "已收藏" : "收藏"}
							</button>
						)}
						<button
							type="button"
							onClick={closeDrawer}
							className="inline-flex cursor-pointer items-center gap-1 rounded-md border px-2.5 py-1 text-xs font-medium"
							style={{
								borderColor: "var(--fl-border)",
								background: "var(--fl-surface)",
							}}
						>
							<X className="h-3.5 w-3.5" />
							关闭
						</button>
					</div>
				</header>

				<div className="flex-1 overflow-y-auto px-5 py-5">
					{isLoading && (
						<div className="py-12 text-center text-sm" style={{ color: "var(--fl-muted)" }}>
							正在加载完整条目详情…
						</div>
					)}
					{error && (
						<div className="py-12 text-center text-sm" style={{ color: "var(--fl-danger)" }}>
							加载失败：{error.message}
						</div>
					)}
					{entry && (
						<EntryDetailContent
							entry={entry}
							sourceLabel={sourceNames[entry.source_id] ?? entry.source_id}
						/>
					)}
				</div>
			</aside>
		</>
	);
}
