/**
 * Browser-only store for read-aloud takes. The API scores audio and discards
 * it, never storing it server-side; like video shadowing's local blob replay,
 * the take lives only on this device. Persisting it in IndexedDB keeps
 * "Listen to yourself" available when a scored item panel is rehydrated after
 * a reload or when the learner returns to the activity.
 */
const DB_NAME = "engflex-lessons";
const STORE = "read-aloud-recordings";
const DB_VERSION = 1;
const MAX_AGE_MS = 7 * 24 * 60 * 60 * 1000;

export function readAloudRecordingKey(input: {
	lessonId: string;
	attemptId: string;
	activityId: string;
	itemIndex: number;
}): string {
	return [
		input.lessonId,
		input.attemptId,
		input.activityId,
		String(input.itemIndex),
	].join(":");
}

type StoredRecording = {
	key: string;
	blob: Blob;
	updatedAt: number;
};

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
				db.createObjectStore(STORE, { keyPath: "key" });
			}
		};
		request.onsuccess = () => resolve(request.result);
		request.onerror = () => reject(request.error);
	});
}

export async function loadReadAloudRecording(
	key: string,
): Promise<Blob | null> {
	try {
		const db = await openDB();
		const row = await new Promise<StoredRecording | undefined>(
			(resolve, reject) => {
				const tx = db.transaction(STORE, "readonly");
				const request = tx.objectStore(STORE).get(key);
				request.onsuccess = () =>
					resolve(request.result as StoredRecording | undefined);
				request.onerror = () => reject(request.error);
			},
		);
		db.close();
		return row?.blob ?? null;
	} catch {
		return null;
	}
}

export async function saveReadAloudRecording(
	key: string,
	blob: Blob,
): Promise<void> {
	try {
		const db = await openDB();
		const now = Date.now();
		await new Promise<void>((resolve, reject) => {
			const tx = db.transaction(STORE, "readwrite");
			tx.objectStore(STORE).put({
				key,
				blob,
				updatedAt: now,
			} satisfies StoredRecording);
			tx.oncomplete = () => resolve();
			tx.onerror = () => reject(tx.error);
		});
		pruneExpired(db, now);
		db.close();
	} catch {
		// Best-effort browser storage: private mode / missing IndexedDB leaves
		// the live in-memory blob URL as the replay source for this session.
	}
}

/** Drop takes older than a week; failures never affect the just-saved take. */
function pruneExpired(db: IDBDatabase, now: number): void {
	try {
		const tx = db.transaction(STORE, "readwrite");
		const store = tx.objectStore(STORE);
		const request = store.getAll();
		request.onerror = () => {};
		request.onsuccess = () => {
			for (const row of request.result as StoredRecording[]) {
				if (now - row.updatedAt > MAX_AGE_MS) store.delete(row.key);
			}
		};
		tx.onerror = () => {};
		tx.onabort = () => {};
	} catch {
		// Pruning is optional housekeeping.
	}
}
