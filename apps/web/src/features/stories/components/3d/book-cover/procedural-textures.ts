export const svgURL = (svg: string) =>
	`url("data:image/svg+xml,${encodeURIComponent(svg)}")`;

export const grainTexture = svgURL(
	`<svg xmlns="http://www.w3.org/2000/svg" width="190" height="190"><filter id="n"><feTurbulence type="fractalNoise" baseFrequency=".76" numOctaves="4" stitchTiles="stitch"/><feColorMatrix type="saturate" values="0"/></filter><path fill="#96856e" filter="url(#n)" d="M0 0h190v190H0z"/></svg>`,
);

export const cloudsTexture = svgURL(
	`<svg xmlns="http://www.w3.org/2000/svg" width="474" height="900"><filter id="n"><feTurbulence type="fractalNoise" baseFrequency=".017 .029" numOctaves="3" seed="12"/><feColorMatrix type="matrix" values="0 0 0 0 .39 0 0 0 0 .29 0 0 0 0 .15 0 0 0 .55 0"/></filter><path filter="url(#n)" d="M0 0h474v900H0z"/></svg>`,
);

export function generateScuffsTexture() {
	let seed = 1958;
	const random = () => {
		seed = (seed * 1664525 + 1013904223) >>> 0;
		return seed / 4294967296;
	};

	let marks = "";
	for (let i = 0; i < 650; i++) {
		const edge = i % 4;
		const x =
			edge === 0
				? random() * 14
				: edge === 1
					? 474 - random() * 14
					: random() * 474;
		const y =
			edge === 2
				? random() * 15
				: edge === 3
					? 900 - random() * 15
					: random() * 900;
		const size = 0.6 + random() * 3.8;
		marks += `<path d="M${x.toFixed(1)} ${y.toFixed(1)}l${(size * 1.5).toFixed(1)} ${(-size * 0.4).toFixed(1)} ${(-size * 0.2).toFixed(1)} ${size.toFixed(1)} ${(-size * 1.2).toFixed(1)} ${(0.3 * size).toFixed(1)}z" fill="#e8ddc4" opacity="${(0.3 + random() * 0.65).toFixed(2)}"/>`;
	}

	for (let i = 0; i < 1050; i++) {
		const x = random() * 474;
		const y = random() * 900;
		const r = 0.15 + random() * 0.75;
		marks += `<ellipse cx="${x.toFixed(1)}" cy="${y.toFixed(1)}" rx="${r.toFixed(2)}" ry="${(r * 0.55).toFixed(2)}" fill="${i % 5 ? "#f2e6cc" : "#4c4231"}" opacity="${(0.1 + random() * 0.4).toFixed(2)}"/>`;
	}

	for (let i = 0; i < 36; i++) {
		const x = random() < 0.5 ? random() * 22 : 452 + random() * 22;
		const y = random() * 900;
		marks += `<path d="M${x.toFixed(1)} ${y.toFixed(1)}l${(random() * 3 - 1.5).toFixed(1)} ${(3 + random() * 17).toFixed(1)}" stroke="#f0e3c6" stroke-width="${(0.3 + random() * 0.8).toFixed(2)}" opacity=".6"/>`;
	}

	return svgURL(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 474 900">${marks}<path d="M5 27V873Q5 894 26 895H448Q469 895 469 873V27Q469 5 448 5H26Q5 5 5 27Z" fill="none" stroke="#d9cbb0" stroke-width="2"/><path d="M11 27V875" stroke="#4d412e" stroke-width="1" opacity=".25"/></svg>`,
	);
}

export const scuffsTexture = generateScuffsTexture();
