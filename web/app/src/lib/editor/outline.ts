import { marked } from "marked";
import { collectTocEntries } from "../markdown/toc";

export interface OutlineHeading {
  depth: number;
  text: string;
  position: number;
}

export function markdownOutline(source: string): OutlineHeading[] {
  const headings: OutlineHeading[] = [];
  const normalized = source.replace(/\r\n?/g, "\n");
  let position = 0;
  for (const token of marked.lexer(normalized)) {
    if (token.type === "heading") {
      const [heading] = collectTocEntries([token]);
      if (heading) headings.push({ depth: heading.depth, text: heading.text, position });
    }
    position += token.raw.length;
  }
  return headings;
}

export function jumpToSourceHeading(field: HTMLTextAreaElement, position: number): void {
  field.focus({ preventScroll: true });
  field.setSelectionRange(position, position);

  const surface = field.closest<HTMLElement>(".editor-surface");
  if (!surface) return;
  const mirror = document.createElement("div");
  mirror.className = field.className;
  mirror.setAttribute("aria-hidden", "true");
  Object.assign(mirror.style, {
    position: "fixed", visibility: "hidden", top: "0", left: "0", width: `${field.clientWidth}px`,
  });
  const marker = document.createElement("span");
  marker.textContent = "\u200B";
  mirror.append(field.value.slice(0, position), marker);
  surface.append(mirror);
  const headingTop = field.getBoundingClientRect().top + marker.offsetTop;
  mirror.remove();
  surface.scrollBy({ top: headingTop - surface.getBoundingClientRect().top - 36, behavior: "instant" });
}
