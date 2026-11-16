import { useEffect, useEffectEvent, useRef, useState } from "react";

export function useStoryShelfEngine({
	count,
	paused,
	onOpen,
	onNearEnd,
}: {
	count: number;
	paused: boolean;
	onOpen: (index: number, element: HTMLButtonElement) => void;
	onNearEnd: () => void;
}) {
	const rootRef = useRef<HTMLElement>(null);
	const position = useRef({ current: 0, target: 0, suppressedUntil: 0 });
	const [active, setActive] = useState(0);
	const open = useEffectEvent(onOpen);
	const nearEnd = useEffectEvent(onNearEnd);
	const isPaused = useEffectEvent(() => paused);

	function select(index: number, element: HTMLButtonElement) {
		if (paused || performance.now() < position.current.suppressedUntil) return;
		if (Math.abs(index - position.current.current) < 0.5) {
			position.current.target = index;
			onOpen(index, element);
		} else position.current.target = index;
	}

	function step(direction: number) {
		if (!paused) {
			position.current.target = Math.max(
				0,
				Math.min(count - 1, Math.round(position.current.target) + direction),
			);
		}
	}

	useEffect(() => {
		const root = rootRef.current;
		if (!root || !count) return;
		const books = [
			...root.querySelectorAll<HTMLButtonElement>("[data-book-index]"),
		];
		const motion = matchMedia("(prefers-reduced-motion: reduce)");
		const state = position.current;
		let reduced = motion.matches;
		let frame = 0;
		let wheelTimer: ReturnType<typeof setTimeout> | undefined;
		let last = performance.now();
		let height = 300;
		let width = root.clientWidth;
		let hover = -1;
		let tiltX = 0;
		let tiltY = 0;
		let pointerX = 0;
		let pointerY = 0;
		let down: {
			x: number;
			y: number;
			target: number;
			dragging: boolean;
		} | null = null;
		let reported = -1;
		let followShelfFocus = books.includes(
			document.activeElement as HTMLButtonElement,
		);
		let requested = false;
		const lifts = books.map(() => 0);
		const clamp = (value: number) => Math.max(0, Math.min(count - 1, value));
		state.current = clamp(state.current);
		state.target = clamp(state.target);

		function measure() {
			width = root?.clientWidth ?? width;
			height = Math.min(width < 640 ? width * 0.65 : width * 0.37, 360);
			root?.style.setProperty("--book-height", `${height}px`);
			root?.style.setProperty("--spine-width", `${height * 0.169}px`);
			root?.style.setProperty("--cover-width", `${height * 0.75}px`);
		}
		const resize = new ResizeObserver(measure);
		resize.observe(root);
		measure();

		const onFocusIn = () => {
			followShelfFocus = true;
		};
		const onFocusOut = (event: FocusEvent) => {
			if (
				event.relatedTarget instanceof Node &&
				!root.contains(event.relatedTarget)
			)
				followShelfFocus = false;
		};
		const onOutsidePointer = (event: PointerEvent) => {
			if (event.target instanceof Node && !root.contains(event.target))
				followShelfFocus = false;
		};
		const onMotion = () => {
			reduced = motion.matches;
		};
		const onDown = (event: PointerEvent) => {
			if (event.button !== 0 || isPaused()) return;
			down = {
				x: event.clientX,
				y: event.clientY,
				target: state.target,
				dragging: false,
			};
			state.suppressedUntil = 0;
		};
		const onMove = (event: PointerEvent) => {
			if (isPaused()) return;
			const rect = root.getBoundingClientRect();
			pointerX = Math.max(
				-1,
				Math.min(
					1,
					(event.clientX - rect.left - width / 2) / Math.max(width / 2, 1),
				),
			);
			pointerY = Math.max(
				-1,
				Math.min(
					1,
					(event.clientY - rect.top - rect.height / 2) /
						Math.max(rect.height / 2, 1),
				),
			);
			const book =
				event.target instanceof Element
					? event.target.closest<HTMLElement>("[data-book-index]")
					: null;
			hover = book ? Number(book.dataset.bookIndex) : -1;
			if (!down) return;
			const dx = event.clientX - down.x;
			const dy = event.clientY - down.y;
			if (!down.dragging && Math.abs(dy) > Math.abs(dx) && Math.abs(dy) > 8) {
				down = null;
				return;
			}
			if (Math.abs(dx) > 5) down.dragging = true;
			if (down.dragging) {
				state.target = clamp(down.target - dx / (height * 0.199));
				state.suppressedUntil = performance.now() + 350;
			}
		};
		const onUp = () => {
			if (down?.dragging) {
				state.target = clamp(Math.round(state.target));
				state.suppressedUntil = performance.now() + 350;
			}
			down = null;
		};
		const onLeave = () => {
			hover = -1;
			pointerX = 0;
			pointerY = 0;
		};
		const onWheel = (event: WheelEvent) => {
			if (isPaused() || event.ctrlKey) return;
			const unit =
				event.deltaMode === 1
					? 16
					: event.deltaMode === 2
						? root.clientHeight
						: 1;
			const delta =
				(Math.abs(event.deltaX) > Math.abs(event.deltaY)
					? event.deltaX
					: event.deltaY) * unit;
			const next = clamp(state.target + (delta / (height * 0.199)) * 0.5);
			if (next === state.target) return;
			event.preventDefault();
			state.target = next;
			clearTimeout(wheelTimer);
			wheelTimer = setTimeout(() => {
				state.target = clamp(Math.round(state.target));
			}, 160);
		};
		const onKey = (event: KeyboardEvent) => {
			if (isPaused()) return;
			if (event.key === "Tab") followShelfFocus = false;
			if (
				event.key === "ArrowLeft" ||
				event.key === "ArrowRight" ||
				event.key === "Home" ||
				event.key === "End"
			) {
				event.preventDefault();
				state.target =
					event.key === "Home"
						? 0
						: event.key === "End"
							? count - 1
							: clamp(
									Math.round(state.target) +
										(event.key === "ArrowLeft" ? -1 : 1),
								);
			} else if (event.key === "Enter" && event.target === root) {
				event.preventDefault();
				const index = clamp(Math.round(state.current));
				const book = books[index];
				if (book) {
					state.target = index;
					open(index, book);
				}
			}
		};
		root.addEventListener("pointerdown", onDown);
		root.addEventListener("focusin", onFocusIn);
		root.addEventListener("focusout", onFocusOut);
		window.addEventListener("pointerdown", onOutsidePointer);
		window.addEventListener("pointermove", onMove);
		window.addEventListener("pointerup", onUp);
		window.addEventListener("pointercancel", onUp);
		root.addEventListener("pointerleave", onLeave);
		root.addEventListener("wheel", onWheel, { passive: false });
		root.addEventListener("keydown", onKey);
		motion.addEventListener("change", onMotion);

		function tick(now: number) {
			const dt = Math.min((now - last) / 1000, 0.05);
			last = now;
			if (isPaused()) {
				frame = requestAnimationFrame(tick);
				return;
			}
			state.current = reduced
				? state.target
				: state.current +
					(state.target - state.current) *
						(1 - Math.exp(-(down?.dragging ? 18 : 5.2) * dt));
			if (Math.abs(state.target - state.current) < 0.0001)
				state.current = state.target;
			const index = clamp(Math.round(state.current));

			if (index !== reported) {
				reported = index;
				setActive(index);
			}
			if (!isPaused() && index >= count - 3 && !requested) {
				requested = true;
				nearEnd();
			}
			const follow = reduced ? 1 : 1 - Math.exp(-10 * dt);
			tiltX += ((reduced || isPaused() ? 0 : -pointerY * 6) - tiltX) * follow;
			tiltY += ((reduced || isPaused() ? 0 : pointerX * 9) - tiltY) * follow;
			books.forEach((book, i) => {
				const r = i - state.current;
				const a = Math.abs(r);
				const bend =
					a < 1
						? (r + Math.sin(Math.PI * r) / Math.PI) / 2
						: Math.sign(r) * 0.5;
				const x = r * height * 0.199 + height * (0.75 - 0.169 + 0.048) * bend;
				const visible = Math.abs(x) < width / 2 + height * 0.75;
				book.style.visibility = visible ? "visible" : "hidden";
				book.tabIndex = index === i ? 0 : -1;
				if (!visible) return;
				const p = Math.max(0, 1 - a);
				const o = p * p * (3 - 2 * p);
				const lift = hover === i && a > 0.5 && !isPaused() ? 1 : 0;
				lifts[i] += (lift - (lifts[i] ?? 0)) * follow;
				book.style.transform = `translate3d(${x}px,${-o * 0.025 * height - (lifts[i] ?? 0) * 0.045 * height}px,${o * 0.2 * height}px) rotateZ(${-4.5 * o}deg) rotateX(${tiltX * o}deg) rotateY(${(-90 + tiltY) * o}deg)`;
				book.style.zIndex = String(Math.round(100 - a * 4));
				book.style.setProperty("--spine-shade", String(o * 0.55));
				book.style.setProperty("--cover-shade", String((1 - o) * 0.5));
			});
			if (followShelfFocus && document.activeElement !== books[index])
				books[index]?.focus({ preventScroll: true });
			frame = requestAnimationFrame(tick);
		}
		frame = requestAnimationFrame(tick);
		return () => {
			cancelAnimationFrame(frame);
			clearTimeout(wheelTimer);
			resize.disconnect();
			root.removeEventListener("pointerdown", onDown);
			root.removeEventListener("focusin", onFocusIn);
			root.removeEventListener("focusout", onFocusOut);
			window.removeEventListener("pointerdown", onOutsidePointer);
			window.removeEventListener("pointermove", onMove);
			window.removeEventListener("pointerup", onUp);
			window.removeEventListener("pointercancel", onUp);
			root.removeEventListener("pointerleave", onLeave);
			root.removeEventListener("wheel", onWheel);
			root.removeEventListener("keydown", onKey);
			motion.removeEventListener("change", onMotion);
		};
	}, [count]);
	return {
		rootRef,
		active: Math.min(active, Math.max(0, count - 1)),
		select,
		step,
	};
}
