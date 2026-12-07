import type { ConversationReportCategory } from "@engflex/contracts";
import { ApiError } from "#/lib/api";
import { submitConversationReport } from "./service";

export type PendingReport = {
	clientEventId: string;
	conversationId: string;
	category: ConversationReportCategory;
	message: string;
	clientErrorCode: string;
	createdAt: string;
};

const DB_NAME = "engflex-reports";
const STORE = "reports";
const DB_VERSION = 1;

function openDB(): Promise<IDBDatabase> {
	return new Promise((resolve, reject) => {
		if (typeof indexedDB === "undefined") {
			reject(new Error("indexedDB unavailable"));
			return;
		}
		const request = indexedDB.open(DB_NAME, DB_VERSION);
		request.onupgradeneeded = () => {
			const db = request.result;
			if (!db.objectStoreNames.contains(STORE)) {
				db.createObjectStore(STORE, { keyPath: "clientEventId" });
			}
		};
		request.onsuccess = () => resolve(request.result);
		request.onerror = () => reject(request.error);
	});
}

export async function enqueueReport(report: PendingReport): Promise<void> {
	const db = await openDB();
	await new Promise<void>((resolve, reject) => {
		const tx = db.transaction(STORE, "readwrite");
		tx.objectStore(STORE).put(report);
		tx.oncomplete = () => resolve();
		tx.onerror = () => reject(tx.error);
	});
	db.close();
}

export async function listPendingReports(): Promise<PendingReport[]> {
	const db = await openDB();
	const rows = await new Promise<PendingReport[]>((resolve, reject) => {
		const tx = db.transaction(STORE, "readonly");
		const request = tx.objectStore(STORE).getAll();
		request.onsuccess = () => resolve(request.result as PendingReport[]);
		request.onerror = () => reject(request.error);
	});
	db.close();
	return rows.sort((a, b) => a.createdAt.localeCompare(b.createdAt));
}

export async function removeReport(clientEventId: string): Promise<void> {
	const db = await openDB();
	await new Promise<void>((resolve, reject) => {
		const tx = db.transaction(STORE, "readwrite");
		tx.objectStore(STORE).delete(clientEventId);
		tx.oncomplete = () => resolve();
		tx.onerror = () => reject(tx.error);
	});
	db.close();
}

export type FlushResult = { sent: number; kept: number; rejected: number };
let flushing: Promise<FlushResult> | null = null;

/** Flush the queue. Network/5xx/401/403 keep the report; a deterministic
 *  validation 4xx drops it (retrying cannot succeed). The module-level
 *  promise prevents two room hooks from double-sending. */
export function flushReports(): Promise<FlushResult> {
	if (flushing) return flushing;
	flushing = (async () => {
		const result: FlushResult = { sent: 0, kept: 0, rejected: 0 };
		let rows: PendingReport[] = [];
		try {
			rows = await listPendingReports();
		} catch {
			// IndexedDB unavailable (private mode / old browser): there is
			// nothing durable to flush; the dialog shows the support link.
			return result;
		}
		for (const row of rows) {
			try {
				await submitConversationReport(row.conversationId, {
					category: row.category,
					message: row.message,
					clientEventId: row.clientEventId,
					clientErrorCode: row.clientErrorCode,
				});
				await removeReport(row.clientEventId);
				result.sent += 1;
			} catch (error) {
				const status = error instanceof ApiError ? error.status : 0;
				if (
					status >= 400 &&
					status < 500 &&
					status !== 401 &&
					status !== 403 &&
					status !== 429
				) {
					await removeReport(row.clientEventId);
					result.rejected += 1;
				} else {
					result.kept += 1;
				}
			}
		}
		return result;
	})().finally(() => {
		flushing = null;
	});
	return flushing;
}
