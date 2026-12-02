import { fakeAsync, tick } from "@angular/core/testing";
import * as generated from "../graphql/generated";
import {
  defaultOrderBy,
  inactiveFacet,
  TorrentSearchControls,
  TorrentsSearchController,
} from "./torrents-search.controller";

const baseControls = (): TorrentSearchControls => ({
  limit: 10,
  page: 3,
  queryString: "subtitle",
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

describe("TorrentsSearchController search scope & partial match", () => {
  it("maps searchScope and partialMatch to GraphQL input and resets page", fakeAsync(() => {
    const controller = new TorrentsSearchController(baseControls());
    let latestParams: generated.TorrentContentSearchQueryVariables | undefined;
    controller.params$.subscribe((p) => {
      latestParams = p;
    });

    controller.setSearchScope("files");
    tick(150);
    expect(latestParams?.input.searchScope).toBe("files");
    expect(latestParams?.input.page).toBe(1);

    controller.setPartialMatch(true);
    tick(150);
    expect(latestParams?.input.partialMatch).toBeTrue();

    controller.setSearchScope("all");
    controller.setPartialMatch(false);
    tick(150);
    expect(latestParams?.input.searchScope).toBeUndefined();
    expect(latestParams?.input.partialMatch).toBeUndefined();
  }));
});
