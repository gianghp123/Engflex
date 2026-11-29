import { useEffect, useState } from "react";

/** Ticks down from maxSeconds and fires onExpire once at zero. NaN/zero/undefined means no countdown: returns 0 and never fires. */
export function useSessionCountdown(
	maxSeconds: number | undefined,
	onExpire: () => void,
): number {
	const totalSec =
		typeof maxSeconds === "number" &&
		Number.isFinite(maxSeconds) &&
		maxSeconds > 0
			? Math.round(maxSeconds)
			: 0;
	const [left, setLeft] = useState(totalSec);
	useEffect(() => setLeft(totalSec), [totalSec]);
	useEffect(() => {
		if (!totalSec || left <= 0) return;
		const timer = setTimeout(() => {
			setLeft((v) => v - 1);
			if (left <= 1) onExpire();
		}, 1000);
		return () => clearTimeout(timer);
	}, [left, totalSec, onExpire]);
	return left;
}
