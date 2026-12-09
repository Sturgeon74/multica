"use client";

import {
  BOARD_COLUMN_DEFAULT_WIDTH,
  BOARD_COLUMN_MAX_WIDTH,
  BOARD_COLUMN_MIN_WIDTH,
  CARD_PRIORITY_REGIONS,
  CARD_PROPERTY_REGIONS,
  type CardPropertyRegion,
} from "@multica/core/issues/stores/board-display";
import { useViewStore, useViewStoreApi } from "@multica/core/issues/stores/view-store-context";
import type { IssueProperty } from "@multica/core/types";
import { Button } from "@multica/ui/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@multica/ui/components/ui/select";
import { Slider } from "@multica/ui/components/ui/slider";
import { Switch } from "@multica/ui/components/ui/switch";
import { ArrowDown, ArrowUp } from "@multica/ui/icons";
import { useT } from "../../i18n";

export function BoardDisplayControls({
  properties,
  showColumnControls,
}: {
  properties: IssueProperty[];
  showColumnControls: boolean;
}) {
  const { t } = useT("issues");
  const display = useViewStore((s) => s.boardDisplay);
  const visibleIds = useViewStore((s) => s.cardPropertyIds);
  const actions = useViewStoreApi().getState();
  const regionOf = (id: string) => display.propertyRegions[id] ?? "properties";
  const visible = visibleIds.flatMap((id) => {
    const property = properties.find((item) => item.id === id);
    return property ? [property] : [];
  });
  const regionLabel = (value: CardPropertyRegion) => t(($) => $.display.board_regions[value]);
  const regions = <T extends CardPropertyRegion>(values: readonly T[]) =>
    values.map((value) => ({ value, label: regionLabel(value) }));
  const width = display.columnWidth ?? BOARD_COLUMN_DEFAULT_WIDTH;

  return (
    <div className="space-y-3">
      {showColumnControls && (
        <div className="space-y-3">
          <div className="space-y-2">
            <div className="flex items-center justify-between gap-2 text-caption">
              <span className="font-medium text-muted-foreground">{t(($) => $.display.column_width)}</span>
              <span className="tabular-nums">{t(($) => $.display.column_width_value, { width })}</span>
            </div>
            <Slider
              aria-label={t(($) => $.display.column_width)}
              min={BOARD_COLUMN_MIN_WIDTH}
              max={BOARD_COLUMN_MAX_WIDTH}
              step={10}
              value={[width]}
              disabled={display.fitToScreen}
              onValueChange={(value) =>
                actions.updateBoardDisplay({ columnWidth: Array.isArray(value) ? value[0] : value })}
            />
            <div className="flex flex-wrap items-center gap-2">
              <Button
                type="button"
                size="sm"
                variant={display.fitToScreen ? "brand" : "outline"}
                aria-pressed={display.fitToScreen}
                onClick={() => actions.updateBoardDisplay({ fitToScreen: !display.fitToScreen })}
              >
                {t(($) => $.display.fit_to_screen)}
              </Button>
              <Button
                type="button"
                size="sm"
                variant="ghost"
                disabled={display.columnWidth === null && !display.fitToScreen}
                onClick={() => actions.updateBoardDisplay({ columnWidth: null, fitToScreen: false })}
              >
                {t(($) => $.display.reset_width)}
              </Button>
            </div>
          </div>
          <label className="flex items-center justify-between gap-3 text-caption">
            {t(($) => $.display.hide_empty_columns)}
            <Switch
              checked={display.hideEmptyColumns}
              onCheckedChange={(hideEmptyColumns) => actions.updateBoardDisplay({ hideEmptyColumns })}
            />
          </label>
        </div>
      )}
      <label className="flex items-center justify-between gap-3 text-caption">
        {t(($) => $.display.parent_agent_activity)}
        <Switch
          checked={display.parentAgentActivity}
          onCheckedChange={(parentAgentActivity) => actions.updateBoardDisplay({ parentAgentActivity })}
        />
      </label>
      <div className="flex items-center justify-between gap-3">
        <span className="text-caption">{t(($) => $.display.priority_placement)}</span>
        <BoardDisplaySelect
          label={t(($) => $.display.priority_placement)}
          items={regions(CARD_PRIORITY_REGIONS)}
          value={display.priorityRegion}
          onChange={(priorityRegion) => actions.updateBoardDisplay({ priorityRegion })}
        />
      </div>
      {visible.length > 0 && (
        <fieldset className="space-y-2">
          <legend className="mb-1 text-caption font-medium text-muted-foreground">
            {t(($) => $.display.property_placement)}
          </legend>
          {visible.map((property) => {
            const region = regionOf(property.id);
            const ids = visible.filter((item) => regionOf(item.id) === region).map((item) => item.id);
            const index = ids.indexOf(property.id);
            const sources = property.type === "text"
              ? properties.filter((item) => item.type === "url")
              : property.type === "url" || property.type === "multi_url" ? [property] : [];
            return (
              <div key={property.id} className="space-y-1.5">
                <div className="flex items-center gap-1">
                  <span title={property.name} className="min-w-0 flex-1 truncate text-caption">{property.name}</span>
                  <BoardDisplaySelect
                    label={t(($) => $.display.property_region, { property: property.name })}
                    items={regions(CARD_PROPERTY_REGIONS)}
                    value={region}
                    onChange={(next) => actions.setCardPropertyRegion(property.id, next)}
                  />
                  {region !== "hidden" && ids.length > 1 && (
                    <>
                      <Button
                        size="icon-xs"
                        variant="ghost"
                        aria-label={t(($) => $.display.move_property_up, { property: property.name })}
                        disabled={index === 0}
                        onClick={() => actions.moveCardProperty(property.id, ids[index - 1]!)}
                      >
                        <ArrowUp aria-hidden />
                      </Button>
                      <Button
                        size="icon-xs"
                        variant="ghost"
                        aria-label={t(($) => $.display.move_property_down, { property: property.name })}
                        disabled={index === ids.length - 1}
                        onClick={() => actions.moveCardProperty(property.id, ids[index + 1]!)}
                      >
                        <ArrowDown aria-hidden />
                      </Button>
                    </>
                  )}
                </div>
                {region !== "hidden" && sources.length > 0 && (
                  <div className="flex items-center justify-end gap-2">
                    <span className="text-caption text-muted-foreground">{t(($) => $.display.reference_source)}</span>
                    <BoardDisplaySelect
                      label={t(($) => $.display.property_reference_source, { property: property.name })}
                      items={[
                        { value: "", label: t(($) => $.display.reference_none) },
                        ...sources.map(({ id, name }) => ({
                          value: id,
                          label: id === property.id ? t(($) => $.display.reference_own) : name,
                        })),
                      ]}
                      value={display.referenceSources[property.id] ?? ""}
                      onChange={(id) => actions.setCardReferenceSource(property.id, id || null)}
                    />
                  </div>
                )}
              </div>
            );
          })}
        </fieldset>
      )}
    </div>
  );
}

function BoardDisplaySelect<T extends string>({
  label,
  items,
  value,
  onChange,
}: {
  label: string;
  items: { value: T; label: string }[];
  value: T;
  onChange: (value: T) => void;
}) {
  return (
    <Select items={items} value={value} onValueChange={(next) => { if (next !== null) onChange(next); }}>
      <SelectTrigger size="sm" className="w-28 min-w-0 justify-between" aria-label={label}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent align="end">
        {items.map((item) => (
          <SelectItem key={item.value} value={item.value}>{item.label}</SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
