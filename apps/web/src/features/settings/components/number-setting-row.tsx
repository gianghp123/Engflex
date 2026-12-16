import { useId } from "react";
import { Input } from "#/components/ui/input";
import { SettingRow } from "./settings-section";

/**
 * One auto-saving numeric setting: commits on blur when the value is in
 * range, reverts to the server value otherwise (and when the save fails).
 * The input is keyed by the server value, so a successful save remounts it
 * with the normalized number.
 */
export function NumberSettingRow({
	label,
	hint,
	value,
	min,
	max,
	step = 1,
	/** Precision: 1 keeps integers, 100 keeps two decimals. */
	roundTo = 1,
	pending,
	onCommit,
}: {
	label: string;
	hint: string;
	value: number;
	min: number;
	max: number;
	step?: number;
	roundTo?: number;
	pending: boolean;
	onCommit: (next: number) => Promise<void>;
}) {
	const id = useId();
	return (
		<SettingRow label={label} hint={hint} labelId={id}>
			<Input
				id={id}
				type="number"
				inputMode="decimal"
				min={min}
				max={max}
				step={step}
				className="w-24"
				disabled={pending}
				key={value}
				defaultValue={value}
				onBlur={(event) => {
					const input = event.currentTarget;
					const raw = input.value.trim();
					const parsed = Number(raw);
					const next = Math.round(parsed * roundTo) / roundTo;
					const valid =
						raw !== "" && Number.isFinite(parsed) && next >= min && next <= max;
					if (!valid || next === value) {
						input.value = String(value);
						return;
					}
					void onCommit(next).catch(() => {
						input.value = String(value);
					});
				}}
			/>
		</SettingRow>
	);
}
