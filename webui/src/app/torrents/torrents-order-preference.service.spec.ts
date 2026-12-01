import { TestBed } from "@angular/core/testing";
import { BrowserStorageService } from "../browser-storage/browser-storage.service";
import {
  ORDER_BY_STORAGE_KEY,
  TorrentsOrderPreferenceService,
} from "./torrents-order-preference.service";
import {
  defaultOrderBy,
  inactiveFacet,
  TorrentSearchControls,
  TorrentsSearchController,
} from "./torrents-search.controller";

describe("TorrentsOrderPreferenceService", () => {
  let service: TorrentsOrderPreferenceService;
  let storage: BrowserStorageService;

  beforeEach(() => {
    TestBed.configureTestingModule({});
    service = TestBed.inject(TorrentsOrderPreferenceService);
    storage = TestBed.inject(BrowserStorageService);
    storage.remove(ORDER_BY_STORAGE_KEY);
  });

  afterEach(() => {
    storage.remove(ORDER_BY_STORAGE_KEY);
  });

  it("returns undefined and falls back to built-in defaults when nothing is stored", () => {
    expect(service.getStoredOrderBy()).toBeUndefined();
    expect(service.resolveOrderBy(false)).toEqual({
      field: "published_at",
      descending: true,
    });
    expect(service.resolveOrderBy(true)).toEqual({
      field: "relevance",
      descending: true,
    });
  });

  it("persists and restores valid sort field and direction", () => {
    service.setStoredOrderBy({ field: "seeders", descending: true });

    expect(service.getStoredOrderBy()).toEqual({
      field: "seeders",
      descending: true,
    });
    expect(service.resolveOrderBy(false)).toEqual({
      field: "seeders",
      descending: true,
    });
    expect(service.resolveOrderBy(true)).toEqual({
      field: "seeders",
      descending: true,
    });
  });

  it("falls back to published_at without a query when stored order is relevance", () => {
    service.setStoredOrderBy({ field: "relevance", descending: true });

    expect(service.resolveOrderBy(true)).toEqual({
      field: "relevance",
      descending: true,
    });
    expect(service.resolveOrderBy(false)).toEqual({
      field: "published_at",
      descending: true,
    });
  });

  it("ignores malformed or unknown stored values", () => {
    storage.set(ORDER_BY_STORAGE_KEY, "{not-json");
    expect(service.getStoredOrderBy()).toBeUndefined();

    storage.set(
      ORDER_BY_STORAGE_KEY,
      JSON.stringify({ field: "invalid_field", descending: true }),
    );
    expect(service.getStoredOrderBy()).toBeUndefined();

    storage.set(
      ORDER_BY_STORAGE_KEY,
      JSON.stringify({ field: "seeders", descending: "yes" }),
    );
    expect(service.getStoredOrderBy()).toBeUndefined();
  });

  it("persists controller sort changes and keeps preference across new search queries", () => {
    const initial: TorrentSearchControls = {
      page: 1,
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
    };

    const controller = new TorrentsSearchController(initial, {
      getPreferredOrderBy: (hasQuery) =>
        service.getStoredOrderBy()
          ? service.resolveOrderBy(hasQuery)
          : undefined,
      onOrderByChange: (orderBy) => service.setStoredOrderBy(orderBy),
    });

    let latest = initial;
    const sub = controller.controls$.subscribe((ctrl) => {
      latest = ctrl;
    });

    controller.selectOrderBy("seeders");
    expect(latest.orderBy).toEqual({ field: "seeders", descending: true });
    expect(service.getStoredOrderBy()).toEqual({
      field: "seeders",
      descending: true,
    });

    controller.toggleOrderByDirection();
    expect(latest.orderBy).toEqual({ field: "seeders", descending: false });
    expect(service.getStoredOrderBy()).toEqual({
      field: "seeders",
      descending: false,
    });

    // Searching with a new query string keeps the user's persisted sort preference.
    controller.setQueryString("ubuntu");
    expect(latest.orderBy).toEqual({ field: "seeders", descending: false });

    // Clearing the query string also retains the non-relevance preference.
    controller.setQueryString("");
    expect(latest.orderBy).toEqual({ field: "seeders", descending: false });

    sub.unsubscribe();
  });
});
