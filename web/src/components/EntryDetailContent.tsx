import { Copy, ExternalLink, Lock, MessageSquare, Unlock } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import type { EntryDetail } from "../api/client";
import {
	copyToClipboard,
	formatBytes,
	formatMetricsLine,
	formatRelativeTime,
	formatResourceCopyText,
} from "../lib/format";

interface Props {
	entry: EntryDetail;
	sourceLabel: string;
}

export function EntryDetailContent({ entry, sourceLabel }: Props) {
	const [lightboxUrl, setLightboxUrl] = useState<string | null>(null);
	const locked = entry.lock.kind !== "none" && !entry.lock.unlocked;
	const metricsLine = formatMetricsLine(entry.metrics);

	const handleCopy = async (text: string, label: string) => {
		const ok = await copyToClipboard(text);
		if (ok) {
			toast.success(`已复制：${label}`);
		} else {
			toast.info(text);
		}
	};

	return (
		<div className="space-y-4">
			<div className="flex flex-wrap items-center gap-1.5">
				<span
					className="rounded-full px-2.5 py-0.5 text-xs font-medium"
					style={{ background: "var(--fl-accent-soft)", color: "var(--fl-accent)" }}
				>
					{sourceLabel}
				</span>
				{entry.tags.map((tag) => (
					<span
						key={tag}
						className="rounded-full px-2 py-0.5 text-xs"
						style={{ background: "var(--fl-inset)", color: "var(--fl-muted)" }}
					>
						{tag}
					</span>
				))}
				{locked ? (
					<span
						className="inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-xs font-semibold"
						style={{ background: "var(--fl-warn-soft)", color: "var(--fl-warn)" }}
					>
						<Lock className="h-3 w-3" />
						待解锁
						{entry.lock.cost > 0 ? ` ${entry.lock.cost}${entry.lock.currency_label || "币"}` : ""}
					</span>
				) : entry.lock.kind !== "none" ? (
					<span
						className="inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-xs font-medium"
						style={{ background: "var(--fl-accent-soft)", color: "var(--fl-accent)" }}
					>
						<Unlock className="h-3 w-3" />
						已解锁
					</span>
				) : null}
			</div>

			<div>
				<h2 className="text-lg font-bold leading-snug">{entry.title}</h2>
				<div
					className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs"
					style={{ color: "var(--fl-muted)" }}
				>
					{entry.author && <span>作者：{entry.author}</span>}
					<span>{formatRelativeTime(entry.published_at)}</span>
					<span className="font-mono-num">热度 {entry.heat_score.toFixed(1)}</span>
					{metricsLine && <span>{metricsLine}</span>}
					{entry.url && (
						<a
							href={entry.url}
							target="_blank"
							rel="noopener noreferrer"
							className="inline-flex items-center gap-1 underline-offset-2 hover:underline"
							style={{ color: "var(--fl-info)" }}
						>
							原文链接
							<ExternalLink className="h-3 w-3" />
						</a>
					)}
				</div>
			</div>

			{locked && (
				<div
					className="rounded-lg border p-3.5 text-sm"
					style={{
						borderColor: "var(--fl-warn)",
						background: "var(--fl-warn-soft)",
					}}
				>
					<div className="font-semibold" style={{ color: "var(--fl-warn)" }}>
						受保护 / 收费隐藏内容（第一轮同步严格只读未消费）
					</div>
					<p className="mt-1 text-xs" style={{ color: "var(--fl-muted)" }}>
						当前条目锁类型为 <span className="font-mono-num">{entry.lock.kind}</span>
						{entry.lock.cost > 0
							? `，预计消耗 ${entry.lock.cost} ${entry.lock.currency_label || "币"}`
							: ""}
						。按需安全解锁通道将于 M3 接入账号预算闸门后开放一键触发。
					</p>
				</div>
			)}

			{entry.resources.length > 0 && (
				<section className="space-y-2">
					<h3
						className="text-xs font-bold uppercase tracking-wider"
						style={{ color: "var(--fl-muted)" }}
					>
						结构化资源线索（{entry.resources.length}）
					</h3>
					{entry.resources.map((res) => {
						const copyVal = formatResourceCopyText(res);
						return (
							<div
								key={res.id}
								className="flex flex-wrap items-center justify-between gap-2 rounded-lg border p-2.5"
								style={{
									borderColor: "var(--fl-border)",
									background: "var(--fl-raised)",
								}}
							>
								<div className="min-w-0 flex-1">
									<div className="flex flex-wrap items-center gap-1.5 text-xs font-semibold">
										<span
											className="rounded px-1.5 py-0.5 uppercase"
											style={{
												background: "var(--fl-accent-soft)",
												color: "var(--fl-accent)",
											}}
										>
											{res.kind}
										</span>
										<span>{res.label || res.kind}</span>
										{res.size_bytes ? (
											<span className="font-mono-num" style={{ color: "var(--fl-muted)" }}>
												{formatBytes(res.size_bytes)}
											</span>
										) : null}
										{res.access_code && (
											<span
												className="font-mono-num rounded px-1.5 py-0.5"
												style={{
													background: "var(--fl-info-soft)",
													color: "var(--fl-info)",
												}}
											>
												提取码: {res.access_code}
											</span>
										)}
									</div>
									<div
										className="font-mono-num mt-1 break-all text-[11px]"
										style={{ color: "var(--fl-muted)" }}
									>
										{res.url}
									</div>
								</div>
								<button
									type="button"
									onClick={() => void handleCopy(copyVal, res.label || res.kind)}
									className="inline-flex cursor-pointer items-center gap-1 rounded-md px-2.5 py-1.5 text-xs font-semibold"
									style={{
										background: "var(--fl-accent)",
										color: "var(--fl-accent-fg)",
									}}
								>
									<Copy className="h-3.5 w-3.5" />
									{res.access_code ? "复制链接+码" : "复制"}
								</button>
							</div>
						);
					})}
				</section>
			)}

			{(entry.body_text || entry.summary) && (
				<section className="space-y-2">
					<h3
						className="text-xs font-bold uppercase tracking-wider"
						style={{ color: "var(--fl-muted)" }}
					>
						正文内容
					</h3>
					<div className="whitespace-pre-line text-sm leading-7">
						{entry.body_text || entry.summary}
					</div>
				</section>
			)}

			{entry.images.length > 0 && (
				<section className="space-y-2">
					<h3
						className="text-xs font-bold uppercase tracking-wider"
						style={{ color: "var(--fl-muted)" }}
					>
						图片画廊（{entry.images.length} 张）
					</h3>
					<div className="grid grid-cols-2 gap-2.5">
						{entry.images.map((img) => {
							const src = img.media_url || img.origin_url;
							if (!src) return null;
							return (
								<button
									key={img.id}
									type="button"
									onClick={() => setLightboxUrl(src)}
									className="cursor-pointer overflow-hidden rounded-lg border text-left"
									style={{
										borderColor: "var(--fl-border)",
										background: "var(--fl-inset)",
									}}
								>
									<img
										src={src}
										alt=""
										loading="lazy"
										className="h-auto w-full object-cover"
										style={
											img.width > 0 && img.height > 0
												? { aspectRatio: `${img.width} / ${img.height}` }
												: undefined
										}
									/>
								</button>
							);
						})}
					</div>
				</section>
			)}

			{entry.comments.length > 0 && (
				<section className="space-y-2">
					<h3
						className="inline-flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider"
						style={{ color: "var(--fl-muted)" }}
					>
						<MessageSquare className="h-3.5 w-3.5" />
						评论快照（{entry.comments.length}）
					</h3>
					{entry.comments.map((c) => {
						const author = typeof c.author === "string" ? c.author : "匿名";
						const content = typeof c.content === "string" ? c.content : JSON.stringify(c);
						const commentKey = `${author}:${content.slice(0, 48)}`;
						return (
							<div
								key={commentKey}
								className="rounded-lg border p-2.5 text-xs"
								style={{
									borderColor: "var(--fl-rule)",
									background: "var(--fl-raised)",
								}}
							>
								<div className="font-semibold">{author}</div>
								<div className="mt-1 leading-relaxed" style={{ color: "var(--fl-muted)" }}>
									{content}
								</div>
							</div>
						);
					})}
				</section>
			)}

			{lightboxUrl && (
				<button
					type="button"
					onClick={() => setLightboxUrl(null)}
					className="fixed inset-0 z-50 flex cursor-zoom-out items-center justify-center bg-black/80 p-6"
					aria-label="关闭大图预览"
				>
					<img
						src={lightboxUrl}
						alt=""
						className="max-h-[90vh] max-w-[92vw] rounded-lg object-contain shadow-2xl"
					/>
				</button>
			)}
		</div>
	);
}
