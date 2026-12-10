import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { Issue, IssueProperty } from "@multica/core/types";
import { BoardProperty } from "./board-property";

const { openExternal } = vi.hoisted(() => ({ openExternal: vi.fn() }));
vi.mock("../../platform/open-external", () => ({ openExternal }));
vi.mock("../../common/property-icon", () => ({ PropertyIcon: () => null }));
vi.mock("./pickers/custom-property-picker", () => ({
  CustomPropertyValueDisplay: ({ value }: { value: string }) => <span>{value}</span>,
}));

const text = { id: "source", name: "Source", type: "text", config: {} } as IssueProperty;
const url = { id: "url", name: "Destination", type: "url", config: {} } as IssueProperty;

describe("board references", () => {
  it("links the text label using its configured URL without invoking the card handlers", () => {
    const href = "https://example.com/issues/EXT-57";
    const issue = { properties: { source: "EXT-57", url: href } } as unknown as Issue;
    const cardClick = vi.fn();
    const cardPress = vi.fn();
    render(
      <div onClick={cardClick} onPointerDown={cardPress}>
        <BoardProperty property={text} source={url} issue={issue} interactive />
      </div>,
    );

    const link = screen.getByRole("link", { name: "Source: EXT-57" });
    expect(link).toHaveAttribute("href", href);
    expect(link).toHaveAttribute("draggable", "false");
    fireEvent.pointerDown(link);
    fireEvent.click(link);
    expect(openExternal).toHaveBeenCalledExactlyOnceWith(href);
    expect(cardClick).not.toHaveBeenCalled();
    expect(cardPress).not.toHaveBeenCalled();
  });

  it("leaves a property readable when its URL is missing or invalid", () => {
    const issue = {
      properties: { source: "EXT-57", url: "javascript:void(0)" },
    } as unknown as Issue;
    render(<BoardProperty property={text} source={url} issue={issue} interactive />);
    expect(screen.getByText("EXT-57")).toBeVisible();
    expect(screen.queryByRole("link")).toBeNull();
  });
});
