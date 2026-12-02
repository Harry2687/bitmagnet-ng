import * as generated from "../graphql/generated";
import {
  buildFeedUrl,
  controlsToSavedSearchParams,
  savedSearchToControls,
  slugifySavedSearchName,
  suggestSavedSearchName,
} from "./saved-search.utils";
import {
  defaultOrderBy,
  inactiveFacet,
  TorrentSearchControls,
} from "./torrents-search.controller";

const baseControls: TorrentSearchControls = {
  limit: 20,
  page: 1,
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
};

describe("saved-search utils", () => {
  it("slugifies arbitrary names cleanly", () => {
    expect(slugifySavedSearchName("  4K Sci-Fi Movies!! ")).toEqual(
      "4k-sci-fi-movies",
    );
    expect(slugifySavedSearchName("Ubuntu_ISOs_2026")).toEqual(
      "ubuntu-isos-2026",
    );
  });

  it("builds encoded feed URLs", () => {
    expect(buildFeedUrl("my-feed")).toContain("/feeds/my-feed");
  });

  it("round-trips controls through saved search params losslessly", () => {
    const controls: TorrentSearchControls = {
      ...baseControls,
      queryString: "dune",
      searchScope: "name",
      partialMatch: true,
      contentType: "movie",
      sizeRange: { min: 1_000_000_000, max: 5_000_000_000 },
      seedersRange: { min: 10 },
      publishedRange: { preset: "7d" },
      orderBy: { field: "seeders", descending: true },
      facets: {
        ...baseControls.facets,
        torrentTag: { active: true, filter: ["4k"] },
        videoResolution: {
          active: true,
          filter: ["V2160p", null as unknown as generated.VideoResolution],
        },
      },
    };

    const params = controlsToSavedSearchParams(controls);
    expect(params.queryString).toEqual("dune");
    expect(params.searchScope).toEqual("name");
    expect(params.partialMatch).toBeTrue();
    expect(params.contentType).toEqual("movie");
    expect(params.facets?.videoResolution).toEqual(["V2160p", "null"]);
    expect(params.publishedRange).toEqual({ preset: "7d" });

    const saved: generated.SavedSearchFieldsFragment = {
      id: "id-1",
      name: "Dune 4K",
      slug: "dune-4k",
      feedEnabled: true,
      feedLimit: 50,
      createdAt: "2026-12-02T00:00:00Z",
      updatedAt: "2026-12-02T00:00:00Z",
      queryParams: {
        queryString: params.queryString ?? null,
        searchScope: params.searchScope ?? null,
        partialMatch: params.partialMatch ?? null,
        contentType: params.contentType ?? null,
        sizeRange: params.sizeRange
          ? {
              min: params.sizeRange.min ?? null,
              max: params.sizeRange.max ?? null,
            }
          : null,
        seedersRange: params.seedersRange
          ? {
              min: params.seedersRange.min ?? null,
              max: params.seedersRange.max ?? null,
            }
          : null,
        publishedRange: params.publishedRange
          ? {
              preset: params.publishedRange.preset ?? null,
              from: params.publishedRange.from ?? null,
              to: params.publishedRange.to ?? null,
            }
          : null,
        orderBy: params.orderBy
          ? {
              field: params.orderBy.field,
              descending: !!params.orderBy.descending,
            }
          : null,
        facets: {
          genre: params.facets?.genre ?? null,
          language: params.facets?.language ?? null,
          fileType: params.facets?.fileType ?? null,
          torrentSource: params.facets?.torrentSource ?? null,
          torrentTag: params.facets?.torrentTag ?? null,
          videoResolution: params.facets?.videoResolution ?? null,
          videoSource: params.facets?.videoSource ?? null,
        },
      },
    };

    const restored = savedSearchToControls(saved, 20);
    expect(restored.queryString).toEqual("dune");
    expect(restored.searchScope).toEqual("name");
    expect(restored.partialMatch).toBeTrue();
    expect(restored.contentType).toEqual("movie");
    expect(restored.sizeRange).toEqual({
      min: 1_000_000_000,
      max: 5_000_000_000,
    });
    expect(restored.seedersRange).toEqual({ min: 10, max: undefined });
    expect(restored.publishedRange).toEqual({ preset: "7d" });
    expect(restored.orderBy).toEqual({ field: "seeders", descending: true });
    expect(restored.facets.torrentTag).toEqual({
      active: true,
      filter: ["4k"],
    });
    expect(restored.facets.videoResolution.active).toBeTrue();
    expect(restored.facets.videoResolution.filter).toEqual([
      "V2160p",
      null as unknown as generated.VideoResolution,
    ]);
  });

  it("suggests readable names from current search controls", () => {
    expect(
      suggestSavedSearchName({
        ...baseControls,
        queryString: "ubuntu",
        contentType: "software",
        facets: {
          ...baseControls.facets,
          torrentTag: { active: true, filter: ["linux"] },
        },
      }),
    ).toEqual("ubuntu - software - #linux");
  });
});
