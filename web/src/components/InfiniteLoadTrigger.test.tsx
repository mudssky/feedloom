import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { InfiniteLoadTrigger } from "./InfiniteLoadTrigger";

describe("InfiniteLoadTrigger", () => {
	let observeCallback: IntersectionObserverCallback | null = null;
	const originalIO = globalThis.IntersectionObserver;

	beforeEach(() => {
		observeCallback = null;
		class MockIntersectionObserver implements IntersectionObserver {
			readonly root = null;
			readonly rootMargin = "0px";
			readonly thresholds = [0];
			constructor(cb: IntersectionObserverCallback) {
				observeCallback = cb;
			}
			disconnect = vi.fn();
			observe = vi.fn();
			takeRecords = vi.fn(() => []);
			unobserve = vi.fn();
		}
		globalThis.IntersectionObserver = MockIntersectionObserver;
	});

	afterEach(() => {
		cleanup();
		globalThis.IntersectionObserver = originalIO;
	});

	it("automatically invokes onLoadMore when sentinel enters viewport", () => {
		const onLoadMore = vi.fn();
		render(
			<InfiniteLoadTrigger
				hasNextPage
				isFetchingNextPage={false}
				loadedCount={50}
				onLoadMore={onLoadMore}
			/>,
		);

		expect(observeCallback).not.toBeNull();
		observeCallback?.(
			[{ isIntersecting: true } as IntersectionObserverEntry],
			{} as IntersectionObserver,
		);
		expect(onLoadMore).toHaveBeenCalledTimes(1);
	});

	it("does not trigger while already fetching or on error, and allows manual retry on error", () => {
		const onLoadMore = vi.fn();
		const { rerender } = render(
			<InfiniteLoadTrigger
				hasNextPage
				isFetchingNextPage
				loadedCount={50}
				onLoadMore={onLoadMore}
			/>,
		);
		expect(observeCallback).toBeNull();

		rerender(
			<InfiniteLoadTrigger
				hasNextPage
				isFetchingNextPage={false}
				isError
				loadedCount={50}
				onLoadMore={onLoadMore}
			/>,
		);
		fireEvent.click(screen.getByRole("button", { name: "加载失败，点击重试" }));
		expect(onLoadMore).toHaveBeenCalledTimes(1);
	});
});
