import { describe, expect, it } from "vitest";
import { registerBuiltinViews } from "../views/registerBuiltinViews";
import { entryViewRegistry } from "../views/registry";
import { useUIStore } from "./ui";

describe("UI store and ViewRegistry", () => {
	it("defaults to all entries with unreadOnly disabled and light theme", () => {
		const st = useUIStore.getState();
		expect(st.scope).toBe("all");
		expect(st.unreadOnly).toBe(false);
		expect(st.theme).toBe("light");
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

	it("registers all four core views in ViewRegistry", () => {
		registerBuiltinViews();
		const ids = entryViewRegistry.list().map((v) => v.id);
		expect(ids).toEqual(["list", "masonry", "stream", "split"]);
		expect(entryViewRegistry.get("split")?.supportsInlineDetail).toBe(true);
		expect(entryViewRegistry.get("masonry")?.supportsInlineDetail).toBe(false);
	});
});
