import { ChevronLeft, ChevronRight } from "lucide-react";
import { useEffect, useState } from "react";
import { PAGE_SIZE_OPTIONS, type PageSizeOption } from "../store/ui";
import { FilterPopover, PopoverOption } from "./FilterPopover";

export interface TablePaginatorProps {
	page: number;
	pageSize: PageSizeOption;
	totalCount: number;
	itemCountOnPage: number;
	isFetching?: boolean;
	onPageChange: (page: number) => void;
	onPageSizeChange: (size: PageSizeOption) => void;
}

function buildPageList(current: number, totalPages: number): Array<number | "ellipsis"> {
	const set = new Set<number>([1, totalPages, current - 1, current, current + 1]);
	const sorted = [...set].filter((p) => p >= 1 && p <= totalPages).sort((a, b) => a - b);
	const out: Array<number | "ellipsis"> = [];
	for (let i = 0; i < sorted.length; i++) {
		if (i > 0 && sorted[i] - sorted[i - 1] > 1) {
			out.push("ellipsis");
		}
		out.push(sorted[i]);
	}
	return out;
}

/**
 * Fixed bottom paginator for ListView with custom Popover pageSize switcher
 * (50 / 100 / 200 / 500), ellipsis page buttons, and jump-to-page input.
 */
export function TablePaginator({
	page,
	pageSize,
	totalCount,
	itemCountOnPage,
	isFetching = false,
	onPageChange,
	onPageSizeChange,
}: TablePaginatorProps) {
	const totalPages = Math.max(1, Math.ceil(totalCount / pageSize));
	const safePage = Math.min(page, totalPages);
	const rangeStart = totalCount === 0 ? 0 : (safePage - 1) * pageSize + 1;
	const rangeEnd =
		totalCount === 0 ? 0 : Math.min(totalCount, (safePage - 1) * pageSize + itemCountOnPage);
	const [jumpDraft, setJumpDraft] = useState(String(safePage));

	useEffect(() => {
		setJumpDraft(String(safePage));
	}, [safePage]);

	const commitJump = () => {
		const parsed = Number.parseInt(jumpDraft.trim(), 10);
		if (!Number.isNaN(parsed)) {
			const clamped = Math.max(1, Math.min(totalPages, parsed));
			if (clamped !== safePage) {
				onPageChange(clamped);
			}
			setJumpDraft(String(clamped));
		} else {
			setJumpDraft(String(safePage));
		}
	};

	const pageButtons = buildPageList(safePage, totalPages);

	return (
		<div
			className="flex flex-wrap items-center justify-between gap-2.5 border-t px-3.5 py-2 text-xs"
			style={{
				borderColor: "var(--fl-border)",
				background: "var(--fl-surface)",
			}}
		>
			<div className="flex flex-wrap items-center gap-2.5">
				<span className="font-mono-num" style={{ color: "var(--fl-muted)" }}>
					共 <strong style={{ color: "var(--fl-text)" }}>{totalCount.toLocaleString()}</strong> 条 ·
					第 {rangeStart}–{rangeEnd} 条{isFetching ? " · 加载中…" : ""}
				</span>

				<FilterPopover compact placement="top" minWidth={148} label={`每页 ${pageSize} 条`}>
					{(close) => (
						<div className="flex flex-col gap-0.5">
							<div
								className="px-2 pt-0.5 pb-1 text-[11px] font-semibold"
								style={{ color: "var(--fl-muted)" }}
							>
								每页条数（封顶 500）
							</div>
							{PAGE_SIZE_OPTIONS.map((opt) => (
								<PopoverOption
									key={opt}
									label={`${opt} 条 / 页`}
									selected={pageSize === opt}
									onClick={() => {
										onPageSizeChange(opt);
										close();
									}}
								/>
							))}
						</div>
					)}
				</FilterPopover>
			</div>

			<div className="flex flex-wrap items-center gap-1.5">
				<button
					type="button"
					disabled={safePage <= 1}
					onClick={() => onPageChange(safePage - 1)}
					className="inline-flex h-7 cursor-pointer items-center gap-0.5 rounded-md border px-2 text-xs font-medium disabled:cursor-not-allowed disabled:opacity-40"
					style={{
						borderColor: "var(--fl-border)",
						background: "var(--fl-surface)",
						color: "var(--fl-text)",
					}}
				>
					<ChevronLeft className="h-3.5 w-3.5" />
					上一页
				</button>

				{pageButtons.map((item, idx) =>
					item === "ellipsis" ? (
						<span
							key={`el-${idx === 1 ? "l" : "r"}`}
							className="px-1"
							style={{ color: "var(--fl-muted)" }}
						>
							…
						</span>
					) : (
						<button
							key={item}
							type="button"
							onClick={() => onPageChange(item)}
							className="font-mono-num h-7 min-w-7 cursor-pointer rounded-md border px-2 text-xs font-medium transition-colors"
							style={
								item === safePage
									? {
											borderColor: "var(--fl-accent)",
											background: "var(--fl-accent)",
											color: "var(--fl-accent-fg)",
											fontWeight: 600,
										}
									: {
											borderColor: "var(--fl-border)",
											background: "var(--fl-surface)",
											color: "var(--fl-text)",
										}
							}
						>
							{item}
						</button>
					),
				)}

				<button
					type="button"
					disabled={safePage >= totalPages}
					onClick={() => onPageChange(safePage + 1)}
					className="inline-flex h-7 cursor-pointer items-center gap-0.5 rounded-md border px-2 text-xs font-medium disabled:cursor-not-allowed disabled:opacity-40"
					style={{
						borderColor: "var(--fl-border)",
						background: "var(--fl-surface)",
						color: "var(--fl-text)",
					}}
				>
					下一页
					<ChevronRight className="h-3.5 w-3.5" />
				</button>

				<div className="ml-1 flex items-center gap-1" style={{ color: "var(--fl-muted)" }}>
					<span>跳至</span>
					<input
						type="text"
						inputMode="numeric"
						aria-label="跳转页码"
						value={jumpDraft}
						onChange={(ev) => setJumpDraft(ev.target.value)}
						onBlur={commitJump}
						onKeyDown={(ev) => {
							if (ev.key === "Enter") commitJump();
						}}
						className="font-mono-num h-7 w-12 rounded-md border text-center text-xs outline-none focus:ring-2"
						style={{
							borderColor: "var(--fl-border)",
							background: "var(--fl-raised)",
							color: "var(--fl-text)",
						}}
					/>
					<span className="font-mono-num">/ {totalPages}</span>
				</div>
			</div>
		</div>
	);
}
