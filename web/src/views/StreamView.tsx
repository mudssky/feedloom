import { Copy, Flame, Lock, MessageSquare, Star } from "lucide-react";
import { formatMetricsLine, formatRelativeTime, getPrimaryResourceAction } from "../lib/format";
import type { EntryViewContext } from "./registry";

export function StreamView({
	entries,
	sourceNames,
	onOpenEntry,
	onToggleStar,
	onPrimaryAction,
}: EntryViewContext) {
	return (
		<div className="mx-auto flex max-w-3xl flex-col gap-3.5">
			{entries.map((entry) => {
				const action = getPrimaryResourceAction(entry);
				const locked = entry.lock.kind !== "none" && !entry.lock.unlocked;
				const sourceLabel = sourceNames[entry.source_id] ?? entry.source_id;
				const metrics = formatMetricsLine(entry.metrics);
				const previews = entry.preview_images.slice(0, 6);
				const overflow = Math.max(0, entry.image_count - previews.length);

				return (
					<article
						key={entry.id}
						onClick={() => onOpenEntry(entry)}
						onKeyDown={(ev) => {
							if (ev.key === "Enter" || ev.key === " ") {
								ev.preventDefault();
								onOpenEntry(entry);
							}
						}}
						className="cursor-pointer rounded-xl border p-4 transition-colors hover:shadow-sm"
						style={{
							borderColor: "var(--fl-border)",
							background: "var(--fl-surface)",
						}}
					>
						<div
							className="mb-2 flex items-center justify-between gap-2 text-xs"
							style={{ color: "var(--fl-muted)" }}
						>
							<div className="flex items-center gap-2">
								<span
									className="rounded-full px-2 py-0.5 font-medium"
									style={{ background: "var(--fl-accent-soft)", color: "var(--fl-accent)" }}
								>
									{sourceLabel}
								</span>
								{entry.author && <span className="font-medium text-current">{entry.author}</span>}
								<span>{formatRelativeTime(entry.published_at)}</span>
							</div>
							<div className="flex items-center gap-2">
								{locked && (
									<span
										className="inline-flex items-center gap-0.5 rounded-full px-2 py-0.5 font-semibold"
										style={{ background: "var(--fl-warn-soft)", color: "var(--fl-warn)" }}
									>
										<Lock className="h-3 w-3" />
										{entry.lock.cost > 0 ? `${entry.lock.cost}币` : "需解锁"}
									</span>
								)}
								<span className="font-mono-num inline-flex items-center gap-0.5">
									<Flame className="h-3.5 w-3.5" />
									{entry.heat_score.toFixed(1)}
								</span>
							</div>
						</div>

						<h3
							className="text-base font-bold leading-snug"
							style={{ color: entry.is_read ? "var(--fl-muted)" : "var(--fl-text)" }}
						>
							{entry.title}
						</h3>

						{entry.summary && (
							<p
								className="mt-1.5 line-clamp-3 text-sm leading-relaxed"
								style={{ color: "var(--fl-muted)" }}
							>
								{entry.summary}
							</p>
						)}

						{previews.length > 0 && (
							<div className="mt-3 grid grid-cols-3 gap-2">
								{previews.map((img, i) => {
									const src = img.media_url || img.origin_url;
									return (
										<div
											key={img.id}
											className="relative aspect-[4/3] overflow-hidden rounded-lg"
											style={{ background: "var(--fl-inset)" }}
										>
											{src && (
												<img
													src={src}
													alt=""
													loading="lazy"
													className="h-full w-full object-cover"
												/>
											)}
											{i === previews.length - 1 && overflow > 0 && (
												<div className="absolute inset-0 flex items-center justify-center bg-black/55 text-base font-bold text-white">
													+{overflow}
												</div>
											)}
										</div>
									);
								})}
							</div>
						)}

						{action && (
							<div
								className="mt-3 flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3 py-2"
								style={{
									borderColor: "var(--fl-rule)",
									background: "var(--fl-raised)",
								}}
							>
								<span className="truncate text-xs font-medium">
									{locked
										? "首屏只读预览 · 点击查看锁定详情"
										: entry.resources[0]?.label || entry.resources[0]?.url}
								</span>
								<button
									type="button"
									onClick={(ev) => {
										ev.stopPropagation();
										onPrimaryAction(entry);
									}}
									className="inline-flex cursor-pointer items-center gap-1 rounded-md px-2.5 py-1 text-xs font-semibold"
									style={
										action.kind === "locked"
											? { background: "var(--fl-warn-soft)", color: "var(--fl-warn)" }
											: { background: "var(--fl-accent)", color: "var(--fl-accent-fg)" }
									}
								>
									{action.kind === "locked" ? (
										<Lock className="h-3 w-3" />
									) : (
										<Copy className="h-3 w-3" />
									)}
									{action.label}
								</button>
							</div>
						)}

						<div
							className="mt-3 flex items-center justify-between border-t pt-2.5 text-xs"
							style={{ borderColor: "var(--fl-rule)", color: "var(--fl-muted)" }}
						>
							<span>{metrics || `${entry.resource_count} 个资源`}</span>
							<div className="flex items-center gap-3">
								<span className="inline-flex items-center gap-1">
									<MessageSquare className="h-3.5 w-3.5" />
									{entry.comment_count}
								</span>
								<button
									type="button"
									onClick={(ev) => {
										ev.stopPropagation();
										onToggleStar(entry);
									}}
									className="inline-flex cursor-pointer items-center gap-1 rounded-md border px-2 py-0.5"
									style={{
										borderColor: "var(--fl-border)",
										color: entry.is_starred ? "var(--fl-warn)" : "var(--fl-muted)",
									}}
								>
									<Star className="h-3 w-3" fill={entry.is_starred ? "currentColor" : "none"} />
									{entry.is_starred ? "已收藏" : "收藏"}
								</button>
							</div>
						</div>
					</article>
				);
			})}
		</div>
	);
}
