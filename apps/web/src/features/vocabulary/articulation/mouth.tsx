// Copied from engclaw @ 1afe29e (GPL-3.0) — private graduation project, not published (spec D12).
import { mouthSrc } from "./mouths";

/** One photo-real mouth still (CMU39 viseme set). */
export function Mouth({ viseme, alt }: { viseme: string; alt: string }) {
	return (
		<img
			src={mouthSrc(viseme)}
			alt={alt}
			data-testid="mouth"
			data-viseme={viseme}
			className="art-mouth"
		/>
	);
}
