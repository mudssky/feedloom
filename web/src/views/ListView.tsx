import { Copy, Lock, Star } from "lucide-react";
import { formatMetricsLine, formatRelativeTime, getPrimaryResourceAction } from "../lib/format";
import type { EntryViewContext } from "./registry";

export function ListView({
	entries,
	sourceNames,
	onOpenEntry,
	onToggleStar,
	onPrimaryAction,
}: EntryViewContext) {
	return (
		<div
			className="overflow-x-auto rounded-xl border"
			style={{
				borderColor: "var(--fl-border)",
				background: "var(--fl-surface)",
			}}
		>
			<table className="w-full border-collapse text-left text-sm">
				<thead>
					<tr
						className="border-b text-xs font-semibold"
						style={{
							borderColor: "var(--fl-border)",
							background: "var(--fl-raised)",
							color: "var(--fl-muted)",
						}}
					>
						<th className="w-[46%] px-3.5 py-2.5">条目与标签</th>
						<th className="px-3 py-2.5">来源 / 指标</th>
						<th className="px-3 py-2.5">热度</th>
						<th className="px-3 py-2.5">时间</th>
						<th className="px-3.5 py-2.5 text-right">快捷直取</th>
					</tr>
				</thead>
				<tbody>
					{entries.map((entry) => {
						const action = getPrimaryResourceAction(entry);
						const metrics = formatMetricsLine(entry.metrics);
						const sourceLabel = sourceNames[entry.source_id] ?? entry.source_id;
						const locked = entry.lock.kind !== "none" && !entry.lock.unlocked;
						return (
							<tr
								key={entry.id}
								onClick={() => onOpenEntry(entry)}
								className="cursor-pointer border-b transition-colors last:border-b-0 hover:bg-black/[0.025] dark:hover:bg-white/[0.03]"
								style={{ borderColor: "var(--fl-rule)" }}
							>
								<td className="px-3.5 py-2.5 align-middle">
									<div
										className="font-semibold leading-snug"
										style={{ color: entry.is_read ? "var(--fl-muted)" : "var(--fl-text)" }}
									>
										{entry.title}
									</div>
									<div className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px]">
										{entry.tags.slice(0, 4).map((t) => (
											<span
												key={t}
												className="rounded-full px-2 py-0.5"
												style={{ background: "var(--fl-inset)", color: "var(--fl-muted)" }}
											>
												{t}
											</span>
										))}
										{locked && (
											<span
												className="inline-flex items-center gap-0.5 rounded-full px-2 py-0.5 font-semibold"
												style={{ background: "var(--fl-warn-soft)", color: "var(--fl-warn)" }}
											>
												<Lock className="h-2.5 w-2.5" />
												{entry.lock.cost > 0
													? `${entry.lock.cost}${entry.lock.currency_label || "币"}`
													: entry.lock.kind}
											</span>
										)}
									</div>
								</td>
								<td className="px-3 py-2.5 align-middle">
									<div className="text-xs font-semibold">{sourceLabel}</div>
									{metrics && (
										<div className="mt-0.5 text-[11.5px]" style={{ color: "var(--fl-muted)" }}>
											{metrics}
										</div>
									)}
								</td>
								<td className="font-mono-num px-3 py-2.5 align-middle text-xs font-semibold">
									{entry.heat_score.toFixed(1)}
								</td>
								<td
									className="whitespace-nowrap px-3 py-2.5 align-middle text-xs"
									style={{ color: "var(--fl-muted)" }}
								>
									{formatRelativeTime(entry.published_at)}
								</td>
								<td className="px-3.5 py-2.5 align-middle">
									<div className="flex items-center justify-end gap-1.5 whitespace-nowrap">
										{action && (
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
										)}
										<button
											type="button"
											aria-label={entry.is_starred ? "取消收藏" : "收藏"}
											onClick={(ev) => {
												ev.stopPropagation();
												onToggleStar(entry);
											}}
											className="cursor-pointer rounded-md border p-1.5"
											style={{
												borderColor: "var(--fl-border)",
												color: entry.is_starred ? "var(--fl-warn)" : "var(--fl-muted)",
											}}
										>
											<Star
												className="h-3.5 w-3.5"
												fill={entry.is_starred ? "currentColor" : "none"}
											/>
										</button>
									</div>
								</td>
							</tr>
						);
					})}
				</tbody>
			</table>
		</div>
	);
}
