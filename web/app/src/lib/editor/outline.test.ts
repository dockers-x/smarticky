import { describe, expect, it } from "vitest";
import { markdownOutline } from "./outline";

describe("Markdown source outline", () => {
  it("jumps to real headings and preserves their offsets after fenced code", () => {
    const source = "# Overview\n\n```markdown\n# Code example\n```\n\n## **Work**\n\nLast section\n------------\n";
    expect(markdownOutline(source)).toEqual([
      { text: "Overview", depth: 1, position: 0 },
      { text: "Work", depth: 2, position: source.indexOf("## **Work**") },
      { text: "Last section", depth: 2, position: source.indexOf("Last section") },
    ]);
  });

  it("uses the same offsets as a textarea with CRLF input", () => {
    expect(markdownOutline("Paragraph\r\n\r\n# Heading")).toEqual([
      { text: "Heading", depth: 1, position: "Paragraph\n\n".length },
    ]);
  });
});
