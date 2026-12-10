// @vitest-environment node
import { createStore } from "zustand/vanilla";
import { describe, expect, it } from "vitest";
import { issueViewDefinitionFromState, issueViewSeedDefinition } from "../../issue-views/definition";
import { parseBoardDisplay } from "./board-display";
import { viewStoreSlice, type IssueViewState } from "./view-store";

describe("board display preferences", () => {
  it("preserves the native layout for saved views without board display preferences", () => {
    expect(issueViewSeedDefinition({ query: {}, display: {} }).display.boardDisplay)
      .toEqual(parseBoardDisplay({ priorityRegion: "header", hideEmptyColumns: false }));
  });

  it("round-trips placement, position order, reference mapping and sizing in saved views", () => {
    const store = createStore<IssueViewState>()(viewStoreSlice);
    const state = store.getState();
    state.toggleCardPropertyId("source");
    state.toggleCardPropertyId("release");
    state.setCardPropertyRegion("source", "header");
    state.setCardPropertyRegion("release", "header");
    state.moveCardProperty("release", "source");
    state.setCardReferenceSource("source", "url");
    state.updateBoardDisplay({ priorityRegion: "footer", columnWidth: 340, hideEmptyColumns: true });

    const view = issueViewSeedDefinition(issueViewDefinitionFromState(store.getState()));
    expect(view.display.cardPropertyIds).toEqual(["release", "source"]);
    expect(view.display.boardDisplay).toEqual({
      ...parseBoardDisplay(undefined),
      priorityRegion: "footer",
      propertyRegions: { source: "header", release: "header" },
      referenceSources: { source: "url" },
      columnWidth: 340,
      hideEmptyColumns: true,
    });
  });
});
