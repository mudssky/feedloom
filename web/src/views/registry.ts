import type { ReactNode } from "react";
import type { EntrySummary, ViewMode } from "../api/client";

export interface EntryViewContext {
	entries: EntrySummary[];
	sourceNames: Record<string, string>;
	selectedId: string | null;
	hasNextPage: boolean;
	isFetchingNextPage: boolean;
	isFetchNextPageError: boolean;
	onLoadMore: () => void;
	onOpenEntry: (entry: EntrySummary) => void;
	onToggleStar: (entry: EntrySummary) => void;
	onPrimaryAction: (entry: EntrySummary) => void;
}

export interface EntryViewDefinition {
	id: ViewMode;
	label: string;
	supportsInlineDetail: boolean;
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
