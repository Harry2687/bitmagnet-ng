import { BehaviorSubject, debounceTime, Observable } from "rxjs";
import { TranslocoService } from "@jsverse/transloco";
import * as generated from "../graphql/generated";
import { PageEvent } from "../paginator/paginator.types";

export type FacetInput<TValue = unknown> = {
  active: boolean;
  filter?: TValue[];
};

export type ContentTypeSelection = generated.ContentType | "null" | null;

export const torrentTabNames = [
  "files",
  "tags",
  "reprocess",
  "delete",
] as const;

export type TorrentTab = (typeof torrentTabNames)[number];

export type TorrentTabSelection = TorrentTab | undefined;

export type TorrentSelection = {
  infoHash: string;
  tab: TorrentTabSelection;
};

const compareTorrentSelection = (
  a?: TorrentSelection,
  b?: TorrentSelection,
): boolean => {
  if (a && b) {
    return a.infoHash === b.infoHash && a.tab === b.tab;
  }
  return a === b;
};

export type NumericRangeFilter = {
  min?: number;
  max?: number;
};

export const publishedPresetOptions = [
  { key: "24h", days: 1 },
  { key: "7d", days: 7 },
  { key: "30d", days: 30 },
  { key: "90d", days: 90 },
  { key: "1y", days: 365 },
] as const;

export type PublishedPresetKey = (typeof publishedPresetOptions)[number]["key"];

export type PublishedRangeFilter = {
  preset?: PublishedPresetKey;
  from?: string;
  to?: string;
};

export const resolvePublishedAtRange = (
  filter?: PublishedRangeFilter,
  now: Date = new Date(),
): generated.DateTimeRangeInput | undefined => {
  if (!filter) {
    return undefined;
  }
  if (filter.preset) {
    const preset = publishedPresetOptions.find((p) => p.key === filter.preset);
    if (!preset) {
      return undefined;
    }
    return {
      from: new Date(now.getTime() - preset.days * 86_400_000).toISOString(),
    };
  }
  const from = filter.from ? `${filter.from}T00:00:00.000Z` : undefined;
  const to = filter.to ? `${filter.to}T23:59:59.999Z` : undefined;
  if (!from && !to) {
    return undefined;
  }
  return { from, to };
};

const toIntRangeInput = (
  range?: NumericRangeFilter,
): generated.IntRangeInput | undefined => {
  if (!range || (range.min === undefined && range.max === undefined)) {
    return undefined;
  }
  return {
    min: range.min,
    max: range.max,
  };
};

export const searchScopeOptions: readonly generated.TorrentContentSearchScope[] =
  ["all", "name", "files"] as const;

export type TorrentSearchControls = {
  limit: number;
  page: number;
  queryString?: string;
  searchScope?: generated.TorrentContentSearchScope;
  partialMatch?: boolean;
  contentType: ContentTypeSelection;
  orderBy: OrderBySelection;
  sizeRange?: NumericRangeFilter;
  seedersRange?: NumericRangeFilter;
  publishedRange?: PublishedRangeFilter;
  facets: {
    genre: FacetInput<string>;
    language: FacetInput<generated.Language>;
    fileType: FacetInput<generated.FileType>;
    torrentSource: FacetInput<string>;
    torrentTag: FacetInput<string>;
    videoResolution: FacetInput<generated.VideoResolution>;
    videoSource: FacetInput<generated.VideoSource>;
  };
  selectedTorrent?: TorrentSelection;
};

const controlsToQueryVariables = (
  ctrl: TorrentSearchControls,
): generated.TorrentContentSearchQueryVariables => ({
  input: {
    queryString: ctrl.queryString,
    searchScope:
      ctrl.searchScope && ctrl.searchScope !== "all"
        ? ctrl.searchScope
        : undefined,
    partialMatch: ctrl.partialMatch ? true : undefined,
    limit: ctrl.limit,
    page: ctrl.page,
    totalCount: true,
    hasNextPage: true,
    orderBy: [ctrl.orderBy],
    sizeRange: toIntRangeInput(ctrl.sizeRange),
    seedersRange: toIntRangeInput(ctrl.seedersRange),
    publishedAtRange: resolvePublishedAtRange(ctrl.publishedRange),
    facets: {
      contentType: {
        aggregate: true,
        filter: ctrl.contentType
          ? [ctrl.contentType === "null" ? null : ctrl.contentType]
          : undefined,
      },
      genre: ctrl.facets.genre.active
        ? {
            aggregate: true,
            filter: ctrl.facets.genre.filter,
          }
        : undefined,
      language: ctrl.facets.language.active
        ? {
            aggregate: ctrl.facets.language.active,
            filter: ctrl.facets.language.filter,
          }
        : undefined,
      torrentFileType: ctrl.facets.fileType.active
        ? {
            aggregate: true,
            filter: ctrl.facets.fileType.filter,
          }
        : undefined,
      torrentSource: ctrl.facets.torrentSource.active
        ? {
            aggregate: true,
            filter: ctrl.facets.torrentSource.filter,
          }
        : undefined,
      torrentTag: ctrl.facets.torrentTag.active
        ? {
            aggregate: true,
            filter: ctrl.facets.torrentTag.filter,
          }
        : undefined,
      videoResolution: ctrl.facets.videoResolution.active
        ? {
            aggregate: true,
            filter: ctrl.facets.videoResolution.filter,
          }
        : undefined,
      videoSource: ctrl.facets.videoSource.active
        ? {
            aggregate: true,
            filter: ctrl.facets.videoSource.filter,
          }
        : undefined,
    },
  },
});

export const inactiveFacet = {
  active: false,
};

export type TorrentsSearchControllerOptions = {
  getPreferredOrderBy?: (hasQuery: boolean) => OrderBySelection | undefined;
  onOrderByChange?: (orderBy: OrderBySelection) => void;
};

export class TorrentsSearchController {
  private controlsSubject: BehaviorSubject<TorrentSearchControls>;
  controls$: Observable<TorrentSearchControls>;

  private paramsSubject: BehaviorSubject<generated.TorrentContentSearchQueryVariables>;
  params$: Observable<generated.TorrentContentSearchQueryVariables>;

  private selectionSubject: BehaviorSubject<TorrentSelection | undefined>;
  selection$: Observable<TorrentSelection | undefined>;

  private options?: TorrentsSearchControllerOptions;

  constructor(
    initialControls: TorrentSearchControls,
    options?: TorrentsSearchControllerOptions,
  ) {
    this.options = options;
    this.controlsSubject = new BehaviorSubject(initialControls);
    this.controls$ = this.controlsSubject.asObservable();
    this.paramsSubject = new BehaviorSubject(
      controlsToQueryVariables(initialControls),
    );
    this.params$ = this.paramsSubject.asObservable();
    this.selectionSubject = new BehaviorSubject(
      initialControls.selectedTorrent,
    );
    this.selection$ = this.selectionSubject.asObservable();
    this.controls$.pipe(debounceTime(100)).subscribe((ctrl) => {
      const nextParams = controlsToQueryVariables(ctrl);
      if (
        JSON.stringify(this.paramsSubject.getValue()) !==
        JSON.stringify(nextParams)
      ) {
        this.paramsSubject.next(nextParams);
      }
      if (
        !compareTorrentSelection(
          this.selectionSubject.getValue(),
          ctrl.selectedTorrent,
        )
      ) {
        this.selectionSubject.next(ctrl.selectedTorrent);
      }
    });
  }

  update(fn: (c: TorrentSearchControls) => TorrentSearchControls) {
    const ctrl = this.controlsSubject.getValue();
    const next = fn(ctrl);
    if (JSON.stringify(ctrl) !== JSON.stringify(next)) {
      this.controlsSubject.next(next);
    }
  }

  selectTorrent(infoHash: string, tab?: TorrentTabSelection | null) {
    this.update((ctrl) => {
      if (tab === undefined) {
        tab = ctrl.selectedTorrent?.tab;
      } else if (tab === null) {
        tab = undefined;
      }
      return {
        ...ctrl,
        selectedTorrent: {
          infoHash,
          tab,
        },
      };
    });
  }

  selectContentType(ct: ContentTypeSelection) {
    this.update((ctrl) => ({
      ...ctrl,
      contentType: ct,
      page: 1,
      facets: {
        ...ctrl.facets,
        genre: matchesContentType(ct, genreFacet.contentTypes)
          ? ctrl.facets.genre
          : inactiveFacet,
        videoResolution: matchesContentType(
          ct,
          videoResolutionFacet.contentTypes,
        )
          ? ctrl.facets.videoResolution
          : inactiveFacet,
        videoSource: matchesContentType(ct, videoSourceFacet.contentTypes)
          ? ctrl.facets.videoSource
          : inactiveFacet,
      },
    }));
  }

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  activateFacet(def: FacetDefinition<any, any>) {
    this.update((ctrl) => ({
      ...ctrl,
      facets: def.patchInput(ctrl.facets, {
        ...def.extractInput(ctrl.facets),
        active: true,
      }),
    }));
  }

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  deactivateFacet(def: FacetDefinition<any, any>) {
    this.update((ctrl) => {
      const input = def.extractInput(ctrl.facets);
      return {
        ...ctrl,
        page: input.filter ? 1 : ctrl.page,
        facets: def.patchInput(ctrl.facets, {
          ...input,
          active: false,
          filter: undefined,
        }),
      };
    });
  }

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  activateFilter(def: FacetDefinition<any, any>, filter: string) {
    this.update((ctrl) => {
      const input = def.extractInput(ctrl.facets);
      return {
        ...ctrl,
        page: 1,
        facets: def.patchInput(ctrl.facets, {
          ...input,
          filter: Array.from(
            new Set([...((input.filter as unknown[]) ?? []), filter]),
          ).sort(),
        }),
      };
    });
  }

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  deactivateFilter(def: FacetDefinition<any, any>, filter: string) {
    this.update((ctrl) => {
      const input = def.extractInput(ctrl.facets);
      const nextFilter: string[] | undefined = input.filter?.filter(
        (value) => value !== filter,
      );
      return {
        ...ctrl,
        page: 1,
        facets: def.patchInput(ctrl.facets, {
          ...input,
          filter: nextFilter?.length ? nextFilter : undefined,
        }),
      };
    });
  }

  setQueryString(str?: string | null) {
    str = str || undefined;
    this.update((ctrl) => {
      let orderBy = ctrl.orderBy;
      const preferred = this.options?.getPreferredOrderBy?.(!!str);
      if (str) {
        if (str !== ctrl.queryString) {
          orderBy = preferred ?? defaultQueryOrderBy;
        }
      } else if (orderBy.field === "relevance") {
        orderBy =
          preferred && preferred.field !== "relevance"
            ? preferred
            : defaultOrderBy;
      }
      return {
        ...ctrl,
        queryString: str,
        orderBy,
        page: str === ctrl.queryString ? ctrl.page : 1,
      };
    });
  }

  setSearchScope(scope: generated.TorrentContentSearchScope) {
    const normalized = scope === "all" ? undefined : scope;
    this.update((ctrl) => ({
      ...ctrl,
      searchScope: normalized,
      page: 1,
    }));
  }

  setPartialMatch(partialMatch: boolean) {
    this.update((ctrl) => ({
      ...ctrl,
      partialMatch: partialMatch ? true : undefined,
      page: 1,
    }));
  }

  selectOrderBy(field: generated.TorrentContentOrderByField) {
    const orderBy = {
      field,
      descending:
        orderByOptions.find((option) => option.field === field)?.descending ??
        false,
    };
    let nextOrderBy = orderBy;
    this.update((ctrl) => {
      nextOrderBy =
        orderBy.field !== "relevance" || ctrl.queryString
          ? orderBy
          : defaultOrderBy;
      return {
        ...ctrl,
        orderBy: nextOrderBy,
        page: 1,
      };
    });
    this.options?.onOrderByChange?.(nextOrderBy);
  }

  toggleOrderByDirection() {
    let nextOrderBy: OrderBySelection | undefined;
    this.update((ctrl) => {
      nextOrderBy = {
        ...ctrl.orderBy,
        descending: !ctrl.orderBy.descending,
      };
      return {
        ...ctrl,
        orderBy: nextOrderBy,
        page: 1,
      };
    });
    if (nextOrderBy) {
      this.options?.onOrderByChange?.(nextOrderBy);
    }
  }

  handlePageEvent(event: PageEvent) {
    this.update((ctrl) => ({
      ...ctrl,
      limit: event.pageSize,
      page: event.page,
    }));
  }

  setSizeRange(range?: NumericRangeFilter) {
    const normalized =
      range && (range.min !== undefined || range.max !== undefined)
        ? { min: range.min, max: range.max }
        : undefined;
    this.update((ctrl) => ({
      ...ctrl,
      sizeRange: normalized,
      page: 1,
    }));
  }

  setSeedersRange(range?: NumericRangeFilter) {
    const normalized =
      range && (range.min !== undefined || range.max !== undefined)
        ? { min: range.min, max: range.max }
        : undefined;
    this.update((ctrl) => ({
      ...ctrl,
      seedersRange: normalized,
      page: 1,
    }));
  }

  setPublishedRange(range?: PublishedRangeFilter) {
    const normalized =
      range && (range.preset || range.from || range.to)
        ? range.preset
          ? { preset: range.preset }
          : { from: range.from || undefined, to: range.to || undefined }
        : undefined;
    this.update((ctrl) => ({
      ...ctrl,
      publishedRange: normalized,
      page: 1,
    }));
  }
}

export type FacetDefinition<T, _allowNull extends boolean = boolean> = {
  key: string;
  icon: string;
  contentTypes?: generated.ContentType[];
  allowNull: _allowNull;
  extractInput: (facets: TorrentSearchControls["facets"]) => FacetInput<T>;
  patchInput: (
    facets: TorrentSearchControls["facets"],
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    input: FacetInput<any>,
  ) => TorrentSearchControls["facets"];
  extractAggregations: (
    aggs: generated.TorrentContentSearchResult["aggregations"],
  ) => Array<Agg<T, _allowNull>>;
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  resolveLabel: (agg: Agg<any, any>, t: TranslocoService) => string;
};

export const torrentSourceFacet: FacetDefinition<string, false> = {
  key: "torrent_source",
  icon: "mediation",
  allowNull: false,
  extractInput: (f) => f.torrentSource,
  patchInput: (f, i) => ({
    ...f,
    torrentSource: i,
  }),
  extractAggregations: (aggs) => aggs.torrentSource ?? [],
  resolveLabel: (agg) => agg.label,
};

export const torrentTagFacet: FacetDefinition<string, false> = {
  key: "torrent_tag",
  icon: "sell",
  allowNull: false,
  extractInput: (f) => f.torrentTag,
  patchInput: (f, i) => ({
    ...f,
    torrentTag: i,
  }),
  extractAggregations: (aggs) => aggs.torrentTag ?? [],
  resolveLabel: (agg) => agg.value as string,
};

export const fileTypeFacet: FacetDefinition<generated.FileType, false> = {
  key: "file_type",
  icon: "file_present",
  allowNull: false,
  extractInput: (f) => f.fileType,
  patchInput: (f, i) => ({
    ...f,
    fileType: i,
  }),
  extractAggregations: (aggs) => aggs.torrentFileType ?? [],
  resolveLabel: (agg, t) => t.translate(`file_types.${agg.value}`),
};

export const languageFacet: FacetDefinition<generated.Language, false> = {
  key: "language",
  icon: "translate",
  allowNull: false,
  extractInput: (f) => f.language,
  patchInput: (f, i) => ({
    ...f,
    language: i,
  }),
  extractAggregations: (aggs) => aggs.language ?? [],
  resolveLabel: (agg, t) => t.translate(`languages.${agg.value}`),
};

export const genreFacet: FacetDefinition<string, false> = {
  key: "genre",
  icon: "theater_comedy",
  allowNull: false,
  contentTypes: ["movie", "tv_show"],
  extractInput: (f) => f.genre,
  patchInput: (f, i) => ({
    ...f,
    genre: i,
  }),
  extractAggregations: (aggs) => aggs.genre ?? [],
  resolveLabel: (agg) => agg.label,
};

export const videoResolutionFacet: FacetDefinition<
  generated.VideoResolution,
  true
> = {
  key: "video_resolution",
  icon: "aspect_ratio",
  allowNull: true,
  contentTypes: ["movie", "tv_show", "xxx"],
  extractInput: (f) => f.videoResolution,
  patchInput: (f, i) => ({
    ...f,
    videoResolution: i,
  }),
  extractAggregations: (aggs) =>
    (aggs.videoResolution ?? []).map((agg) => ({
      ...agg,
      value: agg.value ?? null,
    })),
  resolveLabel: (agg) => (agg.value as string | undefined)?.slice(1) ?? "?",
};

export const videoSourceFacet: FacetDefinition<generated.VideoSource, true> = {
  key: "video_source",
  icon: "album",
  allowNull: true,
  contentTypes: ["movie", "tv_show", "xxx"],
  extractInput: (f) => f.videoSource,
  patchInput: (f, i) => ({
    ...f,
    videoSource: i,
  }),
  extractAggregations: (aggs) =>
    (aggs.videoSource ?? []).map((agg) => ({
      ...agg,
      value: (agg.value as generated.VideoSource | undefined) ?? null,
    })),
  resolveLabel: (agg) => (agg.value as string | undefined) ?? "?",
};

export const facets = [
  torrentSourceFacet,
  torrentTagFacet,
  fileTypeFacet,
  languageFacet,
  genreFacet,
  videoResolutionFacet,
  videoSourceFacet,
];

export type FacetValue<T = unknown, _allowNull extends boolean = true> =
  | T
  | (_allowNull extends true ? null : T);

export type Agg<T, _allowNull extends boolean> = {
  value: FacetValue<T, _allowNull>;
  label: string;
  count: number;
  isEstimate: boolean;
};

export type FacetInfo<
  T = unknown,
  _allowNull extends boolean = true,
> = FacetDefinition<_allowNull> & {
  relevant: boolean;
  active: boolean;
  filter?: Array<FacetValue<T, _allowNull>>;
  aggregations: Array<Agg<T, _allowNull>>;
};

export const orderByOptions: OrderBySelection[] = [
  {
    field: "relevance",
    descending: true,
  },
  {
    field: "published_at",
    descending: true,
  },
  {
    field: "updated_at",
    descending: true,
  },
  {
    field: "size",
    descending: true,
  },
  {
    field: "files_count",
    descending: true,
  },
  {
    field: "seeders",
    descending: true,
  },
  {
    field: "leechers",
    descending: true,
  },
  {
    field: "name",
    descending: false,
  },
];

export const defaultOrderBy = {
  field: "published_at" as const,
  descending: true,
};

export const defaultQueryOrderBy = {
  field: "relevance" as const,
  descending: true,
};

export type OrderBySelection = {
  field: generated.TorrentContentOrderByField;
  descending: boolean;
};

const matchesContentType = (
  selection: ContentTypeSelection,
  cts?: generated.ContentType[],
) => !cts || (selection && cts.includes(selection as generated.ContentType));

export const isDefaultOrdering = (ctrl: TorrentSearchControls): boolean => {
  if (!ctrl.orderBy.descending) {
    return false;
  }
  return (
    ctrl.orderBy.field === (ctrl.queryString ? "relevance" : "published_at")
  );
};
