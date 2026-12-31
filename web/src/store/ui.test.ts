import { beforeEach, describe, expect, it } from "vitest";
import { registerBuiltinViews } from "../views/registerBuiltinViews";
import { entryViewRegistry } from "../views/registry";
import { useUIStore } from "./ui";

describe("UI store and ViewRegistry", () => {
	beforeEach(() => {
		useUIStore.getState().clearAllFilters();
		useUIStore.getState().setTheme("light");
		useUIStore.getState().setPageSize(100);
		useUIStore.getState().setSort("time");
		useUIStore.getState().selectScope("all", "list");
	});

	it("defaults to all entries, unreadOnly disabled, light theme, and 100 pageSize", () => {
		const st = useUIStore.getState();
		expect(st.scope).toBe("all");
		expect(st.unreadOnly).toBe(false);
		expect(st.theme).toBe("light");
		expect(st.pageSize).toBe(100);
		expect(st.page).toBe(1);
	});

	it("resets page to 1 when changing filters, sort, or pageSize and toggles sort direction", () => {
		const store = useUIStore.getState();
		store.setPage(4);
		expect(useUIStore.getState().page).toBe(4);

		store.toggleSourceFilter("demo-tracker");
		expect(useUIStore.getState().selectedSources).toEqual(["demo-tracker"]);
		expect(useUIStore.getState().page).toBe(1);

		store.setPage(3);
		store.setSortField({ metric: "seeders" });
		expect(useUIStore.getState().sortMetric).toBe("seeders");
		expect(useUIStore.getState().sortDir).toBe("desc");
		expect(useUIStore.getState().page).toBe(1);

		store.setSortField({ metric: "seeders" });
		expect(useUIStore.getState().sortDir).toBe("asc");

		store.setPageSize(500);
		expect(useUIStore.getState().pageSize).toBe(500);
		expect(useUIStore.getState().page).toBe(1);
	});

	it("switches view when selecting a subscription with preferred default_view", () => {
		useUIStore.getState().selectScope("sub:abc", "masonry");
		expect(useUIStore.getState().scope).toBe("sub:abc");
		expect(useUIStore.getState().view).toBe("masonry");

		useUIStore.getState().cycleTheme();
		expect(useUIStore.getState().theme).toBe("paper");
		useUIStore.getState().cycleTheme();
		expect(useUIStore.getState().theme).toBe("dark");
		useUIStore.getState().setTheme("light");
	});

	it("registers all four core views with list using page pagination and split inline detail", () => {
		registerBuiltinViews();
		const ids = entryViewRegistry.list().map((v) => v.id);
		expect(ids).toEqual(["list", "masonry", "stream", "split"]);
		expect(entryViewRegistry.get("list")?.usesPagePagination).toBe(true);
		expect(entryViewRegistry.get("split")?.supportsInlineDetail).toBe(true);
		expect(entryViewRegistry.get("masonry")?.supportsInlineDetail).toBe(false);
	});
});
