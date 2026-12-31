import { useMemo } from "react";
import { Toaster, toast } from "sonner";
import {
	type EntrySummary,
	useAccounts,
	useBulkMarkRead,
	useEntries,
	useSources,
	useSubscriptions,
	useUpdateEntryState,
} from "./api/client";
import { EntryDetailDrawer } from "./components/EntryDetailDrawer";
import { Sidebar } from "./components/Sidebar";
import { SubscriptionModal } from "./components/SubscriptionModal";
import { Toolbar } from "./components/Toolbar";
import { computeSinceISO, copyToClipboard, getPrimaryResourceAction } from "./lib/format";
import { useUIStore } from "./store/ui";
import { registerBuiltinViews } from "./views/registerBuiltinViews";
import { entryViewRegistry } from "./views/registry";

registerBuiltinViews();

export function App() {
	const scope = useUIStore((s) => s.scope);
	const view = useUIStore((s) => s.view);
	const timeWindow = useUIStore((s) => s.timeWindow);
	const sort = useUIStore((s) => s.sort);
	const unreadOnly = useUIStore((s) => s.unreadOnly);
	const query = useUIStore((s) => s.query);
	const splitEntryId = useUIStore((s) => s.splitEntryId);
	const openDrawer = useUIStore((s) => s.openDrawer);
	const setSplitEntryId = useUIStore((s) => s.setSplitEntryId);

	const { data: sources = [] } = useSources();
	const { data: subscriptions = [] } = useSubscriptions();
	const { data: accounts = [] } = useAccounts();

	const sourceNames = useMemo(() => {
		const map: Record<string, string> = {};
		for (const s of sources) map[s.id] = s.display_name;
		return map;
	}, [sources]);

	const subscriptionId = scope.startsWith("sub:") ? scope.slice(4) : undefined;
	const since = useMemo(() => computeSinceISO(timeWindow), [timeWindow]);

	const entriesQuery = useEntries({
		subscriptionId,
		unreadOnly,
		starredOnly: scope === "starred",
		lockUnlocked: scope === "locked" ? false : undefined,
		since,
		query,
		sort,
	});

	const updateState = useUpdateEntryState();
	const bulkMarkRead = useBulkMarkRead();

	const entries = useMemo(
		() => entriesQuery.data?.pages.flatMap((p) => p.items) ?? [],
		[entriesQuery.data],
	);

	const activeViewDef = entryViewRegistry.get(view) ?? entryViewRegistry.list()[0];

	const handleOpenEntry = (entry: EntrySummary) => {
		if (!entry.is_read) {
			updateState.mutate({ entryId: entry.id, body: { is_read: true } });
		}
		if (activeViewDef?.supportsInlineDetail) {
			setSplitEntryId(entry.id);
		} else {
			openDrawer(entry.id);
		}
	};

	const handleToggleStar = (entry: EntrySummary) => {
		updateState.mutate(
			{ entryId: entry.id, body: { is_starred: !entry.is_starred } },
			{
				onSuccess: () => toast.success(entry.is_starred ? "已取消收藏" : "已加入收藏"),
			},
		);
	};

	const handlePrimaryAction = (entry: EntrySummary) => {
		const act = getPrimaryResourceAction(entry);
		if (!act) return;
		if (act.kind === "locked") {
			handleOpenEntry(entry);
			return;
		}
		if (act.copyText) {
			void copyToClipboard(act.copyText).then((ok) => {
				if (ok) toast.success(`已复制：${act.label}`);
				else toast.info(act.copyText);
			});
		}
	};

	const handleBulkMarkRead = () => {
		bulkMarkRead.mutate(
			{ subscription_id: subscriptionId },
			{
				onSuccess: (res) => toast.success(`已标记 ${res.updated} 条为已读`),
				onError: (err) => toast.error(`操作失败：${err.message}`),
			},
		);
	};

	return (
		<div className="flex h-screen overflow-hidden">
			<Sidebar sources={sources} subscriptions={subscriptions} accounts={accounts} />

			<main className="flex min-w-0 flex-1 flex-col overflow-hidden">
				<Toolbar onBulkMarkRead={handleBulkMarkRead} isMarkingRead={bulkMarkRead.isPending} />

				<div
					className={
						activeViewDef?.supportsInlineDetail
							? "min-h-0 flex-1 overflow-hidden"
							: "min-h-0 flex-1 overflow-y-auto p-4 pb-10"
					}
				>
					{entriesQuery.isLoading && (
						<div className="py-16 text-center text-sm" style={{ color: "var(--fl-muted)" }}>
							正在加载内容流…
						</div>
					)}

					{entriesQuery.error && (
						<div className="py-16 text-center text-sm" style={{ color: "var(--fl-danger)" }}>
							加载失败：{entriesQuery.error.message}
						</div>
					)}

					{!entriesQuery.isLoading && !entriesQuery.error && entries.length === 0 && (
						<div className="py-16 text-center text-sm" style={{ color: "var(--fl-muted)" }}>
							当前筛选条件下暂无条目。点击左侧「新增」添加 RSS 或等待外部 Worker 同步入库。
						</div>
					)}

					{entries.length > 0 &&
						activeViewDef?.render({
							entries,
							sourceNames,
							selectedId: splitEntryId,
							onOpenEntry: handleOpenEntry,
							onToggleStar: handleToggleStar,
							onPrimaryAction: handlePrimaryAction,
						})}

					{!activeViewDef?.supportsInlineDetail && entriesQuery.hasNextPage && (
						<div className="mt-5 text-center">
							<button
								type="button"
								disabled={entriesQuery.isFetchingNextPage}
								onClick={() => void entriesQuery.fetchNextPage()}
								className="cursor-pointer rounded-md border px-4 py-2 text-xs font-semibold disabled:opacity-50"
								style={{
									borderColor: "var(--fl-border)",
									background: "var(--fl-surface)",
								}}
							>
								{entriesQuery.isFetchingNextPage ? "加载更多中…" : "加载下一页"}
							</button>
						</div>
					)}
				</div>
			</main>

			<EntryDetailDrawer sourceNames={sourceNames} />
			<SubscriptionModal sources={sources} />
			<Toaster position="bottom-center" richColors />
		</div>
	);
}
