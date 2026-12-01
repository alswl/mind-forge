import { describe, expect, it } from "vitest";
import { deckResources, renderDeck } from "./deck";
import { renderDeckDocument, validateDeckDocument } from "./deck-document";

const page = { id: "trend", title: "Two < One & More", blocks: [] };

describe("deck document", () => {
  it("validates an exact static shell and keeps the page fragment identical", () => {
    const [trend] = renderDeck([page]);
    const single = renderDeckDocument([page], "Deck");
    const whole = renderDeckDocument([{ id: "intro", title: "Intro", blocks: [] }, page], "Deck");
    expect(single).toContain(trend.html);
    expect(whole).toContain(trend.html);
    expect(trend.html).toContain('id="trend" data-mf-page="trend"');
    expect(trend.html).toContain("Two &lt; One &amp; More");
    expect(single).toContain("script-src 'none'");
    for (const changed of [
      single.replace("</head>", "<script>0</script></head>"),
      single.replace("</head>", '<meta http-equiv="Content-Security-Policy" content="default-src *"></head>'),
      single.replace("script-src 'none'", "script-src *"),
      single.replace("</body>", "<script>0</script></body>"),
      single.replace("</body>", '<img src="https://example.invalid/x"></body>'),
    ]) {
      expect(() => validateDeckDocument(changed, "Deck", "", trend.html, new Set())).toThrow("invalid deck document");
    }
  });

  it("collects only supported passive resource slots and binds them before validation", () => {
    const refs = { ...page, blocks: [
      { kind: "mf-html", location: "slides.md:4", payload: '<img src="../mark.png"><svg><image href="figure.svg"></image></svg>' },
      { kind: "mf-css", location: "slides.md:8", payload: ".cover{background-image:url(poster.png)}" },
      { kind: "markdown", location: "slides.md:12", payload: '<a href="https://example.invalid">Link</a>' },
    ] };
    expect(deckResources([refs])).toEqual([[["../mark.png", "figure.svg"], ["poster.png"], []]]);
    expect(() => renderDeck([refs])).toThrow("slides.md:4: unresolved local resource");
    const bitmap = "data:image/png;base64,cG5n";
    const svg = "data:image/svg+xml;base64,c3Zn";
    const assets: Record<string, string>[] = [
      { "../mark.png": bitmap, "figure.svg": svg }, { "poster.png": bitmap }, {},
    ];
    const embedded = { ...refs, blocks: refs.blocks.map((block, i) => ({ ...block, assets: assets[i] })) };
    const result = renderDeckDocument([embedded], "Deck");
    expect(result).toContain(`src="${bitmap}"`);
    expect(result).toContain(`href="${svg}"`);
    expect(result).toContain(`url(${bitmap})`);
    expect(() => renderDeck([{ ...page, blocks: [
      { kind: "mf-html", location: "slides.md:4", payload: `<img src="${svg}">` },
    ] }])).toThrow("unsupported resource");
  });
});
