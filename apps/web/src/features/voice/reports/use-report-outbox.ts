"use client";

import type { ConversationReportCategory } from "@engflex/contracts";
import { useCallback, useEffect, useState } from "react";
import {
	enqueueReport,
	flushReports,
	listPendingReports,
	type PendingReport,
} from "./outbox";

export function useReportOutbox() {
	const [pending, setPending] = useState(0);
	const [flushing, setFlushing] = useState(false);

	const refresh = useCallback(async () => {
		try {
			setPending((await listPendingReports()).length);
		} catch {
			setPending(0);
		}
	}, []);

	useEffect(() => {
		void refresh();
		void flushReports().finally(refresh);
		const onOnline = () => {
			void flushReports().finally(refresh);
		};
		window.addEventListener("online", onOnline);
		return () => window.removeEventListener("online", onOnline);
	}, [refresh]);

	const report = useCallback(
		async (input: {
			conversationId: string;
			category: ConversationReportCategory;
			message: string;
			clientErrorCode: string;
		}) => {
			const row: PendingReport = {
				...input,
				clientEventId: crypto.randomUUID(),
				createdAt: new Date().toISOString(),
			};
			await enqueueReport(row);
			await refresh();
			setFlushing(true);
			try {
				return await flushReports();
			} finally {
				setFlushing(false);
				await refresh();
			}
		},
		[refresh],
	);

	return { pending, flushing, report };
}
