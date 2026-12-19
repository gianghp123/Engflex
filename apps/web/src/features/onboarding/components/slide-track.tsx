import { type ReactNode, useLayoutEffect, useRef } from "react";

export interface Slide {
	key: string;
	node: ReactNode;
}

/** Horizontal slide track: one slide at a time, no step numbers or indicators. */
export function SlideTrack({
	index,
	slides,
}: {
	index: number;
	slides: Slide[];
}) {
	const viewportRef = useRef<HTMLDivElement>(null);
	const slideRefs = useRef<Array<HTMLDivElement | null>>([]);

	// Only the active slide owns the viewport height. Every slide shares the
	// flex row below, so without this the tallest slide (the results summary)
	// fixes the card height — and its draft-driven rows reflow that height
	// (and the centered card with it) while earlier options are being picked.
	useLayoutEffect(() => {
		const viewport = viewportRef.current;
		const active = slideRefs.current[index];
		if (!viewport || !active) return;

		const sync = () => {
			viewport.style.height = `${active.getBoundingClientRect().height}px`;
		};
		sync();

		const observer = new ResizeObserver(sync);
		observer.observe(active);
		return () => observer.disconnect();
	}, [index]);

	return (
		<div
			ref={viewportRef}
			className="overflow-hidden transition-[height] duration-300 ease-out"
		>
			<div
				className="flex items-start transition-transform duration-300 ease-out"
				style={{ transform: `translateX(-${index * 100}%)` }}
			>
				{slides.map((slide, slideIndex) => (
					<div
						key={slide.key}
						ref={(node) => {
							slideRefs.current[slideIndex] = node;
						}}
						className="w-full shrink-0"
						aria-hidden={slideIndex !== index}
						inert={slideIndex !== index}
						data-mobile-ignore={slideIndex !== index ? "true" : undefined}
					>
						{slide.node}
					</div>
				))}
			</div>
		</div>
	);
}
