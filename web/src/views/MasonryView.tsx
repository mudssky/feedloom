import { Copy, Flame, Image as ImageIcon, Lock, Star } from "lucide-react";
import { formatMetricsLine, formatRelativeTime, getPrimaryResourceAction } from "../lib/format";
import type { EntryViewContext } from "./registry";

export function MasonryView({
	entries,
	sourceNames,
	onOpenEntry,
	onToggleStar,
	onPrimaryAction,
}: EntryViewContext) {
	return (
		<div className="fl-masonry">
			{entries.map((entry) => {
				const coverSrc = entry.cover_url || entry.preview_images[0]?.origin_url || null;
				const action = getPrimaryResourceAction(entry);
				const locked = entry.lock.kind !== "none" && !entry.lock.unlocked;
				const sourceLabel = sourceNames[entry.source_id] ?? entry.source_id;
				const metrics = formatMetricsLine(entry.metrics);

				if (!coverSrc) {
					// Compact text-card fallback for imageless index entries.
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
							className="mb-3.5 cursor-pointer break-inside-avoid rounded-xl border p-3.5 transition-shadow hover:shadow-md"
							style={{
								borderColor: "var(--fl-border)",
								background: "var(--fl-surface)",
							}}
						>
							<div className="mb-2 flex items-center justify-between gap-2 text-xs">
								<span
									className="rounded-full px-2 py-0.5 font-medium"
									style={{ background: "var(--fl-accent-soft)", color: "var(--fl-accent)" }}
								>
									{sourceLabel}
								</span>
								<span
									className="font-mono-num inline-flex items-center gap-0.5"
									style={{ color: "var(--fl-muted)" }}
								>
									<Flame className="h-3 w-3" />
									{entry.heat_score.toFixed(1)}
								</span>
							</div>
							<h3
								className="line-clamp-3 text-sm font-semibold leading-snug"
								style={{ color: entry.is_read ? "var(--fl-muted)" : "var(--fl-text)" }}
							>
								{entry.title}
							</h3>
							{metrics && (
								<div className="mt-1.5 text-xs" style={{ color: "var(--fl-muted)" }}>
									{metrics}
								</div>
							)}
							<div className="mt-3 flex items-center justify-between gap-2">
								{action ? (
									<button
										type="button"
										onClick={(ev) => {
											ev.stopPropagation();
											onPrimaryAction(entry);
										}}
										className="inline-flex cursor-pointer items-center gap-1 rounded-md px-2.5 py-1 text-xs font-semibold"
										style={{ background: "var(--fl-accent)", color: "var(--fl-accent-fg)" }}
									>
										<Copy className="h-3 w-3" />
										{action.label}
									</button>
								) : (
									<span className="text-xs" style={{ color: "var(--fl-muted)" }}>
										{formatRelativeTime(entry.published_at)}
									</span>
								)}
								<button
									type="button"
									aria-label={entry.is_starred ? "取消收藏" : "收藏"}
									onClick={(ev) => {
										ev.stopPropagation();
										onToggleStar(entry);
									}}
									className="cursor-pointer rounded-md border p-1"
									style={{
										borderColor: "var(--fl-border)",
										color: entry.is_starred ? "var(--fl-warn)" : "var(--fl-muted)",
									}}
								>
									<Star className="h-3.5 w-3.5" fill={entry.is_starred ? "currentColor" : "none"} />
								</button>
							</div>
						</article>
					);
				}

				const aspectStyle =
					entry.cover_width > 0 && entry.cover_height > 0
						? { aspectRatio: `${entry.cover_width} / ${entry.cover_height}` }
						: undefined;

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
						className="group mb-3.5 cursor-pointer break-inside-avoid overflow-hidden rounded-xl border transition-all hover:-translate-y-0.5 hover:shadow-lg"
						style={{
							borderColor: "var(--fl-border)",
							background: "var(--fl-surface)",
						}}
					>
						<div className="relative overflow-hidden" style={{ background: "var(--fl-inset)" }}>
							<img
								src={coverSrc}
								alt=""
								loading="lazy"
								className="block h-auto w-full object-cover"
								style={aspectStyle}
							/>

							{/* Minimal resting corner badges */}
							<div className="absolute top-2 right-2 flex items-center gap-1">
								{locked && (
									<span className="inline-flex items-center gap-0.5 rounded-full bg-amber-700/90 px-2 py-0.5 text-[11px] font-semibold text-white backdrop-blur-sm">
										<Lock className="h-2.5 w-2.5" />
										{entry.lock.cost > 0 ? `${entry.lock.cost}币` : "锁"}
									</span>
								)}
								{entry.image_count > 1 && (
									<span className="inline-flex items-center gap-0.5 rounded-full bg-black/65 px-2 py-0.5 text-[11px] font-medium text-white backdrop-blur-sm">
										<ImageIcon className="h-2.5 w-2.5" />
										{entry.image_count}
									</span>
								)}
							</div>

							{/* Desktop hover quick actions (hidden at rest to preserve visual breathing room) */}
							<div className="pointer-events-none absolute inset-x-2 bottom-2 flex translate-y-1 justify-end gap-1.5 opacity-0 transition-all group-hover:pointer-events-auto group-hover:translate-y-0 group-hover:opacity-100">
								{action && (
									<button
										type="button"
										onClick={(ev) => {
											ev.stopPropagation();
											onPrimaryAction(entry);
										}}
										className="inline-flex cursor-pointer items-center gap-1 rounded-full px-2.5 py-1 text-[11.5px] font-semibold shadow-md backdrop-blur-sm"
										style={
											action.kind === "locked"
												? { background: "#b45309", color: "#fff" }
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
								)}
								<button
									type="button"
									aria-label={entry.is_starred ? "取消收藏" : "收藏"}
									onClick={(ev) => {
										ev.stopPropagation();
										onToggleStar(entry);
									}}
									className="cursor-pointer rounded-full bg-black/75 p-1.5 text-white shadow-md backdrop-blur-sm"
								>
									<Star className="h-3.5 w-3.5" fill={entry.is_starred ? "currentColor" : "none"} />
								</button>
							</div>
						</div>

						<div className="p-3">
							<h3
								className="line-clamp-2 text-[13.5px] font-semibold leading-snug"
								style={{ color: entry.is_read ? "var(--fl-muted)" : "var(--fl-text)" }}
							>
								{entry.title}
							</h3>
							<div
								className="mt-2 flex items-center justify-between gap-2 text-[11.5px]"
								style={{ color: "var(--fl-muted)" }}
							>
								<span className="truncate">
									{entry.author || sourceLabel} · {formatRelativeTime(entry.published_at)}
								</span>
								<span className="font-mono-num shrink-0">{entry.heat_score.toFixed(0)}</span>
							</div>
						</div>
					</article>
				);
			})}
		</div>
	);
}
