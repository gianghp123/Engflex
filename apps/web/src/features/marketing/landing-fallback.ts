import type { LandingCatalog } from "@engflex/contracts";

/** The landing page's fixed catalog — the front door renders this snapshot
 *  directly and never fetches, so the advertised numbers are the curated
 *  inventory, not live database drift. Update it only when the published
 *  inventory changes. */
export const FALLBACK_CATALOG: LandingCatalog = {
	lessons: {
		total: 18,
		questions: 108,
		levels: [
			{
				cefr: "A1",
				units: [
					{
						slug: "introductions-and-personal-details",
						title: "Introductions & personal details",
					},
					{
						slug: "numbers-time-and-schedules",
						title: "Numbers, time & schedules",
					},
					{ slug: "places-and-directions", title: "Places & directions" },
				],
			},
			{
				cefr: "A2",
				units: [
					{ slug: "food-and-dining-out", title: "Food & dining out" },
					{ slug: "travel-and-hotels", title: "Travel & hotels" },
					{ slug: "shopping-and-services", title: "Shopping & services" },
				],
			},
			{
				cefr: "B1",
				units: [
					{
						slug: "appointments-and-schedules",
						title: "Appointments & schedules",
					},
					{ slug: "phone-calls-and-messages", title: "Phone calls & messages" },
					{
						slug: "office-routines-and-procedures",
						title: "Office routines & procedures",
					},
				],
			},
			{
				cefr: "B2",
				units: [
					{ slug: "meetings-and-minutes", title: "Meetings & minutes" },
					{ slug: "emails-and-reports", title: "Emails & reports" },
					{
						slug: "presentations-and-negotiation",
						title: "Presentations & negotiation",
					},
				],
			},
			{
				cefr: "C1",
				units: [
					{ slug: "leading-discussions", title: "Leading discussions" },
					{ slug: "complex-correspondence", title: "Complex correspondence" },
					{ slug: "persuasion-and-nuance", title: "Persuasion & nuance" },
				],
			},
			{
				cefr: "C2",
				units: [
					{ slug: "idioms-and-register", title: "Idioms & register" },
					{ slug: "nuanced-argumentation", title: "Nuanced argumentation" },
					{ slug: "executive-presence", title: "Executive presence" },
				],
			},
		],
	},
	scenarios: {
		total: 18,
		levels: ["A1", "A2", "B1"],
		topics: [
			{
				slug: "food-drink",
				name: "Food & Drink",
				shortName: "Food & drink",
				count: 2,
			},
			{
				slug: "shopping",
				name: "Shopping & Markets",
				shortName: "Shopping",
				count: 3,
			},
			{
				slug: "getting-around",
				name: "Getting Around Town",
				shortName: "Getting around",
				count: 2,
			},
			{
				slug: "travel",
				name: "Travel & Hotels",
				shortName: "Travel",
				count: 3,
			},
			{
				slug: "home-daily-life",
				name: "Home & Daily Life",
				shortName: "Daily life",
				count: 3,
			},
			{
				slug: "health",
				name: "Health & Pharmacy",
				shortName: "Health",
				count: 2,
			},
			{
				slug: "social-small-talk",
				name: "Social & Small Talk",
				shortName: "Small talk",
				count: 2,
			},
			{
				slug: "services-money",
				name: "Services & Money",
				shortName: "Services",
				count: 1,
			},
		],
	},
};
