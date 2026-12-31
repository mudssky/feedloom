import { create } from "zustand";
import type { ViewMode } from "../api/client";

export type ThemeMode = "light" | "paper" | "dark";
export type TimeWindow = "all" | "7d" | "14d";
export type SortMode = "time" | "heat";
export type LockFilter = "all" | "unlocked" | "locked";
export type NavScope = "all" | "starred" | "locked" | `sub:${string}`;

const THEME_STORAGE_KEY = "feedloom.theme";

function loadInitialTheme(): ThemeMode {
	try {
		const raw = window.localStorage.getItem(THEME_STORAGE_KEY);
		if (raw === "light" || raw === "paper" || raw === "dark") return raw;
	} catch {
		// Ignore unavailable storage in non-browser tests.
	}
	return "light";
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

export interface UIState {
	theme: ThemeMode;
	scope: NavScope;
	view: ViewMode;
	timeWindow: TimeWindow;
	sort: SortMode;
	/** Optional unread-only filter — OFF by default so high-volume forums stay friction-free. */
	unreadOnly: boolean;
	lockFilter: LockFilter;
	query: string;
	drawerEntryId: string | null;
	splitEntryId: string | null;
	subModalOpen: boolean;

	setTheme: (theme: ThemeMode) => void;
	cycleTheme: () => void;
	selectScope: (scope: NavScope, preferredView?: ViewMode) => void;
	setView: (view: ViewMode) => void;
	setTimeWindow: (w: TimeWindow) => void;
	setSort: (sort: SortMode) => void;
	toggleUnreadOnly: () => void;
	setLockFilter: (f: LockFilter) => void;
	setQuery: (q: string) => void;
	openDrawer: (entryId: string) => void;
	closeDrawer: () => void;
	setSplitEntryId: (entryId: string | null) => void;
	setSubModalOpen: (open: boolean) => void;
}

const initialTheme = loadInitialTheme();
applyThemeToDOM(initialTheme);

export const useUIStore = create<UIState>((set, get) => ({
	theme: initialTheme,
	scope: "all",
	view: "list",
	timeWindow: "all",
	sort: "time",
	unreadOnly: false,
	lockFilter: "all",
	query: "",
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
			drawerEntryId: null,
		})),
	setView: (view) =>
		set((prev) => ({
			view,
			drawerEntryId: view === "split" ? null : prev.drawerEntryId,
		})),
	setTimeWindow: (timeWindow) => set({ timeWindow }),
	setSort: (sort) => set({ sort }),
	toggleUnreadOnly: () => set((prev) => ({ unreadOnly: !prev.unreadOnly })),
	setLockFilter: (lockFilter) => set({ lockFilter }),
	setQuery: (query) => set({ query }),
	openDrawer: (entryId) => set({ drawerEntryId: entryId }),
	closeDrawer: () => set({ drawerEntryId: null }),
	setSplitEntryId: (splitEntryId) => set({ splitEntryId }),
	setSubModalOpen: (subModalOpen) => set({ subModalOpen }),
}));
