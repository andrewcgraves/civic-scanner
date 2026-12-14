import { render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { agency } from "@/test-support/api";

const flags = vi.hoisted(() => ({ on: [] as string[] }));

vi.mock("next/server", () => ({ connection: () => Promise.resolve() }));
vi.mock("@/lib/flags/server", () => ({
  isFlagEnabled: (flag: string) => Promise.resolve(flags.on.includes(flag)),
}));

const LA_METRO = agency({ id: "7f1c1f0e-5d1b-4c62-9d55-0d6b6c2d9a01" });
const OCTA = agency({
  id: "0b6f3c55-8f8e-4a0e-9a55-2f4c1f9d7b02",
  slug: "octa",
  name: "Orange County Transportation Authority",
  website: "https://www.octa.net",
});
const agencies = [LA_METRO, OCTA];

async function renderWithFetch(fetchImpl: typeof fetch) {
  const fetchMock = vi.fn(fetchImpl);
  vi.stubGlobal("fetch", fetchMock);
  vi.resetModules();
  const { default: HomePage } = await import("./page");
  render(await HomePage());
  return fetchMock;
}

function respondWithAgencies() {
  return renderWithFetch(() => Promise.resolve(Response.json({ agencies })));
}

function agenciesSection() {
  return screen.getByRole("region", { name: "Agencies" });
}

describe("HomePage", () => {
  beforeEach(() => {
    flags.on = [];
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("has a title and description", async () => {
    const { metadata } = await import("./page");

    expect(metadata.title).toBeUndefined();
    expect(metadata.description).toMatch(/board meetings/);
  });

  it("explains what the service does without buttons or disclaimers", async () => {
    await respondWithAgencies();

    expect(
      screen.getByRole("heading", {
        level: 1,
        name: "Follow your transportation agency's board meetings",
      }),
    ).toBeVisible();
    const features = screen.getByRole("region", {
      name: "What Civic Scanner does",
    });
    expect(
      within(features)
        .getAllByRole("heading", { level: 3 })
        .map((heading) => heading.textContent),
    ).toEqual([
      "Every meeting",
      "The agenda",
      "Plain language",
      "Revisions",
      "Transcripts",
    ]);
    expect(features).toHaveTextContent(/daily for upcoming and past/);
    expect(screen.queryByRole("link", { name: /how it works/i })).toBeNull();
    expect(
      screen.queryByRole("link", { name: "Browse agencies" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("region", { name: "Good to know" }),
    ).not.toBeInTheDocument();
  });

  it("shows every agency in the carousel, none marked coming soon", async () => {
    const fetchMock = await respondWithAgencies();

    const list = within(agenciesSection()).getByRole("list", {
      name: "Agencies",
    });
    expect(within(list).getAllByRole("listitem")).toHaveLength(2);
    expect(within(list).getByText("LA Metro")).toBeInTheDocument();
    expect(within(list).getByText("OCTA")).toBeInTheDocument();
    expect(screen.queryByText(/Coming soon/)).not.toBeInTheDocument();
    const [request] = fetchMock.mock.calls[0] ?? [];
    expect((request as Request).url).toBe("http://localhost:8080/v1/agencies");
  });

  it("links each card to its agency page when agency pages are on", async () => {
    flags.on = ["agency-pages"];
    await respondWithAgencies();

    const section = agenciesSection();
    expect(
      within(section).getByRole("link", { name: /LA Metro/ }),
    ).toHaveAttribute("href", "/agencies/la-metro");
    expect(within(section).getByRole("link", { name: /OCTA/ })).toHaveAttribute(
      "href",
      "/agencies/octa",
    );
  });

  it("links only to agency websites when agency pages are off", async () => {
    await respondWithAgencies();

    const links = within(agenciesSection()).getAllByRole("link");
    expect(links.map((link) => link.getAttribute("href"))).toEqual([
      "https://www.metro.net",
      "https://www.octa.net",
    ]);
  });

  it("shows the empty state when there are no agencies", async () => {
    await renderWithFetch(() =>
      Promise.resolve(Response.json({ agencies: [] })),
    );

    expect(screen.getByText("No agencies are covered yet.")).toBeVisible();
  });

  it("keeps the explanation and shows a notice when agencies are unavailable", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    await renderWithFetch(() => Promise.reject(new TypeError("fetch failed")));

    expect(
      screen.getByRole("region", { name: "What Civic Scanner does" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Agencies are unavailable right now. Please try again later.",
    );
  });
});
