import type { EntryResource, EntrySummary } from "../api/client";

export interface PrimaryAction {
	kind: "copy" | "locked";
	label: string;
	copyText?: string;
}

/** Format byte sizes into concise human-readable KiB/MiB/GiB strings. */
export function formatBytes(bytes: number | null | undefined): string {
	if (!bytes || bytes <= 0) return "";
	const units = ["B", "KiB", "MiB", "GiB", "TiB"];
	let val = bytes;
	let idx = 0;
	while (val >= 1024 && idx < units.length - 1) {
		val /= 1024;
		idx += 1;
	}
	return `${val >= 10 || idx === 0 ? val.toFixed(0) : val.toFixed(1)} ${units[idx]}`;
}

/** Format ISO timestamps into concise Chinese relative labels. */
export function formatRelativeTime(iso: string, nowMs = Date.now()): string {
	const ts = Date.parse(iso);
	if (Number.isNaN(ts)) return iso;
	const diffSec = Math.max(0, Math.floor((nowMs - ts) / 1000));
	if (diffSec < 60) return "刚刚";
	const diffMin = Math.floor(diffSec / 60);
	if (diffMin < 60) return `${diffMin} 分钟前`;
	const diffHour = Math.floor(diffMin / 60);
	if (diffHour < 24) return `${diffHour} 小时前`;
	const diffDay = Math.floor(diffHour / 24);
	if (diffDay < 30) return `${diffDay} 天前`;
	return new Date(ts).toISOString().slice(0, 10);
}

/** Build an ISO timestamp N days in the past for time-window filtering. */
export function computeSinceISO(
	windowKey: "all" | "7d" | "14d",
	nowMs = Date.now(),
): string | undefined {
	if (windowKey === "all") return undefined;
	const days = windowKey === "7d" ? 7 : 14;
	return new Date(nowMs - days * 24 * 60 * 60 * 1000).toISOString();
}

/** Format a resource into clipboard text (including access_code when present). */
export function formatResourceCopyText(res: EntryResource): string {
	return res.access_code ? `${res.url} 提取码: ${res.access_code}` : res.url;
}

/** Determine the primary one-click action for list rows, masonry hover, and stream cards. */
export function getPrimaryResourceAction(entry: EntrySummary): PrimaryAction | null {
	if (entry.lock.kind !== "none" && !entry.lock.unlocked) {
		const costLabel =
			entry.lock.cost > 0 ? ` (${entry.lock.cost}${entry.lock.currency_label || "币"})` : "";
		return { kind: "locked", label: `需解锁${costLabel}` };
	}
	if (entry.resources.length === 0) return null;
	const first = entry.resources[0];
	const copyText = formatResourceCopyText(first);
	if (first.kind === "magnet") {
		return { kind: "copy", label: "复制磁力", copyText };
	}
	if (first.kind === "pan") {
		return {
			kind: "copy",
			label: first.access_code ? `复制网盘+${first.access_code}` : "复制网盘",
			copyText,
		};
	}
	if (first.kind === "torrent") {
		return { kind: "copy", label: "复制种子", copyText };
	}
	return { kind: "copy", label: "复制链接", copyText };
}

/** Format key metrics from metrics_json into a compact single-line summary. */
export function formatMetricsLine(metrics: Record<string, unknown>): string {
	const parts: string[] = [];
	if (typeof metrics.seeders === "number") parts.push(`做种 ${metrics.seeders}`);
	if (typeof metrics.completed === "number") parts.push(`完成 ${metrics.completed}`);
	if (typeof metrics.size_bytes === "number" && metrics.size_bytes > 0) {
		parts.push(formatBytes(metrics.size_bytes));
	}
	if (typeof metrics.views === "number") parts.push(`浏览 ${metrics.views}`);
	if (typeof metrics.replies === "number") parts.push(`回复 ${metrics.replies}`);
	return parts.join(" · ");
}

export async function copyToClipboard(text: string): Promise<boolean> {
	try {
		if (navigator.clipboard?.writeText) {
			await navigator.clipboard.writeText(text);
			return true;
		}
	} catch {
		// Fall through to execCommand fallback.
	}
	return false;
}
