import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { examKeys } from "#/features/exams/queries";
import {
	createExamCategory,
	createExamTest,
	deleteExamCategory,
	deleteExamTest,
	getAuthoringTest,
	publishExamTest,
	unpublishExamTest,
	updateExamCategory,
	updateExamTest,
	uploadExamMedia,
} from "./service";

export const adminExamKeys = {
	all: ["admin", "exams"] as const,
	test: (id: string) => [...adminExamKeys.all, "test", id] as const,
};

export function useAuthoringTest(id: string | null) {
	return useQuery({
		queryKey: adminExamKeys.test(id ?? "none"),
		queryFn: () => getAuthoringTest(id ?? ""),
		enabled: Boolean(id),
		// The editor holds a local buffer of this; refetching under the
		// author's cursor would fight whatever they are typing.
		refetchOnWindowFocus: false,
	});
}

/** Every write invalidates the learner-facing catalogue too: publishing
 *  or deleting changes what shows up in the public listing, and a stale
 *  cache there is how an admin concludes the save did not work. */
function useAuthoringMutation<TArgs, TResult>(
	mutationFn: (args: TArgs) => Promise<TResult>,
) {
	const client = useQueryClient();
	return useMutation({
		mutationFn,
		onSuccess: async () => {
			await Promise.all([
				client.invalidateQueries({ queryKey: adminExamKeys.all }),
				client.invalidateQueries({ queryKey: examKeys.all }),
			]);
		},
	});
}

export function useCreateExamCategory() {
	return useAuthoringMutation(createExamCategory);
}

export function useUpdateExamCategory() {
	return useAuthoringMutation(
		({
			id,
			...payload
		}: { id: string } & Parameters<typeof updateExamCategory>[1]) =>
			updateExamCategory(id, payload),
	);
}

export function useDeleteExamCategory() {
	return useAuthoringMutation((id: string) => deleteExamCategory(id));
}

export function useCreateExamTest() {
	return useAuthoringMutation(createExamTest);
}

export function useUpdateExamTest() {
	return useAuthoringMutation(
		({
			id,
			...payload
		}: { id: string } & Parameters<typeof updateExamTest>[1]) =>
			updateExamTest(id, payload),
	);
}

export function useDeleteExamTest() {
	return useAuthoringMutation((id: string) => deleteExamTest(id));
}

export function usePublishExamTest() {
	return useAuthoringMutation((id: string) => publishExamTest(id));
}

export function useUnpublishExamTest() {
	return useAuthoringMutation((id: string) => unpublishExamTest(id));
}

export function useUploadExamMedia() {
	return useMutation({ mutationFn: uploadExamMedia });
}
