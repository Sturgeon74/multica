import type { CSSProperties } from "react";
import { paletteColor } from "@multica/core/appearance";
import type { Issue, IssueProperty } from "@multica/core/types";
import { ExternalLink } from "@multica/ui/icons";
import { CardControl } from "../../common/card-control";
import { PropertyIcon } from "../../common/property-icon";
import { openExternal } from "../../platform/open-external";
import { CustomPropertyValueDisplay } from "./pickers/custom-property-picker";

function httpUrl(value: unknown): string | null {
  if (typeof value !== "string") return null;
  try {
    const url = new URL(value);
    return (url.protocol === "https:" || url.protocol === "http:") &&
      !url.username && !url.password ? url.href : null;
  } catch {
    return null;
  }
}

export function BoardProperty({
  issue,
  property,
  source,
  interactive,
}: {
  issue: Issue;
  property: IssueProperty;
  source?: IssueProperty;
  interactive: boolean;
}) {
  const value = issue.properties?.[property.id];
  const sourceValue = source && issue.properties?.[source.id];
  const values = source?.type === "multi_url" && source.id === property.id && Array.isArray(sourceValue)
    ? [...new Set(sourceValue)]
    : [sourceValue];
  const links = values.flatMap((raw) => {
    const href = httpUrl(raw);
    if (!href) return [];
    return [{ href, label: source?.id === property.id ? String(raw) : String(value) }];
  });
  const option = property.type === "select"
    ? property.config.options?.find(({ id }) => id === value)
    : undefined;

  return (
    <div
      data-mc="board-card-property"
      data-property-id={property.id}
      data-property-type={property.type}
      data-option-id={option?.id}
      style={option ? { "--board-property-option-color": paletteColor(option.color) } as CSSProperties : undefined}
      className="inline-flex min-w-0 max-w-[min(160px,100%)] items-center gap-1 rounded-full bg-muted/60 px-1.5 py-0.5 text-micro text-muted-foreground"
    >
      {interactive && links.length > 0 ? (
        <CardControl hasOwnLink className="flex min-w-0 flex-wrap gap-1">
          {links.map(({ href, label }, i) => (
            <a
              key={i}
              data-mc="board-card-reference"
              href={href}
              title={label}
              aria-label={`${property.name}: ${label}`}
              target="_blank"
              rel="noopener noreferrer"
              draggable={false}
              className="inline-flex min-w-0 max-w-full items-center gap-1 rounded-sm hover:text-foreground hover:underline focus-visible:outline-2 focus-visible:outline-ring"
              onClick={(event) => {
                event.preventDefault();
                openExternal(href);
              }}
              onAuxClick={(event) => {
                if (event.button !== 1) return;
                event.preventDefault();
                event.stopPropagation();
                openExternal(href);
              }}
            >
              <ExternalLink aria-hidden className="size-3 shrink-0" />
              <span className="truncate">{label}</span>
            </a>
          ))}
        </CardControl>
      ) : (
        <>
          <PropertyIcon property={property} className="size-3 shrink-0 text-micro" />
          <CustomPropertyValueDisplay property={property} value={value} />
        </>
      )}
    </div>
  );
}
