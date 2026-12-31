import type { ReactNode } from "react";
import type { EntrySummary, ViewMode } from "../api/client";
import type { PageSizeOption, SortDir, SortMode } from "../store/ui";

export interface EntryViewContext {
	entries: EntrySummary[];
	sourceNames: Record<string, string>;
	selectedId: string | null;
	selectedEntryIds: string[];
	sort: SortMode;
	sortMetric: string | null;
	sortDir: SortDir;
	availableMetrics: string[];
	page: number;
	pageSize: PageSizeOption;
	totalCount: number;
	isFetchingPage: boolean;
	hasNextPage: boolean;
	isFetchingNextPage: boolean;
	isFetchNextPageError: boolean;
	onLoadMore: () => void;
	onPageChange: (page: number) => void;
	onPageSizeChange: (size: PageSizeOption) => void;
	onSortField: (field: SortMode | { metric: string }) => void;
	onToggleSelectEntry: (id: string) => void;
	onSetSelectedEntries: (ids: string[]) => void;
	onOpenEntry: (entry: EntrySummary) => void;
	onToggleStar: (entry: EntrySummary) => void;
	onPrimaryAction: (entry: EntrySummary) => void;
}

export interface EntryViewDefinition {
	id: ViewMode;
	label: string;
	/** View manages its own viewport scroll container (e.g. virtualized paginated table or split pane). */
	supportsInlineDetail: boolean;
	usesPagePagination?: boolean;
	render: (ctx: EntryViewContext) => ReactNode;
}

class ViewRegistry {
	private readonly views = new Map<ViewMode, EntryViewDefinition>();

	register(def: EntryViewDefinition): void {
		this.views.set(def.id, def);
	}

	get(id: ViewMode): EntryViewDefinition | undefined {
		return this.views.get(id);
	}

	list(): EntryViewDefinition[] {
		return Array.from(this.views.values());
	}
}

export const entryViewRegistry = new ViewRegistry();
