import type { AttemptStatus } from "@engflex/contracts";
import { ATTEMPT_STATUS_VALUES } from "@engflex/contracts";
import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "#/components/ui/select";
import type { RangeParam } from "#/lib/date-range";
import { RANGE_VALUES } from "#/lib/date-range";
import { m } from "#/paraglide/messages";

const STATUS_LABEL: Record<AttemptStatus, () => string> = {
	in_progress: m["exams.historyFilters.statusInProgress"],
	completed: m["exams.historyFilters.statusCompleted"],
	abandoned: m["exams.historyFilters.statusAbandoned"],
};

const RANGE_LABEL: Record<RangeParam, () => string> = {
	all: m["exams.historyFilters.rangeAll"],
	"7d": m["exams.historyFilters.range7d"],
	"30d": m["exams.historyFilters.range30d"],
	"90d": m["exams.historyFilters.range90d"],
};

export function ExamHistoryFilterBar({
	status,
	range,
	onStatusChange,
	onRangeChange,
}: {
	status: AttemptStatus | "all";
	range: RangeParam;
	onStatusChange: (value: AttemptStatus | "all") => void;
	onRangeChange: (value: RangeParam) => void;
}) {
	return (
		<div className="flex flex-wrap items-center gap-3">
			<Select
				value={status}
				onValueChange={(value) =>
					onStatusChange(value as AttemptStatus | "all")
				}
			>
				<SelectTrigger className="w-44">
					<SelectValue />
				</SelectTrigger>
				<SelectContent>
					<SelectItem value="all">
						{m["exams.historyFilters.allStatuses"]()}
					</SelectItem>
					{ATTEMPT_STATUS_VALUES.map((value) => (
						<SelectItem key={value} value={value}>
							{STATUS_LABEL[value]()}
						</SelectItem>
					))}
				</SelectContent>
			</Select>
			<Select
				value={range}
				onValueChange={(value) => onRangeChange(value as RangeParam)}
			>
				<SelectTrigger className="w-40">
					<SelectValue />
				</SelectTrigger>
				<SelectContent>
					{RANGE_VALUES.map((value) => (
						<SelectItem key={value} value={value}>
							{RANGE_LABEL[value]()}
						</SelectItem>
					))}
				</SelectContent>
			</Select>
		</div>
	);
}
