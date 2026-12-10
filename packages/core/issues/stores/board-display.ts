import { z } from "zod";

export const BOARD_COLUMN_DEFAULT_WIDTH = 280;
export const BOARD_COLUMN_MIN_WIDTH = 200;
export const BOARD_COLUMN_MAX_WIDTH = 480;

export const CARD_PROPERTY_REGIONS = ["header", "properties", "footer", "hidden"] as const;
export const CARD_PRIORITY_REGIONS = ["header", "footer", "hidden"] as const;

const schema = z.object({
  propertyRegions: z.record(z.string(), z.enum(CARD_PROPERTY_REGIONS).optional())
    .default({}).catch({}),
  referenceSources: z.record(z.string(), z.string()).default({}).catch({}),
  priorityRegion: z.enum(CARD_PRIORITY_REGIONS).default("header").catch("header"),
  columnWidth: z.number().int().min(BOARD_COLUMN_MIN_WIDTH).max(BOARD_COLUMN_MAX_WIDTH)
    .nullable().default(null).catch(null),
  fitToScreen: z.boolean().default(false).catch(false),
  hideEmptyColumns: z.boolean().default(false).catch(false),
  parentAgentActivity: z.boolean().default(false).catch(false),
});

export type BoardDisplay = z.output<typeof schema>;
export type CardPropertyRegion = (typeof CARD_PROPERTY_REGIONS)[number];

export function parseBoardDisplay(value: unknown): BoardDisplay {
  const parsed = schema.safeParse(value);
  return parsed.success ? parsed.data : schema.parse({});
}
