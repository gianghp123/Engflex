import type { Pagination } from "@engflex/contracts";
import { cn } from "cn";
import { ChevronLeft, ChevronRight } from "lucide-react";
import type { ReactNode } from "react";
import { SubmitButton } from "#/components/common/submit-button";
import { Button } from "#/components/ui/button";
import {
	Table,
	TableBody,
	TableCell,
	TableHead,
	TableHeader,
	TableRow,
} from "#/components/ui/table";
import { m } from "#/paraglide/messages";

export interface DataTableColumn<T> {
	id: string;
	header: ReactNode;
	cell: (row: T) => ReactNode;
	className?: string;
	/** Identity columns (email, Clerk id, note) wrap on narrow screens. */
	wrap?: boolean;
}

/**
 * Plain column-based grid for admin resource lists: rows + pagination only,
 * no sorting/filtering machinery — each admin page owns its own query state
 * and passes already-fetched rows in.
 */
export function DataTable<T>({
	columns,
	rows,
	rowKey,
	isLoading = false,
	isError = false,
	isRetrying = false,
	onRetry,
	pagination,
	onPageChange,
}: {
	columns: DataTableColumn<T>[];
	rows: T[];
	rowKey: (row: T) => string;
	isLoading?: boolean;
	isError?: boolean;
	isRetrying?: boolean;
	onRetry?: () => void;
	pagination?: Pagination;
	onPageChange?: (page: number) => void;
}) {
	const totalPages = pagination ? Math.max(pagination.totalPages, 1) : 1;

	return (
		<div className="flex flex-col gap-3">
			<div className="rounded-md border bg-card text-card-foreground">
				<Table>
					<TableHeader>
						<TableRow>
							{columns.map((column) => (
								<TableHead key={column.id} className={column.className}>
									{column.header}
								</TableHead>
							))}
						</TableRow>
					</TableHeader>
					<TableBody>
						{isLoading ? (
							<TableRow>
								<TableCell
									colSpan={columns.length}
									className="py-8 text-center text-muted-foreground"
								>
									{m["admin.table.loading"]()}
								</TableCell>
							</TableRow>
						) : isError ? (
							<TableRow>
								<TableCell
									colSpan={columns.length}
									className="py-8 text-center"
								>
									<div
										role="alert"
										className="flex flex-col items-center gap-3"
									>
										<p className="text-sm text-destructive">
											{m["admin.table.error"]()}
										</p>
										{onRetry ? (
											<SubmitButton
												type="button"
												size="sm"
												variant="outline"
												pending={isRetrying}
												onClick={onRetry}
											>
												{m["admin.table.retry"]()}
											</SubmitButton>
										) : null}
									</div>
								</TableCell>
							</TableRow>
						) : rows.length === 0 ? (
							<TableRow>
								<TableCell
									colSpan={columns.length}
									className="py-8 text-center text-muted-foreground"
								>
									{m["admin.table.empty"]()}
								</TableCell>
							</TableRow>
						) : (
							rows.map((row) => (
								<TableRow key={rowKey(row)}>
									{columns.map((column) => (
										<TableCell
											key={column.id}
											className={cn(
												column.className,
												column.wrap &&
													"max-md:whitespace-normal! max-md:break-words",
											)}
										>
											{column.cell(row)}
										</TableCell>
									))}
								</TableRow>
							))
						)}
					</TableBody>
				</Table>
			</div>
			{pagination && onPageChange ? (
				<div className="flex items-center justify-end gap-2">
					<span className="text-sm text-muted-foreground">
						{pagination.page}/{totalPages}
					</span>
					<Button
						type="button"
						variant="outline"
						size="icon-sm"
						disabled={pagination.page <= 1}
						onClick={() => onPageChange(pagination.page - 1)}
					>
						<ChevronLeft />
					</Button>
					<Button
						type="button"
						variant="outline"
						size="icon-sm"
						disabled={pagination.page >= totalPages}
						onClick={() => onPageChange(pagination.page + 1)}
					>
						<ChevronRight />
					</Button>
				</div>
			) : null}
		</div>
	);
}
