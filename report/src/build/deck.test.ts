import { describe, expect, it } from "vitest";
import { renderDeck, type DeckPage } from "./deck";
import { render } from "./worker";
import type { Job } from "../types";

const block = (kind: string, payload: string, ordinal = 1) => ({
  kind, payload, location: `slides.md:7: page trend, block ${ordinal} (${kind})`,
});

describe("deck fragments", () => {
  it("renders ordered blocks, chart values, bound assets and escaped captions", async () => {
    const mark = "data:image/png;base64,cG5n";
    const page: DeckPage = { id: "trend", blocks: [
      block("markdown", "<p>Before</p>"),
      block("mf-html", "<table><tr><td>Static cell</td></tr></table>", 2),
      { kind: "mf-render", location: "slides.md:12: page trend, block 3 (mf-render)", call: {
        implementation: "builtin/bar-chart-v1",
        series: [{ label: "Q1", value: 4 }, { label: "Q2", value: 6 }],
        mark, caption: "Public <caption>",
      } },
      block("markdown", "<p>After</p>", 4),
    ] };
    const job: Job = {
      protocol: "report.mind-forge/v1", workDir: "", entry: "", data: "",
      renderer: { id: "builtin/deck", version: "", entry: "", schema: true },
      view: "deck", components: [], theme: "system", stage: "", artifact: "", deck: [page],
    };
    const [fragment] = renderDeck([page]);
    expect(JSON.parse(await render(job, ""))).toEqual([fragment]);
    const html = fragment.html;
    const text = ["Before", "Static cell", ">Q1</text>", ">4</text>", ">Q2</text>", ">6</text>",
      `src="${mark}"`, "Public &lt;caption&gt;", "After"];
    const positions = text.map(value => html.indexOf(value));
    expect(positions.every((position, i) => position >= 0 && (i === 0 || positions[i - 1] < position))).toBe(true);
    const call = page.blocks[2].call!;
    const [changed] = renderDeck([{ ...page, blocks: page.blocks.map((item, i) => i === 2 ? { ...item,
      call: { ...call, series: [{ label: "Q1", value: 7 }], caption: "Changed", mark: "data:image/png;base64,bWFyaw==" } } : item) }]);
    expect(changed.html).toContain(">7</text>");
    expect(changed.html).toContain("base64,bWFyaw==");
    expect(changed.html).toContain("Changed");
    expect(changed.html).not.toContain("Public");
  });

  it("scopes CSS, SVG and ID references independently per page and mode", () => {
    const blocks = [
      block("mf-css", "@media (min-width: 1px){.tile, #label{display:grid;clip-path:url(#clip)}}"),
      block("mf-html", '<p id="label">Accessible label</p><svg aria-labelledby="label"><defs><clipPath id="clip">' +
        '<rect width="1" height="1"></rect></clipPath><path id="shape" d="M0 0"></path></defs>' +
        '<use href="#shape" style="clip-path:url(#clip)" clip-path="url(#clip)"></use></svg>', 2),
      block("mf-html", '<a href="#label">Label</a><a href="#another-page">Page</a>', 3),
    ];
    const pages = [{ id: "trend", blocks }, { id: "comparison", blocks }];
    const [first, second] = renderDeck(pages);
    const id = (value: string) => `mf_deck_5-trend-${Buffer.from(value).toString("hex")}`;
    expect(first.css).toContain(`@media (min-width:1px){:where([data-mf-page="trend"]) .tile,:where([data-mf-page="trend"]) #${id("label")}`);
    expect(first.css).toContain(`url(#${id("clip")})`);
    expect(first.html).toContain(`aria-labelledby="${id("label")}"`);
    expect(first.html).toContain(`href="#${id("shape")}"`);
    expect(first.html).toContain(`href="#${id("label")}"`);
    expect(first.html).toContain('href="#another-page"');
    expect(first.html).toContain(`style="clip-path:url(#${id("clip")})"`);
    expect(second.html).not.toContain(id("clip"));
    expect(second.css).toContain('[data-mf-page="comparison"]');
    expect(renderDeck([pages[0]])).toEqual([first]);
  });

  it.each([
    ["mf-html", "<script>alert(1)</script>", "unsupported <script>"],
    ["mf-html", '<meta http-equiv="refresh" content="0; url=https://example.invalid">', "unsupported <meta>"],
    ["mf-html", '<form action="/submit"></form>', "unsupported <form>"],
    ["mf-html", '<img src="https://example.invalid/image.png">', "unsupported resource"],
    ["mf-html", '<svg><use href="https://example.invalid/a.svg#b"></use></svg>', "unsupported resource"],
    ["mf-html", '<svg><path marker="url(https://example.invalid/a.svg)"></path></svg>', "unsupported CSS resource"],
    ["mf-html", '<p id="same"></p><p id="same"></p>', "duplicate page-local ID"],
    ["mf-html", '<p aria-labelledby="missing"></p>', "unknown page-local ID"],
    ["mf-html", '<div data-mf-page="trend"></div>', "reserved attribute"],
    ["mf-css", "@import 'https://example.invalid/style.css';", "unsupported CSS rule"],
    ["mf-css", ":root{color:red}", "outside page scope"],
    ["mf-css", ".within, + .outside{color:red}", "unsupported relative CSS selector"],
    ["mf-css", ".a{background:image('https://example.invalid/x')}", "unsupported CSS function"],
    ["mf-css", ".a{background:url(https://example.invalid/x)}", "unsupported CSS resource"],
    ["mf-css", '@supports (display:grid){@font-face{src:url("https://example.invalid/x")}}', "unsupported CSS rule"],
    ["mf-css", '.a::after{content:"</style>"}', "unsupported CSS style closing tag"],
  ])("rejects %s %s at its source location", (kind, payload, message) => {
    const render = () => renderDeck([{ id: "trend", blocks: [block(kind, payload)] }]);
    expect(render).toThrow(`slides.md:7: page trend, block 1 (${kind}):`);
    expect(render).toThrow(message);
  });
});
