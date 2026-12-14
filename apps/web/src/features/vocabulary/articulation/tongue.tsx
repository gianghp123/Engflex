// Copied from engclaw @ 1afe29e (GPL-3.0) — private graduation project, not published (spec D12).
// Only colour classes changed: they now read the scoped --art-* tokens so the
// widget keeps engclaw's exact palette inside engflex's theme.
import { useEffect, useRef, useState } from "react";
import { usePrefersReducedMotion } from "#/hooks/use-prefers-reduced-motion";
import { m } from "#/paraglide/messages";
import {
	jawPath,
	lowerTeethY,
	POSE_KEYS,
	type Pose,
	palatePath,
	tonguePath,
} from "./poses";

/** How quickly the drawn pose catches up with the target (time constant, ms). */
const TWEEN_MS = 60;
const SETTLED = 0.05;

const far = (a: Pose, b: Pose): boolean =>
	POSE_KEYS.some((k) => Math.abs(a[k] - b[k]) > SETTLED);

/** Drawn pose that eases toward `target`; jumps straight there with reduced motion. */
function useTweenedPose(target: Pose, reduced: boolean): Pose {
	const [shown, setShown] = useState<Pose>(target);
	const ref = useRef<Pose>(target);
	useEffect(() => {
		if (reduced) {
			ref.current = target;
			setShown(target);
			return;
		}
		let raf = 0;
		let last = performance.now();
		const step = (now: number): void => {
			const k = 1 - Math.exp(-(now - last) / TWEEN_MS);
			last = now;
			const cur = ref.current;
			const next = { ...cur };
			for (const key of POSE_KEYS) {
				next[key] = cur[key] + (target[key] - cur[key]) * k;
			}
			ref.current = far(next, target) ? next : target;
			setShown(ref.current);
			if (ref.current !== target) raf = requestAnimationFrame(step);
		};
		raf = requestAnimationFrame(step);
		return () => cancelAnimationFrame(raf);
	}, [target, reduced]);
	return shown;
}

/** Side view of the mouth for one pose; eases between poses (jumps with reduced motion). */
export function Tongue({
	pose,
	phone,
	showProfile = false,
}: {
	pose: Pose;
	phone: string;
	showProfile?: boolean;
}) {
	const reduced = usePrefersReducedMotion();
	const p = useTweenedPose(pose, reduced);
	return (
		<TongueDiagram
			pose={p}
			phone={phone}
			showProfile={showProfile}
			label={m["common.articulation.tongueAlt"]({ phone: phone || "rest" })}
		/>
	);
}

/** The drawing itself: palate, jaw, teeth, lips, tongue and voicing/nasal markers for a pose. */
export function TongueDiagram({
	pose: p,
	phone,
	label,
	showProfile = false,
}: {
	pose: Pose;
	phone: string;
	label: string;
	showProfile?: boolean;
}) {
	const ly = lowerTeethY(p);
	return (
		<svg
			viewBox="0 0 200 160"
			role="img"
			aria-label={label}
			data-testid="tongue"
			data-phone={phone}
			className="art-tongue"
		>
			{showProfile && (
				<path
					d={`M32 10Q62 2 107 12Q161 24 173 64L175 137M32 10Q23 19 23 28L9 45Q7 50 17 50L18 54M14 ${ly + 9}Q10 ${ly + 29} 42 ${ly + 31}L113 ${ly + 33}L130 153`}
					fill="none"
					strokeWidth="2"
					strokeLinecap="round"
					stroke="color-mix(in oklab, var(--art-fg) 40%, transparent)"
					data-testid="articulation-profile"
				/>
			)}
			<g
				fill="none"
				strokeLinecap="round"
				strokeLinejoin="round"
				stroke="color-mix(in oklab, var(--art-fg) 60%, transparent)"
			>
				{/* Nasal airflow, shown while the soft palate is lowered. */}
				<path
					d="M128 40Q90 6 36 26"
					strokeDasharray="4 4"
					stroke="var(--art-primary)"
					opacity={p.velum}
				/>
				<path d={palatePath(p.velum)} strokeWidth="3" />
				<path d="M150 38C156 80 152 116 144 150" strokeWidth="3" />
				<path d={jawPath(p)} strokeWidth="3" />
			</g>
			<path
				d={tonguePath(p)}
				data-testid="tongue-shape"
				className="art-tongue-shape"
				strokeWidth="2"
				strokeLinejoin="round"
			/>
			<g
				fill="var(--art-bg)"
				stroke="color-mix(in oklab, var(--art-fg) 60%, transparent)"
				strokeWidth="1.5"
			>
				<rect x="26" y="52" width="8" height="18" rx="2" />
				<rect x="26" y={ly} width="8" height="14" rx="2" />
			</g>
			<g
				fill="color-mix(in oklab, var(--art-rose-400) 80%, transparent)"
				stroke="var(--art-rose-500)"
				strokeWidth="1.5"
			>
				<ellipse cx={16 + p.prot} cy="58" rx="8" ry="7" />
				<ellipse cx={18 + p.prot} cy={ly + 4 - p.lift} rx="8" ry="6" />
			</g>
			{showProfile && ["ɕ", "ʂ", "s", "x", "h", "f"].includes(phone) && (
				<path
					d="M23 73Q15 76 5 76m5-4-5 4 5 4"
					fill="none"
					strokeWidth="2"
					strokeLinecap="round"
					strokeLinejoin="round"
					stroke="var(--art-primary)"
					data-testid="articulation-airflow"
				/>
			)}
			{/* Vocal folds: the zigzag shows while the sound is voiced. */}
			<path
				d="M164 112l5 5-5 5 5 5"
				fill="none"
				strokeWidth="2"
				strokeLinecap="round"
				strokeLinejoin="round"
				stroke="var(--art-primary)"
				opacity={p.voice}
			/>
		</svg>
	);
}
