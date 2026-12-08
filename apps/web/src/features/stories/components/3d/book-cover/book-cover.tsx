import type { CSSProperties, ReactNode } from "react";
import {
	cloudsTexture,
	grainTexture,
	scuffsTexture,
} from "./procedural-textures";

export function BookCover({
	children,
	strength = 78,
}: {
	children: ReactNode;
	strength?: number;
}) {
	const style = {
		"--wear": Math.max(0, Math.min(100, strength)) / 100,
		"--paper-grain": grainTexture,
		"--paper-clouds": cloudsTexture,
		"--paper-scuffs": scuffsTexture,
	} as CSSProperties;
	return (
		<span
			className="relative isolate block size-full overflow-hidden bg-[#e6d9bd] [border-radius:calc(var(--wear)*9px)] [box-shadow:0_calc(var(--wear)*15px)_calc(var(--wear)*25px)_calc(var(--wear)*-16px)_#3d30295e,0_0_0_calc(var(--wear)*1px)_#73675140]"
			style={style}
		>
			<span className="absolute inset-0 overflow-hidden [&>img]:block [&>img]:size-full [&>img]:object-cover [filter:saturate(calc(1-var(--wear)*0.43))_sepia(calc(var(--wear)*0.36))_contrast(calc(1-var(--wear)*0.14))_brightness(calc(1+var(--wear)*0.07))]">
				{children}
			</span>
			<span
				className="pointer-events-none absolute inset-0 rounded-[inherit] bg-[#d0b16f] mix-blend-color [opacity:calc(var(--wear)*0.2)]"
				aria-hidden="true"
			/>
			<span
				className="pointer-events-none absolute inset-0 rounded-[inherit] bg-[image:var(--paper-clouds)] [background-size:100%_100%] mix-blend-multiply [opacity:calc(var(--wear)*0.44)]"
				aria-hidden="true"
			/>
			<span
				className="pointer-events-none absolute inset-0 rounded-[inherit] bg-[image:var(--paper-grain)] [background-size:150px_150px] mix-blend-soft-light [opacity:calc(var(--wear)*0.64)]"
				aria-hidden="true"
			/>
			<span
				className="pointer-events-none absolute inset-0 rounded-[inherit] [opacity:var(--wear)]"
				style={{
					background:
						"radial-gradient(ellipse at 0 0, #e8dcc0 0, transparent 9%), radial-gradient(ellipse at 100% 0, #e6d8ba 0, transparent 7%), radial-gradient(ellipse at 0 100%, #ded0af 0, transparent 7%), radial-gradient(ellipse at 100% 100%, #e8dcc0 0, transparent 8%)",
					boxShadow:
						"inset 0 0 0 1px #82745e90, inset 0 0 0 3px #e9ddc35c, inset 0 0 14px 2px #e1d3b185",
				}}
				aria-hidden="true"
			/>
			<span
				className="pointer-events-none absolute inset-0 rounded-[inherit] bg-[image:var(--paper-scuffs)] [background-size:100%_100%] [opacity:var(--wear)]"
				aria-hidden="true"
			/>
			<span
				className="pointer-events-none absolute inset-0 rounded-[inherit] [opacity:calc(var(--wear)*0.85)]"
				style={{
					background:
						"linear-gradient(90deg, #3a302c4f, transparent 1.4%, #f3e4c955 2%, #42372921 2.6%, transparent 4.6%, transparent 97.7%, #f4e8d044 99%, #54463244)",
				}}
				aria-hidden="true"
			/>
		</span>
	);
}
