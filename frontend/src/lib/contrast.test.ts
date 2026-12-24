import { describe, expect, it } from "vitest";
import css from "../styles.css?raw";

const [light, dark] = css.split("prefers-color-scheme: dark").map((part) => Object.fromEntries([...part.matchAll(/--([a-z-]+): (#[0-9a-f]{6});/g)].map((m) => [m[1]!, m[2]!])));

function luminance(color: string, brightness = 1) {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = Math.min(1, (parseInt(color.slice(i, i + 2), 16) / 255) * brightness);
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
}

function contrast(text: string, back: string, brightness = 1) {
  const [a, b] = [luminance(text, brightness), luminance(back, brightness)].sort((x, y) => y - x);
  return (a! + 0.05) / (b! + 0.05);
}

// Every text color with every background it is used on.
const pairs: [text: string, backs: string[]][] = [
  ["ink", ["page", "surface", "raised", "accent-soft"]],
  ["quiet", ["page", "surface", "raised", "accent-soft"]],
  ["accent", ["page", "surface", "raised", "accent-soft"]],
  ["warn", ["page", "surface", "raised", "warn-soft"]],
  ["danger", ["page", "surface", "raised", "danger-soft"]],
  ["accent-ink", ["accent", "danger"]],
];

describe.each([["light", light!], ["dark", dark!]])("%s colors", (_, colors) => {
  it("meet WCAG AA for text", () => {
    for (const [text, backs] of pairs) {
      for (const back of backs) expect(contrast(colors[text]!, colors[back]!), `${text} on ${back}`).toBeGreaterThanOrEqual(4.5);
    }
    // Buttons get 10% brighter under the mouse.
    for (const back of ["accent", "danger"]) expect(contrast(colors["accent-ink"]!, colors[back]!, 1.1), `${back} button under the mouse`).toBeGreaterThanOrEqual(4.5);
  });

  it("show the keyboard focus clearly", () => {
    for (const back of ["page", "surface", "raised", "accent-soft"]) expect(contrast(colors.accent!, colors[back]!), back).toBeGreaterThanOrEqual(3);
  });
});
