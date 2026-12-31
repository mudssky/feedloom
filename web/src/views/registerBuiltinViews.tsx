import { ListView } from "./ListView";
import { MasonryView } from "./MasonryView";
import { entryViewRegistry } from "./registry";
import { SplitView } from "./SplitView";
import { StreamView } from "./StreamView";

let registered = false;

export function registerBuiltinViews(): void {
	if (registered) return;
	registered = true;

	entryViewRegistry.register({
		id: "list",
		label: "列表",
		supportsInlineDetail: false,
		usesPagePagination: true,
		render: (ctx) => <ListView {...ctx} />,
	});
	entryViewRegistry.register({
		id: "masonry",
		label: "瀑布流",
		supportsInlineDetail: false,
		render: (ctx) => <MasonryView {...ctx} />,
	});
	entryViewRegistry.register({
		id: "stream",
		label: "展开流",
		supportsInlineDetail: false,
		render: (ctx) => <StreamView {...ctx} />,
	});
	entryViewRegistry.register({
		id: "split",
		label: "三栏分屏",
		supportsInlineDetail: true,
		render: (ctx) => <SplitView {...ctx} />,
	});
}
