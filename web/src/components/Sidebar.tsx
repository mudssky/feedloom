import {
	Activity,
	Folder,
	Inbox,
	Lock,
	Moon,
	Plus,
	RefreshCw,
	ScrollText,
	Star,
	Sun,
} from "lucide-react";
import { toast } from "sonner";
import type { Account, Source, Subscription } from "../api/client";
import { useTriggerSync } from "../api/client";
import { type ThemeMode, useUIStore } from "../store/ui";

interface Props {
	sources: Source[];
	subscriptions: Subscription[];
	accounts: Account[];
}

const THEME_LABELS: Record<ThemeMode, string> = {
	light: "浅白",
	paper: "暖纸",
	dark: "暗室",
};

const VIEW_SHORT: Record<string, string> = {
	list: "列表",
	masonry: "瀑布流",
	stream: "展开流",
	split: "分屏",
};

export function Sidebar({ sources, subscriptions, accounts }: Props) {
	const scope = useUIStore((s) => s.scope);
	const theme = useUIStore((s) => s.theme);
	const selectScope = useUIStore((s) => s.selectScope);
	const cycleTheme = useUIStore((s) => s.cycleTheme);
	const setSubModalOpen = useUIStore((s) => s.setSubModalOpen);
	const triggerSync = useTriggerSync();

	const onlineWorkers = sources.filter(
		(s) => s.kind === "worker" && s.worker_status === "online",
	).length;

	const grouped = subscriptions.reduce<Record<string, Subscription[]>>((acc, sub) => {
		const key = sub.group_name.trim() || "未分组";
		if (!acc[key]) acc[key] = [];
		acc[key].push(sub);
		return acc;
	}, {});

	const handleSync = (sub: Subscription, ev: React.MouseEvent) => {
		ev.stopPropagation();
		triggerSync.mutate(sub.id, {
			onSuccess: () => toast.success(`已派发同步：${sub.title}`),
			onError: (err) => toast.error(`派发失败：${err.message}`),
		});
	};

	const ThemeIcon = theme === "dark" ? Moon : theme === "paper" ? ScrollText : Sun;

	return (
		<aside
			className="flex h-full w-60 shrink-0 flex-col border-r"
			style={{
				background: "var(--fl-surface)",
				borderColor: "var(--fl-border)",
			}}
		>
			<div
				className="flex items-center justify-between gap-2 border-b px-4 py-3"
				style={{ borderColor: "var(--fl-rule)" }}
			>
				<div className="flex items-center gap-2 font-bold tracking-tight">
					<span
						className="grid h-6 w-6 place-items-center rounded-md text-xs font-extrabold"
						style={{ background: "var(--fl-accent)", color: "var(--fl-accent-fg)" }}
					>
						F
					</span>
					<span>FeedLoom</span>
				</div>
				<button
					type="button"
					onClick={cycleTheme}
					title="切换主题（浅白 / 暖纸 / 暗室）"
					className="inline-flex cursor-pointer items-center gap-1 rounded-md border px-2 py-1 text-[11px] font-medium"
					style={{
						borderColor: "var(--fl-border)",
						background: "var(--fl-raised)",
						color: "var(--fl-muted)",
					}}
				>
					<ThemeIcon className="h-3 w-3" />
					{THEME_LABELS[theme]}
				</button>
			</div>

			<div className="flex-1 space-y-4 overflow-y-auto px-2.5 py-3">
				<div className="space-y-0.5">
					<div
						className="px-2 pb-1 text-[11px] font-semibold uppercase tracking-wider"
						style={{ color: "var(--fl-muted)" }}
					>
						浏览入口
					</div>
					<NavButton
						active={scope === "all"}
						icon={<Inbox className="h-3.5 w-3.5" />}
						label="全部条目"
						onClick={() => selectScope("all")}
					/>
					<NavButton
						active={scope === "starred"}
						icon={<Star className="h-3.5 w-3.5" />}
						label="已收藏"
						onClick={() => selectScope("starred")}
					/>
					<NavButton
						active={scope === "locked"}
						icon={<Lock className="h-3.5 w-3.5" />}
						label="待解锁收费帖"
						onClick={() => selectScope("locked")}
					/>
				</div>

				<div className="space-y-2">
					<div className="flex items-center justify-between px-2">
						<span
							className="text-[11px] font-semibold uppercase tracking-wider"
							style={{ color: "var(--fl-muted)" }}
						>
							订阅源（{subscriptions.length}）
						</span>
						<button
							type="button"
							onClick={() => setSubModalOpen(true)}
							className="inline-flex cursor-pointer items-center gap-0.5 rounded px-1.5 py-0.5 text-[11px] font-semibold"
							style={{ background: "var(--fl-accent-soft)", color: "var(--fl-accent)" }}
						>
							<Plus className="h-3 w-3" />
							新增
						</button>
					</div>

					{subscriptions.length === 0 ? (
						<div className="px-2 py-2 text-xs" style={{ color: "var(--fl-muted)" }}>
							暂无订阅，点击右上角「新增」添加 RSS 或已发现的外部源。
						</div>
					) : (
						Object.entries(grouped).map(([group, subs]) => (
							<div key={group} className="space-y-0.5">
								<div
									className="flex items-center gap-1 px-2 pt-1 text-[11px] font-medium"
									style={{ color: "var(--fl-muted)" }}
								>
									<Folder className="h-3 w-3" />
									<span>{group}</span>
								</div>
								{subs.map((sub) => {
									const subScope = `sub:${sub.id}` as const;
									const active = scope === subScope;
									return (
										<div
											key={sub.id}
											className="group flex items-center justify-between rounded-md px-2 py-1.5 text-xs transition-colors"
											style={{
												background: active ? "var(--fl-accent-soft)" : "transparent",
												color: active ? "var(--fl-accent)" : "var(--fl-text)",
											}}
										>
											<button
												type="button"
												onClick={() => selectScope(subScope, sub.default_view)}
												className="min-w-0 flex-1 cursor-pointer truncate text-left font-medium"
											>
												{sub.title}
											</button>
											<div className="ml-1 flex shrink-0 items-center gap-1">
												<span className="text-[10px] opacity-70">
													{VIEW_SHORT[sub.default_view] ?? sub.default_view}
												</span>
												<button
													type="button"
													title="立即同步"
													onClick={(ev) => handleSync(sub, ev)}
													className="cursor-pointer rounded p-0.5 opacity-0 transition-opacity group-hover:opacity-100"
												>
													<RefreshCw className="h-3 w-3" />
												</button>
											</div>
										</div>
									);
								})}
							</div>
						))
					)}
				</div>
			</div>

			<div
				className="space-y-2 border-t px-3 py-2.5 text-xs"
				style={{ borderColor: "var(--fl-rule)", background: "var(--fl-raised)" }}
			>
				{accounts.length > 0 && (
					<div
						className="rounded-lg border px-2.5 py-2"
						style={{ borderColor: "var(--fl-border)", background: "var(--fl-surface)" }}
					>
						<div className="font-semibold">账号状态（{accounts.length}）</div>
						<div className="mt-1 space-y-0.5 text-[11px]" style={{ color: "var(--fl-muted)" }}>
							{accounts.slice(0, 2).map((acc) => (
								<div key={acc.id} className="flex justify-between gap-2">
									<span className="truncate">{acc.label}</span>
									<span
										style={{
											color: acc.status === "valid" ? "var(--fl-accent)" : "var(--fl-warn)",
										}}
									>
										{acc.status}
									</span>
								</div>
							))}
						</div>
					</div>
				)}
				<div
					className="flex items-center justify-between text-[11.5px]"
					style={{ color: "var(--fl-muted)" }}
				>
					<span>外部源在线: {onlineWorkers}</span>
					<a
						href="/_jobloom/"
						target="_blank"
						rel="noopener noreferrer"
						className="font-mono-num inline-flex items-center gap-1 hover:underline"
						style={{ color: "var(--fl-accent)" }}
					>
						<Activity className="h-3 w-3" />
						/_jobloom/
					</a>
				</div>
			</div>
		</aside>
	);
}

function NavButton({
	active,
	icon,
	label,
	onClick,
}: {
	active: boolean;
	icon: React.ReactNode;
	label: string;
	onClick: () => void;
}) {
	return (
		<button
			type="button"
			onClick={onClick}
			className="flex w-full cursor-pointer items-center gap-2 rounded-md px-2.5 py-1.5 text-left text-[13px] transition-colors"
			style={{
				background: active ? "var(--fl-accent-soft)" : "transparent",
				color: active ? "var(--fl-accent)" : "var(--fl-text)",
				fontWeight: active ? 600 : 400,
			}}
		>
			{icon}
			<span className="truncate">{label}</span>
		</button>
	);
}
