import {
  defaultOrderBy,
  inactiveFacet,
  resolvePublishedAtRange,
  TorrentSearchControls,
  TorrentsSearchController,
} from "./torrents-search.controller";

describe("Torrent numeric range filters", () => {
  const baseControls = (): TorrentSearchControls => ({
    page: 3,
    limit: 20,
    contentType: null,
    orderBy: defaultOrderBy,
    facets: {
      genre: inactiveFacet,
      language: inactiveFacet,
      fileType: inactiveFacet,
      torrentSource: inactiveFacet,
      torrentTag: inactiveFacet,
      videoResolution: inactiveFacet,
      videoSource: inactiveFacet,
    },
  });

  it("resolves published presets and custom date ranges to ISO DateTime bounds", () => {
    const fixedNow = new Date("2026-06-15T12:00:00.000Z");

    expect(resolvePublishedAtRange(undefined, fixedNow)).toBeUndefined();
    expect(resolvePublishedAtRange({}, fixedNow)).toBeUndefined();

    expect(resolvePublishedAtRange({ preset: "24h" }, fixedNow)).toEqual({
      from: "2026-06-14T12:00:00.000Z",
    });

    expect(resolvePublishedAtRange({ preset: "7d" }, fixedNow)).toEqual({
      from: "2026-06-08T12:00:00.000Z",
    });

    expect(
      resolvePublishedAtRange(
        { from: "2026-01-01", to: "2026-02-01" },
        fixedNow,
      ),
    ).toEqual({
      from: "2026-01-01T00:00:00.000Z",
      to: "2026-02-01T23:59:59.999Z",
    });
  });

  it("updates size, seeders, and published range filters and resets page to 1", () => {
    const controller = new TorrentsSearchController(baseControls());
    let latest = baseControls();
    const sub = controller.controls$.subscribe((ctrl) => {
      latest = ctrl;
    });

    controller.setSizeRange({ min: 1024, max: 4096 });
    expect(latest.page).toBe(1);
    expect(latest.sizeRange).toEqual({ min: 1024, max: 4096 });

    controller.setSeedersRange({ min: 5 });
    expect(latest.seedersRange).toEqual({ min: 5, max: undefined });

    controller.setPublishedRange({ preset: "30d" });
    expect(latest.publishedRange).toEqual({ preset: "30d" });

    controller.setSizeRange({});
    expect(latest.sizeRange).toBeUndefined();

    controller.setSeedersRange(undefined);
    expect(latest.seedersRange).toBeUndefined();

    controller.setPublishedRange({});
    expect(latest.publishedRange).toBeUndefined();

    sub.unsubscribe();
  });
});
