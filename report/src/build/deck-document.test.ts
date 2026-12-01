import { createHash } from "node:crypto";
import { describe, expect, it } from "vitest";
import { deckResources, renderDeck } from "./deck";
import { renderDeckDocument, validateDeckDocument } from "./deck-document";

const page = { id: "trend", title: "Two < One & More", blocks: [] };

describe("deck document", () => {
  it("keeps inline print constraints on screen and preserves other inline declarations", () => {
    const constrained = { ...page, blocks: [{ kind: "mf-html", location: "slides.md:4",
      payload: '<div style="height:30px!important;overflow:hidden!important;color:red!important">Tail</div>' }] };
    const [fragment] = renderDeck([constrained]);
    expect(fragment.html).toContain('style="color:red!important" data-mf-screen-style="0"');
    expect(fragment.screenCSS).toBe('[data-mf-page="trend"] [data-mf-screen-style="0"]{height:30px!important;overflow:hidden!important}');
    expect(renderDeckDocument([constrained], "Deck")).toContain(`@layer mf-inline {@media screen {${fragment.screenCSS}}}`);
  });

  it("resolves percent-encoded subsection links to the generated ID", () => {
    const linked = { ...page, blocks: [{ kind: "mf-html", location: "slides.md:4",
      payload: '<a href="#caf%C3%A9">Jump</a><h3 id="café">Café</h3>' }] };
    const [fragment] = renderDeck([linked]);
    expect(fragment.html).toContain('href="#mf_deck_5-trend-636166c3a9"');
    expect(fragment.html).toContain('id="mf_deck_5-trend-636166c3a9"');
  });

  it("validates an exact static shell and keeps the page fragment identical", () => {
    const [trend] = renderDeck([page]);
    const single = renderDeckDocument([page], "Deck");
    const whole = renderDeckDocument([{ id: "intro", title: "Intro", blocks: [] }, page], "Deck");
    expect(single).toContain(trend.html);
    expect(whole).toContain(trend.html);
    expect(trend.html).toContain('id="trend" data-mf-page="trend"');
    expect(trend.html).toContain("Two &lt; One &amp; More");
    const script = single.match(/<script>([\s\S]*?)<\/script>/)![1];
    const hash = createHash("sha256").update(script).digest("base64");
    const css = single.match(/<style>([\s\S]*?)<\/style>/)![1];
    const expectedBody = single.split("<body>")[1].split("<script>")[0];
    expect(single).toContain(`script-src 'sha256-${hash}'`);
    expect(single).toContain('<a href="#trend">Two &lt; One &amp; More</a>');
    expect(single).toContain("break-before: page !important");
    expect(() => validateDeckDocument(single, "Deck", css, expectedBody, new Set())).not.toThrow();
    for (const changed of [
      single.replace("</head>", "<script>0</script></head>"),
      single.replace("</head>", '<meta http-equiv="Content-Security-Policy" content="default-src *"></head>'),
      single.replace(`script-src 'sha256-${hash}'`, "script-src *"),
      single.replace(script, script + "\n/* tampered */"),
      single.replaceAll(hash, createHash("sha256").update(script + " ").digest("base64")).replace(script, script + " "),
      single.replace("</body>", "<script>0</script></body>"),
      single.replace("</body>", '<img src="https://example.invalid/x"></body>'),
    ]) {
      expect(() => validateDeckDocument(changed, "Deck", css, expectedBody, new Set())).toThrow(/invalid deck (document|navigation)/);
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
