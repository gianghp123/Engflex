import { APP_ROUTES } from "#/app/app-route";
import { MoMascot } from "#/components/common/mo-mascot";
import {
	CONTACT_EMAIL,
	MarketingFooter,
} from "#/features/marketing/marketing-footer";
import { m } from "#/paraglide/messages";

/**
 * The Contact page: a short hero plus one card with the (placeholder) support
 * address. Styling reuses the landing's band idioms (`l-band`, `l-wrap`,
 * `l-eyebrow`, `l-lede`) like About does — no new classes needed.
 */
export function ContactPageMarkup() {
	return (
		<>
			<div className="l-band l-white">
				<div className="l-wrap">
					<div className="l-hero-split">
						<div>
							<h1>{m["contact.hero.title"]()}</h1>
							<p
								className="l-lede"
								style={{ margin: "14px 0 28px", maxWidth: "46ch" }}
							>
								{m["contact.hero.body"]()}
							</p>
							<div
								style={{
									display: "flex",
									alignItems: "center",
									gap: "18px",
									flexWrap: "wrap",
								}}
							>
								<a className="l-btn" href={`mailto:${CONTACT_EMAIL}`}>
									{CONTACT_EMAIL}
								</a>
							</div>
						</div>
						<div className="l-hero-mo">
							<MoMascot variant="wave" size={240} />
						</div>
					</div>
				</div>
			</div>

			<div className="l-band">
				<div className="l-wrap">
					<div className="l-eyebrow">{m["contact.card.eyebrow"]()}</div>
					<h2>{m["contact.card.title"]()}</h2>
					<p
						className="l-lede"
						style={{ margin: "10px 0 0", maxWidth: "64ch" }}
					>
						{m["contact.card.body"]()}
					</p>
				</div>
			</div>

			<MarketingFooter>
				<h1>{m["contact.closing.title"]()}</h1>
				<p className="l-lede">{m["contact.closing.body"]()}</p>
				<div
					style={{
						display: "flex",
						alignItems: "center",
						justifyContent: "center",
						gap: "18px",
						flexWrap: "wrap",
					}}
				>
					<a className="l-btn l-light" href={APP_ROUTES.AUTH.SIGN_UP}>
						{m["contact.closing.cta"]()}
					</a>
				</div>
			</MarketingFooter>
		</>
	);
}
