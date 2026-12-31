import {
	keepPreviousData,
	useInfiniteQuery,
	useMutation,
	useQuery,
	useQueryClient,
} from "@tanstack/react-query";
import createClient from "openapi-fetch";
import type { components, paths } from "./schema";

export type Source = components["schemas"]["Source"];
export type Account = components["schemas"]["Account"];
export type Subscription = components["schemas"]["Subscription"];
export type EntrySummary = components["schemas"]["EntrySummary"];
export type EntryDetail = components["schemas"]["EntryDetail"];
export type EntryImage = components["schemas"]["EntryImage"];
export type EntryResource = components["schemas"]["EntryResource"];
export type ViewMode = components["schemas"]["ViewMode"];
export type LockKind = components["schemas"]["LockKind"];
export type CreateSubscriptionRequest = components["schemas"]["CreateSubscriptionRequest"];
export type UpdateEntryStateRequest = components["schemas"]["UpdateEntryStateRequest"];

export const apiClient = createClient<paths>({
	baseUrl: "",
});

export function setAuthBearerToken(token: string | null): void {
	apiClient.use({
		onRequest({ request }) {
			if (token) {
				request.headers.set("Authorization", `Bearer ${token}`);
			}
			return request;
		},
	});
}

export interface EntriesQueryInput {
	sourceId?: string;
	sourceIds?: string[];
	subscriptionId?: string;
	groupName?: string;
	unreadOnly?: boolean;
	starredOnly?: boolean;
	hasResources?: boolean;
	since?: string;
	until?: string;
	lockKind?: LockKind;
	lockUnlocked?: boolean;
	query?: string;
	sort: "time" | "heat";
	sortDir?: "asc" | "desc";
	sortMetric?: string | null;
	limit?: number;
}

export function useSources() {
	return useQuery({
		queryKey: ["sources"],
		queryFn: async () => {
			const { data, error } = await apiClient.GET("/api/v1/sources");
			if (error) throw new Error(error.detail ?? error.title);
			return data.items;
		},
	});
}

export function useAccounts() {
	return useQuery({
		queryKey: ["accounts"],
		queryFn: async () => {
			const { data, error } = await apiClient.GET("/api/v1/accounts");
			if (error) throw new Error(error.detail ?? error.title);
			return data.items;
		},
	});
}

export function useSubscriptions() {
	return useQuery({
		queryKey: ["subscriptions"],
		queryFn: async () => {
			const { data, error } = await apiClient.GET("/api/v1/subscriptions");
			if (error) throw new Error(error.detail ?? error.title);
			return data.items;
		},
	});
}

function buildEntriesQueryParams(input: EntriesQueryInput) {
	return {
		source_id: input.sourceId,
		source_ids:
			input.sourceIds && input.sourceIds.length > 0 ? input.sourceIds.join(",") : undefined,
		subscription_id: input.subscriptionId,
		group_name: input.groupName,
		unread_only: input.unreadOnly || undefined,
		starred_only: input.starredOnly || undefined,
		has_resources: input.hasResources || undefined,
		since: input.since,
		until: input.until,
		lock_kind: input.lockKind,
		lock_unlocked: input.lockUnlocked,
		query: input.query?.trim() || undefined,
		sort: input.sort,
		sort_dir: input.sortDir,
		sort_metric: input.sortMetric || undefined,
	};
}

export function useEntries(input: EntriesQueryInput, enabled = true) {
	return useInfiniteQuery({
		queryKey: ["entries", "cursor", input],
		enabled,
		initialPageParam: undefined as string | undefined,
		queryFn: async ({ pageParam }) => {
			const { data, error } = await apiClient.GET("/api/v1/entries", {
				params: {
					query: {
						...buildEntriesQueryParams(input),
						cursor: pageParam,
						limit: input.limit ?? 50,
					},
				},
			});
			if (error) throw new Error(error.detail ?? error.title);
			return data;
		},
		getNextPageParam: (lastPage) =>
			lastPage.has_more && lastPage.next_cursor ? lastPage.next_cursor : undefined,
	});
}

export function useEntriesPage(
	input: EntriesQueryInput & { page: number; pageSize: number },
	enabled = true,
) {
	return useQuery({
		queryKey: ["entries", "page", input],
		enabled,
		placeholderData: keepPreviousData,
		queryFn: async () => {
			const { data, error } = await apiClient.GET("/api/v1/entries", {
				params: {
					query: {
						...buildEntriesQueryParams(input),
						page: input.page,
						limit: input.pageSize,
						include_total: true,
					},
				},
			});
			if (error) throw new Error(error.detail ?? error.title);
			return data;
		},
	});
}

export function useEntryDetail(entryId: string | null) {
	return useQuery({
		queryKey: ["entry", entryId],
		enabled: Boolean(entryId),
		queryFn: async () => {
			if (!entryId) return null;
			const { data, error } = await apiClient.GET("/api/v1/entries/{entry_id}", {
				params: { path: { entry_id: entryId } },
			});
			if (error) throw new Error(error.detail ?? error.title);
			return data;
		},
	});
}

export function useUpdateEntryState() {
	const qc = useQueryClient();
	return useMutation({
		mutationFn: async (vars: { entryId: string; body: UpdateEntryStateRequest }) => {
			const { data, error } = await apiClient.PATCH("/api/v1/entries/{entry_id}/state", {
				params: { path: { entry_id: vars.entryId } },
				body: vars.body,
			});
			if (error) throw new Error(error.detail ?? error.title);
			return data;
		},
		onSuccess: (updated) => {
			void qc.invalidateQueries({ queryKey: ["entries"] });
			void qc.invalidateQueries({ queryKey: ["entry", updated.id] });
		},
	});
}

export function useBulkMarkRead() {
	const qc = useQueryClient();
	return useMutation({
		mutationFn: async (body: {
			entry_ids?: string[];
			subscription_id?: string;
			source_id?: string;
		}) => {
			const { data, error } = await apiClient.POST("/api/v1/entries/mark-read", {
				body,
			});
			if (error) throw new Error(error.detail ?? error.title);
			return data;
		},
		onSuccess: () => {
			void qc.invalidateQueries({ queryKey: ["entries"] });
		},
	});
}

export function useCreateSubscription() {
	const qc = useQueryClient();
	return useMutation({
		mutationFn: async (body: CreateSubscriptionRequest) => {
			const { data, error } = await apiClient.POST("/api/v1/subscriptions", { body });
			if (error) throw new Error(error.detail ?? error.title);
			return data;
		},
		onSuccess: () => {
			void qc.invalidateQueries({ queryKey: ["subscriptions"] });
		},
	});
}

export function useTriggerSync() {
	return useMutation({
		mutationFn: async (subscriptionId: string) => {
			const { data, error } = await apiClient.POST("/api/v1/subscriptions/{subscription_id}/sync", {
				params: { path: { subscription_id: subscriptionId } },
			});
			if (error) throw new Error(error.detail ?? error.title);
			return data;
		},
	});
}
