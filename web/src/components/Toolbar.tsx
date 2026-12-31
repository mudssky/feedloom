import { CheckCheck, Columns2, Flame, LayoutGrid, List, Rows3, Search } from "lucide-react";
import type { ViewMode } from "../api/client";
import { type TimeWindow, useUIStore } from "../store/ui";
import { entryViewRegistry } from "../views/registry";

interface Props {
	onBulkMarkRead: () => void;
	isMarkingRead: boolean;
}

const VIEW_ICONS: Record<ViewMode, React.ReactNode> = {
	list: <List className="h-3.5 w-3.5" />,
	masonry: <LayoutGrid className="h-3.5 w-3.5" />,
	stream: <Rows3 className="h-3.5 w-3.5" />,
	split: <Columns2 className="h-3.5 w-3.5" />,
};

const WINDOWS: Array<{ id: TimeWindow; label: string }> = [
	{ id: "all", label: "全部时间" },
	{ id: "7d", label: "最近 7 天" },
	{ id: "14d", label: "最近 14 天" },
];

export function Toolbar({ onBulkMarkRead, isMarkingRead }: Props) {
	const view = useUIStore((s) => s.view);
	const timeWindow = useUIStore((s) => s.timeWindow);
	const sort = useUIStore((s) => s.sort);
	const unreadOnly = useUIStore((s) => s.unreadOnly);
	const query = useUIStore((s) => s.query);
	const setView = useUIStore((s) => s.setView);
	const setTimeWindow = useUIStore((s) => s.setTimeWindow);
	const setSort = useUIStore((s) => s.setSort);
	const toggleUnreadOnly = useUIStore((s) => s.toggleUnreadOnly);
	const setQuery = useUIStore((s) => s.setQuery);

	const registeredViews = entryViewRegistry.list();

	return (
		<header
			className="flex flex-col gap-2 border-b px-4 py-2.5"
			style={{
				background: "var(--fl-surface)",
				borderColor: "var(--fl-border)",
			}}
		>
			<div className="flex flex-wrap items-center justify-between gap-2.5">
				<div className="relative min-w-[220px] max-w-sm flex-1">
					<Search
						className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2"
						style={{ color: "var(--fl-muted)" }}
					/>
					<input
						type="search"
						value={query}
						onChange={(ev) => setQuery(ev.target.value)}
						placeholder="搜索标题 / 作者（支持中日英子串）…"
						className="h-8 w-full rounded-md border pr-3 pl-8 text-xs outline-none focus:ring-2"
						style={{
							borderColor: "var(--fl-border)",
							background: "var(--fl-raised)",
							color: "var(--fl-text)",
						}}
					/>
				</div>

				<div
					role="tablist"
					aria-label="视图切换"
					className="inline-flex items-center gap-0.5 rounded-md border p-0.5"
					style={{ borderColor: "var(--fl-border)", background: "var(--fl-inset)" }}
				>
					{registeredViews.map((v) => {
						const active = view === v.id;
						return (
							<button
								key={v.id}
								type="button"
								role="tab"
								aria-selected={active}
								onClick={() => setView(v.id)}
								className="inline-flex cursor-pointer items-center gap-1 rounded px-2.5 py-1 text-xs font-medium transition-colors"
								style={
									active
										? {
												background: "var(--fl-surface)",
												color: "var(--fl-accent)",
												fontWeight: 600,
											}
										: { color: "var(--fl-muted)" }
								}
							>
								{VIEW_ICONS[v.id]}
								{v.label}
							</button>
						);
					})}
				</div>
			</div>

			<div className="flex flex-wrap items-center justify-between gap-2">
				<div className="flex flex-wrap items-center gap-1.5">
					{WINDOWS.map((w) => (
						<FilterPill
							key={w.id}
							active={timeWindow === w.id}
							onClick={() => setTimeWindow(w.id)}
							label={w.label}
						/>
					))}
					<span className="mx-1 h-3.5 w-px" style={{ background: "var(--fl-border)" }} />
					<FilterPill active={sort === "time"} onClick={() => setSort("time")} label="按最新" />
					<FilterPill
						active={sort === "heat"}
						onClick={() => setSort("heat")}
						label="按热度"
						icon={<Flame className="h-3 w-3" />}
					/>
					<span className="mx-1 h-3.5 w-px" style={{ background: "var(--fl-border)" }} />
					<FilterPill active={unreadOnly} onClick={toggleUnreadOnly} label="仅看未读" />
				</div>

				<button
					type="button"
					disabled={isMarkingRead}
					onClick={onBulkMarkRead}
					className="inline-flex cursor-pointer items-center gap-1 rounded-md border px-2.5 py-1 text-xs font-medium disabled:opacity-50"
					style={{
						borderColor: "var(--fl-border)",
						background: "var(--fl-surface)",
						color: "var(--fl-muted)",
					}}
				>
					<CheckCheck className="h-3.5 w-3.5" />
					当前范围标已读
				</button>
			</div>
		</header>
	);
}

function FilterPill({
	active,
	label,
	icon,
	onClick,
}: {
	active: boolean;
	label: string;
	icon?: React.ReactNode;
	onClick: () => void;
}) {
	return (
		<button
			type="button"
			onClick={onClick}
			className="inline-flex cursor-pointer items-center gap-1 rounded-full border px-2.5 py-0.5 text-xs transition-colors"
			style={
				active
					? {
							background: "var(--fl-accent-soft)",
							borderColor: "var(--fl-accent)",
							color: "var(--fl-accent)",
							fontWeight: 600,
						}
					: {
							background: "var(--fl-surface)",
							borderColor: "var(--fl-border)",
							color: "var(--fl-muted)",
						}
			}
		>
			{icon}
			{label}
		</button>
	);
}
