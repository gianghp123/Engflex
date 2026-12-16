import type { GrantSubscription, GrantUserCredits } from "@engflex/contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
	getSubscriptionDetail,
	grantSubscription,
	grantUserCredits,
	listUsers,
	revokeSubscription,
	updateUserRole,
} from "#/features/admin/users/service";

const keys = {
	list: (page: number, pageSize: number, search: string) =>
		["admin", "users", page, pageSize, search] as const,
	subscriptionDetail: (userId: string) =>
		["admin", "users", userId, "subscription-detail"] as const,
};

export function useAdminUsers(page: number, pageSize: number, search: string) {
	return useQuery({
		queryKey: keys.list(page, pageSize, search),
		queryFn: () => listUsers(page, pageSize, search),
	});
}

export function useUpdateUserRole() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({ id, role }: { id: string; role: string }) =>
			updateUserRole(id, role),
		onSuccess: () =>
			queryClient.invalidateQueries({ queryKey: ["admin", "users"] }),
	});
}

export function useGrantSubscription() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({
			userId,
			body,
		}: {
			userId: string;
			body: GrantSubscription;
		}) => grantSubscription(userId, body),
		onSuccess: () =>
			queryClient.invalidateQueries({ queryKey: ["admin", "users"] }),
	});
}

export function useRevokeSubscription() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (userId: string) => revokeSubscription(userId),
		onSuccess: () =>
			queryClient.invalidateQueries({ queryKey: ["admin", "users"] }),
	});
}

export function useSubscriptionDetail(userId: string) {
	return useQuery({
		queryKey: keys.subscriptionDetail(userId),
		queryFn: () => getSubscriptionDetail(userId),
		enabled: userId.length > 0,
	});
}

export function useGrantUserCredits() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({
			userId,
			body,
		}: {
			userId: string;
			body: GrantUserCredits;
		}) => grantUserCredits(userId, body),
		onSuccess: () =>
			queryClient.invalidateQueries({ queryKey: ["admin", "users"] }),
	});
}
