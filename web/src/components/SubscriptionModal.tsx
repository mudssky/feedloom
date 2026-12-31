import { X } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import type { Source, ViewMode } from "../api/client";
import { useCreateSubscription, useTriggerSync } from "../api/client";
import { useUIStore } from "../store/ui";

interface Props {
	sources: Source[];
}

export function SubscriptionModal({ sources }: Props) {
	const open = useUIStore((s) => s.subModalOpen);
	const setOpen = useUIStore((s) => s.setSubModalOpen);
	const createSub = useCreateSubscription();
	const triggerSync = useTriggerSync();

	const [sourceId, setSourceId] = useState(sources[0]?.id ?? "builtin.rss");
	const [title, setTitle] = useState("");
	const [groupName, setGroupName] = useState("");
	const [feedUrl, setFeedUrl] = useState("");
	const [extraJson, setExtraJson] = useState("{}");
	const [defaultView, setDefaultView] = useState<ViewMode>("list");

	if (!open) return null;

	const selectedSource = sources.find((s) => s.id === sourceId) ?? sources[0];
	const isBuiltinRSS = (selectedSource?.id ?? sourceId) === "builtin.rss";

	const handleSubmit = (ev: React.FormEvent) => {
		ev.preventDefault();
		if (!title.trim()) {
			toast.error("请填写订阅名称");
			return;
		}
		let config: Record<string, unknown> = {};
		if (isBuiltinRSS) {
			if (!feedUrl.trim()) {
				toast.error("请填写 RSS / Atom / JSON Feed URL");
				return;
			}
			config = { feed_url: feedUrl.trim() };
		} else {
			try {
				const parsed = JSON.parse(extraJson || "{}");
				if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
					throw new Error("配置必须是 JSON 对象");
				}
				config = parsed as Record<string, unknown>;
			} catch (err) {
				toast.error(`参数 JSON 格式有误：${err instanceof Error ? err.message : String(err)}`);
				return;
			}
		}

		createSub.mutate(
			{
				source_id: selectedSource?.id ?? sourceId,
				title: title.trim(),
				group_name: groupName.trim(),
				default_view: defaultView,
				config,
			},
			{
				onSuccess: (created) => {
					toast.success(`已创建订阅「${created.title}」并派发首次同步`);
					triggerSync.mutate(created.id);
					setTitle("");
					setFeedUrl("");
					setOpen(false);
				},
				onError: (err) => toast.error(`创建失败：${err.message}`),
			},
		);
	};

	return (
		<div className="fixed inset-0 z-50 grid place-items-center bg-black/45 p-4">
			<div
				className="w-full max-w-md rounded-xl border p-5 shadow-2xl"
				style={{ background: "var(--fl-surface)", borderColor: "var(--fl-border)" }}
			>
				<div className="mb-4 flex items-center justify-between">
					<h2 className="text-base font-bold">新增订阅源</h2>
					<button
						type="button"
						onClick={() => setOpen(false)}
						className="cursor-pointer rounded p-1"
						style={{ color: "var(--fl-muted)" }}
					>
						<X className="h-4 w-4" />
					</button>
				</div>

				<form onSubmit={handleSubmit} className="space-y-3 text-xs">
					<label className="block space-y-1">
						<span className="font-semibold">数据源</span>
						<select
							value={selectedSource?.id ?? sourceId}
							onChange={(ev) => setSourceId(ev.target.value)}
							className="h-9 w-full rounded-md border px-2.5"
							style={{
								borderColor: "var(--fl-border)",
								background: "var(--fl-raised)",
								color: "var(--fl-text)",
							}}
						>
							{sources.map((src) => (
								<option key={src.id} value={src.id}>
									{src.display_name} ({src.id} · {src.worker_status})
								</option>
							))}
						</select>
					</label>

					<label className="block space-y-1">
						<span className="font-semibold">订阅名称</span>
						<input
							type="text"
							required
							value={title}
							onChange={(ev) => setTitle(ev.target.value)}
							placeholder="例如：技术周刊 / 某板块"
							className="h-9 w-full rounded-md border px-2.5"
							style={{
								borderColor: "var(--fl-border)",
								background: "var(--fl-raised)",
								color: "var(--fl-text)",
							}}
						/>
					</label>

					<div className="grid grid-cols-2 gap-2.5">
						<label className="block space-y-1">
							<span className="font-semibold">分组（可选）</span>
							<input
								type="text"
								value={groupName}
								onChange={(ev) => setGroupName(ev.target.value)}
								placeholder="技术 / 图文 / 索引"
								className="h-9 w-full rounded-md border px-2.5"
								style={{
									borderColor: "var(--fl-border)",
									background: "var(--fl-raised)",
									color: "var(--fl-text)",
								}}
							/>
						</label>

						<label className="block space-y-1">
							<span className="font-semibold">默认视图</span>
							<select
								value={defaultView}
								onChange={(ev) => setDefaultView(ev.target.value as ViewMode)}
								className="h-9 w-full rounded-md border px-2.5"
								style={{
									borderColor: "var(--fl-border)",
									background: "var(--fl-raised)",
									color: "var(--fl-text)",
								}}
							>
								<option value="list">列表</option>
								<option value="masonry">瀑布流</option>
								<option value="stream">展开流</option>
								<option value="split">三栏分屏</option>
							</select>
						</label>
					</div>

					{isBuiltinRSS ? (
						<label className="block space-y-1">
							<span className="font-semibold">Feed URL</span>
							<input
								type="url"
								required
								value={feedUrl}
								onChange={(ev) => setFeedUrl(ev.target.value)}
								placeholder="https://example.com/rss.xml"
								className="h-9 w-full rounded-md border px-2.5"
								style={{
									borderColor: "var(--fl-border)",
									background: "var(--fl-raised)",
									color: "var(--fl-text)",
								}}
							/>
						</label>
					) : (
						<label className="block space-y-1">
							<span className="font-semibold">Worker 订阅参数（JSON）</span>
							<textarea
								rows={4}
								value={extraJson}
								onChange={(ev) => setExtraJson(ev.target.value)}
								className="font-mono-num w-full rounded-md border p-2"
								style={{
									borderColor: "var(--fl-border)",
									background: "var(--fl-raised)",
									color: "var(--fl-text)",
								}}
							/>
						</label>
					)}

					<div className="flex justify-end gap-2 pt-2">
						<button
							type="button"
							onClick={() => setOpen(false)}
							className="cursor-pointer rounded-md border px-3 py-1.5 font-medium"
							style={{ borderColor: "var(--fl-border)" }}
						>
							取消
						</button>
						<button
							type="submit"
							disabled={createSub.isPending}
							className="cursor-pointer rounded-md px-3.5 py-1.5 font-semibold disabled:opacity-50"
							style={{ background: "var(--fl-accent)", color: "var(--fl-accent-fg)" }}
						>
							{createSub.isPending ? "创建中…" : "创建并同步"}
						</button>
					</div>
				</form>
			</div>
		</div>
	);
}
