import { describe, expect, it } from "vitest";
import type { EntrySummary } from "../api/client";
import {
	computeSinceISO,
	formatBytes,
	formatMetricsLine,
	formatRelativeTime,
	getPrimaryResourceAction,
} from "./format";

function makeEntry(overrides: Partial<EntrySummary> = {}): EntrySummary {
	return {
		id: "01942000-0000-7000-8000-000000000001",
		source_id: "demo",
		subscription_id: "01942000-0000-7000-8000-000000000002",
		external_id: "ext-1",
		url: "https://example.com/1",
		title: "Test Entry",
		author: "alice",
		summary: "summary",
		cover_width: 0,
		cover_height: 0,
		image_count: 0,
		resource_count: 0,
		comment_count: 0,
		published_at: "2027-01-01T00:00:00Z",
		fetched_at: "2027-01-01T00:00:00Z",
		heat_score: 50,
		metrics: {},
		detail_state: "fetched",
		tags: [],
		extra: {},
		lock: { kind: "none", unlocked: true, cost: 0, currency: "", currency_label: "" },
		is_read: false,
		is_starred: false,
		is_ignored: false,
		preview_images: [],
		resources: [],
		...overrides,
	};
}

describe("format utilities", () => {
	it("formats byte sizes cleanly", () => {
		expect(formatBytes(0)).toBe("");
		expect(formatBytes(512)).toBe("512 B");
		expect(formatBytes(1024 * 1024 * 1.5)).toBe("1.5 MiB");
		expect(formatBytes(1024 ** 3 * 2.4)).toBe("2.4 GiB");
	});

	it("computes relative time and since windows", () => {
		const now = Date.parse("2027-01-15T12:00:00Z");
		expect(formatRelativeTime("2027-01-15T11:59:30Z", now)).toBe("刚刚");
		expect(formatRelativeTime("2027-01-15T09:00:00Z", now)).toBe("3 小时前");
		expect(formatRelativeTime("2027-01-10T12:00:00Z", now)).toBe("5 天前");
		expect(computeSinceISO("all", now)).toBeUndefined();
		expect(computeSinceISO("7d", now)).toBe("2027-01-08T12:00:00.000Z");
	});

	it("derives primary resource action for locked, magnet, and pan+code entries", () => {
		const locked = makeEntry({
			lock: { kind: "purchase", unlocked: false, cost: 5, currency: "sp", currency_label: "币" },
		});
		expect(getPrimaryResourceAction(locked)).toEqual({
			kind: "locked",
			label: "需解锁 (5币)",
		});

		const pan = makeEntry({
			resources: [
				{
					id: "r1",
					kind: "pan",
					label: "网盘",
					url: "https://pan.example.com/s/1",
					access_code: "abcd",
					source_location: "post",
					handled: false,
					extra: {},
				},
			],
		});
		expect(getPrimaryResourceAction(pan)).toEqual({
			kind: "copy",
			label: "复制网盘+abcd",
			copyText: "https://pan.example.com/s/1 提取码: abcd",
		});
	});

	it("formats metrics summary line", () => {
		expect(formatMetricsLine({ seeders: 120, completed: 500, size_bytes: 1024 ** 3 })).toBe(
			"做种 120 · 完成 500 · 1.0 GiB",
		);
	});
});
