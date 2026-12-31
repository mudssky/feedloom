import { create } from "zustand";
import type { ViewMode } from "../api/client";

export type ThemeMode = "light" | "paper" | "dark";
export type TimeWindow = "all" | "24h" | "7d" | "14d" | "30d" | "custom";
export type SortMode = "time" | "heat";
export type SortDir = "desc" | "asc";
export type LockFilter = "all" | "unlocked" | "locked";
export type NavScope = "all" | "starred" | "locked" | `sub:${string}`;

export const PAGE_SIZE_OPTIONS = [50, 100, 200, 500] as const;
export type PageSizeOption = (typeof PAGE_SIZE_OPTIONS)[number];

const THEME_STORAGE_KEY = "feedloom.theme";
const PAGE_SIZE_STORAGE_KEY = "feedloom.pageSize";

function loadInitialTheme(): ThemeMode {
	try {
		const raw = window.localStorage.getItem(THEME_STORAGE_KEY);
		if (raw === "light" || raw === "paper" || raw === "dark") return raw;
	} catch {
		// Ignore unavailable storage in non-browser tests.
	}
	return "light";
}

function loadInitialPageSize(): PageSizeOption {
	try {
		const raw = Number(window.localStorage.getItem(PAGE_SIZE_STORAGE_KEY));
		if (PAGE_SIZE_OPTIONS.includes(raw as PageSizeOption)) {
			return raw as PageSizeOption;
		}
	} catch {
		// Ignore storage errors.
	}
	return 100;
}

function applyThemeToDOM(theme: ThemeMode): void {
	if (typeof document !== "undefined") {
		document.documentElement.setAttribute("data-theme", theme);
	}
	try {
		window.localStorage.setItem(THEME_STORAGE_KEY, theme);
	} catch {
		// Ignore storage errors.
	}
}

function persistPageSize(size: PageSizeOption): void {
	try {
		window.localStorage.setItem(PAGE_SIZE_STORAGE_KEY, String(size));
	} catch {
		// Ignore storage errors.
	}
}

export interface UIState {
	theme: ThemeMode;
	scope: NavScope;
	view: ViewMode;
	selectedSources: string[];
	timeWindow: TimeWindow;
	dateFrom: string;
	dateTo: string;
	sort: SortMode;
	sortMetric: string | null;
	sortDir: SortDir;
	/** Optional unread-only filter — OFF by default so high-volume forums stay friction-free. */
	unreadOnly: boolean;
	starredFilter: boolean;
	hasResourcesOnly: boolean;
	lockedOnly: boolean;
	lockFilter: LockFilter;
	query: string;
	page: number;
	pageSize: PageSizeOption;
	selectedEntryIds: string[];
	drawerEntryId: string | null;
	splitEntryId: string | null;
	subModalOpen: boolean;

	setTheme: (theme: ThemeMode) => void;
	cycleTheme: () => void;
	selectScope: (scope: NavScope, preferredView?: ViewMode) => void;
	setView: (view: ViewMode) => void;
	toggleSourceFilter: (sourceId: string) => void;
	clearSourceFilters: () => void;
	setTimeWindow: (w: TimeWindow) => void;
	setCustomDateRange: (from: string, to: string) => void;
	setSort: (sort: SortMode) => void;
	setSortField: (field: SortMode | { metric: string }) => void;
	toggleUnreadOnly: () => void;
	toggleStarredFilter: () => void;
	toggleHasResourcesOnly: () => void;
	toggleLockedOnly: () => void;
	clearStatusFilters: () => void;
	setLockFilter: (f: LockFilter) => void;
	setQuery: (q: string) => void;
	setPage: (page: number) => void;
	setPageSize: (size: PageSizeOption) => void;
	toggleSelectEntry: (id: string) => void;
	setSelectedEntries: (ids: string[]) => void;
	clearSelectedEntries: () => void;
	clearAllFilters: () => void;
	openDrawer: (entryId: string) => void;
	closeDrawer: () => void;
	setSplitEntryId: (entryId: string | null) => void;
	setSubModalOpen: (open: boolean) => void;
}

const initialTheme = loadInitialTheme();
const initialPageSize = loadInitialPageSize();
applyThemeToDOM(initialTheme);

export const useUIStore = create<UIState>((set, get) => ({
	theme: initialTheme,
	scope: "all",
	view: "list",
	selectedSources: [],
	timeWindow: "all",
	dateFrom: "",
	dateTo: "",
	sort: "time",
	sortMetric: null,
	sortDir: "desc",
	unreadOnly: false,
	starredFilter: false,
	hasResourcesOnly: false,
	lockedOnly: false,
	lockFilter: "all",
	query: "",
	page: 1,
	pageSize: initialPageSize,
	selectedEntryIds: [],
	drawerEntryId: null,
	splitEntryId: null,
	subModalOpen: false,

	setTheme: (theme) => {
		applyThemeToDOM(theme);
		set({ theme });
	},
	cycleTheme: () => {
		const order: ThemeMode[] = ["light", "paper", "dark"];
		const next = order[(order.indexOf(get().theme) + 1) % order.length];
		applyThemeToDOM(next);
		set({ theme: next });
	},
	selectScope: (scope, preferredView) =>
		set((prev) => ({
			scope,
			view: preferredView ?? prev.view,
			page: 1,
			selectedEntryIds: [],
			drawerEntryId: null,
		})),
	setView: (view) =>
		set((prev) => ({
			view,
			selectedEntryIds: [],
			drawerEntryId: view === "split" ? null : prev.drawerEntryId,
		})),
	toggleSourceFilter: (sourceId) =>
		set((prev) => {
			const exists = prev.selectedSources.includes(sourceId);
			const next = exists
				? prev.selectedSources.filter((s) => s !== sourceId)
				: [...prev.selectedSources, sourceId];
			return { selectedSources: next, page: 1, selectedEntryIds: [] };
		}),
	clearSourceFilters: () => set({ selectedSources: [], page: 1, selectedEntryIds: [] }),
	setTimeWindow: (timeWindow) =>
		set({
			timeWindow,
			dateFrom: timeWindow === "custom" ? get().dateFrom : "",
			dateTo: timeWindow === "custom" ? get().dateTo : "",
			page: 1,
			selectedEntryIds: [],
		}),
	setCustomDateRange: (dateFrom, dateTo) =>
		set({
			dateFrom,
			dateTo,
			timeWindow: dateFrom || dateTo ? "custom" : "all",
			page: 1,
			selectedEntryIds: [],
		}),
	setSort: (sort) =>
		set({ sort, sortMetric: null, sortDir: "desc", page: 1, selectedEntryIds: [] }),
	setSortField: (field) =>
		set((prev) => {
			if (typeof field === "string") {
				const same = prev.sortMetric === null && prev.sort === field;
				return {
					sort: field,
					sortMetric: null,
					sortDir: same ? (prev.sortDir === "desc" ? "asc" : "desc") : "desc",
					page: 1,
					selectedEntryIds: [],
				};
			}
			const same = prev.sortMetric === field.metric;
			return {
				sortMetric: field.metric,
				sortDir: same ? (prev.sortDir === "desc" ? "asc" : "desc") : "desc",
				page: 1,
				selectedEntryIds: [],
			};
		}),
	toggleUnreadOnly: () =>
		set((prev) => ({ unreadOnly: !prev.unreadOnly, page: 1, selectedEntryIds: [] })),
	toggleStarredFilter: () =>
		set((prev) => ({ starredFilter: !prev.starredFilter, page: 1, selectedEntryIds: [] })),
	toggleHasResourcesOnly: () =>
		set((prev) => ({ hasResourcesOnly: !prev.hasResourcesOnly, page: 1, selectedEntryIds: [] })),
	toggleLockedOnly: () =>
		set((prev) => ({ lockedOnly: !prev.lockedOnly, page: 1, selectedEntryIds: [] })),
	clearStatusFilters: () =>
		set({
			unreadOnly: false,
			starredFilter: false,
			hasResourcesOnly: false,
			lockedOnly: false,
			page: 1,
			selectedEntryIds: [],
		}),
	setLockFilter: (lockFilter) => set({ lockFilter, page: 1, selectedEntryIds: [] }),
	setQuery: (query) => set({ query, page: 1, selectedEntryIds: [] }),
	setPage: (page) => set({ page: Math.max(1, page), selectedEntryIds: [] }),
	setPageSize: (pageSize) => {
		persistPageSize(pageSize);
		set({ pageSize, page: 1, selectedEntryIds: [] });
	},
	toggleSelectEntry: (id) =>
		set((prev) => {
			const exists = prev.selectedEntryIds.includes(id);
			return {
				selectedEntryIds: exists
					? prev.selectedEntryIds.filter((x) => x !== id)
					: [...prev.selectedEntryIds, id],
			};
		}),
	setSelectedEntries: (selectedEntryIds) => set({ selectedEntryIds }),
	clearSelectedEntries: () => set({ selectedEntryIds: [] }),
	clearAllFilters: () =>
		set({
			selectedSources: [],
			timeWindow: "all",
			dateFrom: "",
			dateTo: "",
			unreadOnly: false,
			starredFilter: false,
			hasResourcesOnly: false,
			lockedOnly: false,
			query: "",
			page: 1,
			selectedEntryIds: [],
		}),
	openDrawer: (entryId) => set({ drawerEntryId: entryId }),
	closeDrawer: () => set({ drawerEntryId: null }),
	setSplitEntryId: (splitEntryId) => set({ splitEntryId }),
	setSubModalOpen: (subModalOpen) => set({ subModalOpen }),
}));
