import type { IssueStatus } from "@multica/core/types";
import { TruncatedTooltip } from "@multica/ui/components/common/truncated-tooltip";
import { StatusIcon } from "./status-icon";
import { useWorkspaceId } from "@multica/core/hooks";
import { useIssueStatuses } from "@multica/core/issue-statuses/hooks";
import { NumberFlow } from "@multica/ui/components/ui/number-flow";
import { useStatusLabel } from "../utils/status-label";

export function StatusHeading({
  status,
  count,
  board = false,
}: {
  status: IssueStatus;
  count: number;
  board?: boolean;
}) {
  const wsId = useWorkspaceId();
  const labelOf = useStatusLabel(wsId);
  const { categoryOf, colorOf, iconOf } = useIssueStatuses(wsId);
  const label = labelOf(status);
  const icon = <StatusIcon category={categoryOf(status)} color={colorOf(status)} icon={iconOf(status)} status={status} className="h-3 w-3 shrink-0" />;
  if (board) {
    return (
      <div className="flex min-w-0 items-center gap-2">
        <span className="inline-flex min-w-0 items-center gap-1.5 text-caption font-semibold">
          {icon}
          <TruncatedTooltip content={label}>
            <span data-mc="board-column-title" className="truncate">{label}</span>
          </TruncatedTooltip>
        </span>
        <span data-mc="board-column-count" className="shrink-0 text-caption tabular-nums text-muted-foreground">
          <NumberFlow value={count} format={{ maximumFractionDigits: 0 }} />
        </span>
      </div>
    );
  }
  return (
    <div className="flex items-center gap-2">
      <span className="inline-flex items-center gap-1.5 text-caption font-semibold">
        {icon}
        {label}
      </span>
      <NumberFlow value={count} format={{ maximumFractionDigits: 0 }} className="text-caption text-muted-foreground" />
    </div>
  );
}
