"use client";

import * as React from "react";
import {
  createColumnHelper,
  createSortedRowModel,
  rowSortingFeature,
  sortFn_alphanumeric,
  sortFn_text,
  tableFeatures,
  useTable,
  type ColumnDef,
  type RowData,
} from "@tanstack/react-table";
import { ArrowDown, ArrowUp, ArrowUpDown } from "lucide-react";
import { cn } from "@/lib/cn";

export const tableFeaturesSorted = tableFeatures({
  rowSortingFeature,
  sortedRowModel: createSortedRowModel(),
  sortFns: { alphanumeric: sortFn_alphanumeric, text: sortFn_text },
});

export type PxFeatures = typeof tableFeaturesSorted;
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type PxColumn<T extends RowData> = ColumnDef<PxFeatures, T, any>;

export function columnHelper<T extends RowData>() {
  return createColumnHelper<PxFeatures, T>();
}

/** Sortable data table built on TanStack Table v9. Keep `columns` and `data` stable (module scope or useMemo). */
export function DataTable<T extends RowData>({
  data,
  columns,
  className,
  maxHeight,
  empty = "No rows.",
  getRowId,
  onRowClick,
  dense,
}: {
  data: T[];
  columns: PxColumn<T>[];
  className?: string;
  maxHeight?: number;
  empty?: React.ReactNode;
  getRowId?: (row: T, index: number) => string;
  onRowClick?: (row: T) => void;
  dense?: boolean;
}) {
  const table = useTable({
    features: tableFeaturesSorted,
    columns,
    data,
    getRowId: getRowId ? (row: T, index: number) => getRowId(row, index) : undefined,
  });

  return (
    <div className={cn("w-full overflow-auto rounded-md border border-line", className)} style={maxHeight ? { maxHeight } : undefined}>
      <table className="w-full border-collapse text-sm">
        <thead className="sticky top-0 z-10 bg-panel-2">
          {table.getHeaderGroups().map((group) => (
            <tr key={group.id} className="border-b border-line">
              {group.headers.map((header) => {
                const sorted = header.column.getIsSorted();
                const canSort = header.column.getCanSort();
                return (
                  <th
                    key={header.id}
                    scope="col"
                    aria-sort={sorted === "asc" ? "ascending" : sorted === "desc" ? "descending" : undefined}
                    className="whitespace-nowrap px-3 py-2 text-left text-[11px] font-medium text-fg-muted"
                  >
                    {header.isPlaceholder ? null : canSort ? (
                      <button
                        type="button"
                        onClick={header.column.getToggleSortingHandler()}
                        className="inline-flex items-center gap-1 hover:text-fg"
                      >
                        <table.FlexRender header={header} />
                        {sorted === "asc" ? (
                          <ArrowUp className="size-3" aria-hidden />
                        ) : sorted === "desc" ? (
                          <ArrowDown className="size-3" aria-hidden />
                        ) : (
                          <ArrowUpDown className="size-3 opacity-40" aria-hidden />
                        )}
                      </button>
                    ) : (
                      <table.FlexRender header={header} />
                    )}
                  </th>
                );
              })}
            </tr>
          ))}
        </thead>
        <tbody>
          {table.getRowModel().rows.length === 0 ? (
            <tr>
              <td colSpan={columns.length} className="px-3 py-6 text-center text-xs text-fg-muted">
                {empty}
              </td>
            </tr>
          ) : (
            table.getRowModel().rows.map((row) => (
              <tr
                key={row.id}
                onClick={onRowClick ? () => onRowClick(row.original) : undefined}
                className={cn("border-b border-line last:border-0", onRowClick && "cursor-pointer hover:bg-panel-2")}
              >
                {row.getAllCells().map((cell) => (
                  <td key={cell.id} className={cn("px-3 align-top text-fg", dense ? "py-1 text-xs" : "py-2")}>
                    <table.FlexRender cell={cell} />
                  </td>
                ))}
              </tr>
            ))
          )}
        </tbody>
      </table>
    </div>
  );
}
