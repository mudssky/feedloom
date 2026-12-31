import { Check, ChevronDown } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";

export interface FilterPopoverProps {
	label: string;
	icon?: ReactNode;
	badgeCount?: number;
	active?: boolean;
	align?: "left" | "right";
	placement?: "bottom" | "top";
	minWidth?: number;
	compact?: boolean;
	children: (close: () => void) => ReactNode;
}

/**
 * Unified custom Popover trigger + floating panel used across all filters,
 * time range picker, sort selector, and table pageSize selector (zero native <select>).
 */
export function FilterPopover({
	label,
	icon,
	badgeCount = 0,
	active = false,
	align = "left",
	placement = "bottom",
	minWidth = 228,
	compact = false,
	children,
}: FilterPopoverProps) {
	const [open, setOpen] = useState(false);
	const rootRef = useRef<HTMLDivElement | null>(null);

	useEffect(() => {
		if (!open) return;
		const onPointerDown = (ev: PointerEvent) => {
			if (rootRef.current && !rootRef.current.contains(ev.target as Node)) {
				setOpen(false);
			}
		};
		const onKeyDown = (ev: KeyboardEvent) => {
			if (ev.key === "Escape") setOpen(false);
		};
		document.addEventListener("pointerdown", onPointerDown);
		document.addEventListener("keydown", onKeyDown);
		return () => {
			document.removeEventListener("pointerdown", onPointerDown);
			document.removeEventListener("keydown", onKeyDown);
		};
	}, [open]);

	const triggerHeight = compact ? "h-7 px-2.5 text-[11.5px]" : "h-8 px-2.5 text-xs";
	const posClass = placement === "top" ? "bottom-full mb-1.5" : "top-full mt-1.5";
	const alignClass = align === "right" ? "right-0" : "left-0";

	return (
		<div ref={rootRef} className="relative inline-flex">
			<button
				type="button"
				aria-expanded={open}
				onClick={() => setOpen((v) => !v)}
				className={`inline-flex cursor-pointer items-center gap-1.5 whitespace-nowrap rounded-md border font-medium transition-colors ${triggerHeight}`}
				style={
					active || open
						? {
								borderColor: "var(--fl-accent)",
								background: "var(--fl-accent-soft)",
								color: "var(--fl-accent)",
								fontWeight: 600,
							}
						: {
								borderColor: "var(--fl-border)",
								background: "var(--fl-surface)",
								color: "var(--fl-text)",
							}
				}
			>
				{icon}
				<span>{label}</span>
				{badgeCount > 0 && (
					<span
						className="inline-flex h-4 min-w-4 items-center justify-center rounded-full px-1 text-[10px] font-semibold"
						style={{
							background: "var(--fl-accent)",
							color: "var(--fl-accent-fg)",
						}}
					>
						{badgeCount}
					</span>
				)}
				<ChevronDown className="h-3.5 w-3.5 opacity-65" />
			</button>

			{open && (
				<div
					className={`absolute z-50 rounded-xl border p-2 shadow-xl ${posClass} ${alignClass}`}
					style={{
						minWidth,
						borderColor: "var(--fl-border)",
						background: "var(--fl-surface)",
					}}
				>
					{children(() => setOpen(false))}
				</div>
			)}
		</div>
	);
}

export function PopoverOption({
	label,
	selected,
	multi = false,
	trailing,
	onClick,
}: {
	label: string;
	selected: boolean;
	multi?: boolean;
	trailing?: ReactNode;
	onClick: () => void;
}) {
	return (
		<button
			type="button"
			onClick={onClick}
			className="flex w-full cursor-pointer items-center justify-between gap-2 rounded-md px-2 py-1.5 text-left text-xs transition-colors hover:bg-black/[0.04] dark:hover:bg-white/[0.05]"
			style={
				selected
					? {
							background: "var(--fl-accent-soft)",
							color: "var(--fl-accent)",
							fontWeight: 600,
						}
					: { color: "var(--fl-text)" }
			}
		>
			<span className="inline-flex min-w-0 items-center gap-2">
				{multi && (
					<span
						className="inline-flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded-[3px] border"
						style={
							selected
								? {
										background: "var(--fl-accent)",
										borderColor: "var(--fl-accent)",
										color: "var(--fl-accent-fg)",
									}
								: { borderColor: "var(--fl-border)" }
						}
					>
						{selected && <Check className="h-2.5 w-2.5" strokeWidth={3} />}
					</span>
				)}
				<span className="truncate">{label}</span>
			</span>
			{trailing ?? (!multi && selected ? <Check className="h-3.5 w-3.5 shrink-0" /> : null)}
		</button>
	);
}
