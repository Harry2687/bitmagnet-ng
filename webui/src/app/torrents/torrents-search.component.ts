import {
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  inject,
  OnDestroy,
  OnInit,
} from "@angular/core";
import { ActivatedRoute, Params, Router } from "@angular/router";
import {
  BehaviorSubject,
  catchError,
  combineLatestWith,
  distinctUntilChanged,
  EMPTY,
  Observable,
  Subscription,
} from "rxjs";
import { map } from "rxjs/operators";
import { TranslocoService } from "@jsverse/transloco";
import { FormControl } from "@angular/forms";
import { Clipboard } from "@angular/cdk/clipboard";
import { SelectionModel } from "@angular/cdk/collections";
import { MatDialog } from "@angular/material/dialog";
import { Apollo } from "apollo-angular";
import { AuthService } from "../auth/auth.service";
import { ErrorsService } from "../errors/errors.service";
import { GraphQLModule } from "../graphql/graphql.module";
import { GraphQLService } from "../graphql/graphql.service";
import { PaginatorComponent } from "../paginator/paginator.component";
import { BreakpointsService } from "../layout/breakpoints.service";
import * as generated from "../graphql/generated";
import { intParam, stringListParam, stringParam } from "../util/query-string";
import { AppModule } from "../app.module";
import { DocumentTitleComponent } from "../layout/document-title.component";
import { IntEstimatePipe } from "../pipes/int-estimate.pipe";
import { TorrentsBulkActionsComponent } from "./torrents-bulk-actions.component";
import {
  SavedSearchDialogComponent,
  SavedSearchDialogData,
} from "./saved-search-dialog.component";
import { buildFeedUrl, savedSearchToControls } from "./saved-search.utils";
import { contentTypeList, contentTypeMap } from "./content-types";
import {
  allColumns,
  Column,
  compactColumns,
  TorrentsTableComponent,
} from "./torrents-table.component";
import {
  emptyResult,
  TorrentsSearchDatasource,
} from "./torrents-search.datasource";
import { TorrentsOrderPreferenceService } from "./torrents-order-preference.service";
import {
  ContentTypeSelection,
  defaultOrderBy,
  FacetInfo,
  facets,
  inactiveFacet,
  isDefaultOrdering,
  NumericRangeFilter,
  orderByOptions,
  OrderBySelection,
  PublishedPresetKey,
  publishedPresetOptions,
  PublishedRangeFilter,
  searchScopeOptions,
  TorrentSearchControls,
  TorrentSelection,
  TorrentsSearchController,
  TorrentTab,
  torrentTabNames,
  TorrentTabSelection,
} from "./torrents-search.controller";

const BYTES_PER_MB = 1024 * 1024;
const BYTES_PER_GB = 1024 * BYTES_PER_MB;
const BYTES_PER_TB = 1024 * BYTES_PER_GB;

type SizeUnit = "MB" | "GB" | "TB";

const sizeUnitMultiplier: Record<SizeUnit, number> = {
  MB: BYTES_PER_MB,
  GB: BYTES_PER_GB,
  TB: BYTES_PER_TB,
};

type SizePreset = {
  key: string;
  min?: number;
  max?: number;
};

const sizePresets: SizePreset[] = [
  { key: "under_1gb", max: BYTES_PER_GB },
  { key: "1_to_5gb", min: BYTES_PER_GB, max: 5 * BYTES_PER_GB },
  { key: "5_to_20gb", min: 5 * BYTES_PER_GB, max: 20 * BYTES_PER_GB },
  { key: "over_20gb", min: 20 * BYTES_PER_GB },
];

const seederPresets = [1, 5, 20, 100] as const;

@Component({
  selector: "app-torrents-search",
  templateUrl: "./torrents-search.component.html",
  styleUrl: "./torrents-search.component.scss",
  standalone: true,
  imports: [
    AppModule,
    DocumentTitleComponent,
    GraphQLModule,
    PaginatorComponent,
    TorrentsBulkActionsComponent,
    TorrentsTableComponent,
    IntEstimatePipe,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TorrentsSearchComponent implements OnInit, OnDestroy {
  private route = inject(ActivatedRoute);
  private router = inject(Router);
  private apollo = inject(Apollo);
  private graphql = inject(GraphQLService);
  private dialog = inject(MatDialog);
  private clipboard = inject(Clipboard);
  private cdr = inject(ChangeDetectorRef);
  private errorsService = inject(ErrorsService);
  private transloco = inject(TranslocoService);
  private orderPreference = inject(TorrentsOrderPreferenceService);
  auth = inject(AuthService);
  breakpoints = inject(BreakpointsService);

  savedSearches: generated.SavedSearchFieldsFragment[] = [];
  activeSavedSearchId?: string;
  copiedFeedId?: string;

  dataSource: TorrentsSearchDatasource;

  controller: TorrentsSearchController;

  controls: TorrentSearchControls = {
    ...initControls,
    orderBy: this.orderPreference.resolveOrderBy(false),
  };

  contentTypes = contentTypeList;
  orderByOptions = orderByOptions;
  searchScopeOptions = searchScopeOptions;
  sizeUnits: SizeUnit[] = ["MB", "GB", "TB"];
  sizePresets = sizePresets;
  seederPresets = seederPresets;
  publishedPresetOptions = publishedPresetOptions;

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  facets$: Observable<FacetInfo<any, any>[]>;

  allColumns = allColumns;
  compactColumns = compactColumns;

  get displayedColumns(): Column[] {
    const base = this.breakpoints.sizeAtLeast("Medium")
      ? this.allColumns
      : this.compactColumns;
    return this.auth.isAdmin
      ? [...base]
      : base.filter((col) => col !== "select");
  }

  queryString = new FormControl("");
  sizeMinControl = new FormControl<string>("");
  sizeMaxControl = new FormControl<string>("");
  sizeUnitControl = new FormControl<SizeUnit>("GB", { nonNullable: true });
  seedersMinControl = new FormControl<string>("");
  seedersMaxControl = new FormControl<string>("");
  publishedFromControl = new FormControl<string>("");
  publishedToControl = new FormControl<string>("");

  result = emptyResult;

  multiSelection = new SelectionModel<string>(true, []);

  private selectedItemsSubject = new BehaviorSubject<
    generated.TorrentContent[]
  >([]);
  selectedItems$ = this.selectedItemsSubject.asObservable();
  bulkSearchInput$: Observable<generated.TorrentContentSearchQueryInput>;

  private subscriptions = Array<Subscription>();

  constructor() {
    this.controller = new TorrentsSearchController(this.controls, {
      getPreferredOrderBy: (hasQuery) =>
        this.orderPreference.getStoredOrderBy()
          ? this.orderPreference.resolveOrderBy(hasQuery)
          : undefined,
      onOrderByChange: (orderBy) =>
        this.orderPreference.setStoredOrderBy(orderBy),
    });
    this.dataSource = new TorrentsSearchDatasource(
      this.apollo,
      this.errorsService,
      this.controller.params$,
    );
    this.bulkSearchInput$ = this.controller.params$.pipe(
      map(({ input }) => toBulkSearchInput(input)),
      distinctUntilChanged((a, b) => JSON.stringify(a) === JSON.stringify(b)),
    );
    this.subscriptions.push(
      this.controller.controls$.subscribe((ctrl) => {
        this.controls = ctrl;
      }),
    );
    this.facets$ = this.controller.controls$.pipe(
      combineLatestWith(this.dataSource.result$),
      map(([controls, result]) =>
        facets.map((f) => ({
          ...f,
          ...f.extractInput(controls.facets),
          relevant:
            !f.contentTypes ||
            !!(
              controls.contentType &&
              controls.contentType !== "null" &&
              f.contentTypes.includes(controls.contentType)
            ),
          aggregations: f
            .extractAggregations(result.aggregations)
            .map((agg) => ({
              ...agg,
              label: f.resolveLabel(agg, this.transloco),
            })),
        })),
      ),
    );
    this.subscriptions.push(
      this.dataSource.result$.subscribe((result) => {
        this.result = result;
        const infoHashes = new Set(
          result.items.map(({ infoHash }) => infoHash),
        );
        this.multiSelection.deselect(
          ...this.multiSelection.selected.filter(
            (infoHash) => !infoHashes.has(infoHash),
          ),
        );
      }),
    );
  }

  ngOnInit(): void {
    this.loadSavedSearches();
    this.subscriptions.push(
      this.route.queryParams.subscribe((params) => {
        this.queryString.setValue(stringParam(params, "query") ?? null);
        const nextControls = paramsToControls(params, this.orderPreference);
        this.syncRangeControls(nextControls);
        this.controller.update(() => nextControls);
      }),
      this.controller.controls$.subscribe((ctrl) => {
        void this.router.navigate([], {
          relativeTo: this.route,
          queryParams: controlsToParams(ctrl),
          queryParamsHandling: "replace",
        });
      }),
      this.multiSelection.changed.subscribe((selection) => {
        const infoHashes = new Set(selection.source.selected);
        this.selectedItemsSubject.next(
          this.result.items.filter((i) => infoHashes.has(i.infoHash)),
        );
      }),
    );
  }

  ngOnDestroy() {
    this.subscriptions.forEach((subscription) => subscription.unsubscribe());
    this.subscriptions = new Array<Subscription>();
  }

  applySizeRange() {
    const mult = sizeUnitMultiplier[this.sizeUnitControl.value];
    const min = parseNonNegativeFloat(this.sizeMinControl.value);
    const max = parseNonNegativeFloat(this.sizeMaxControl.value);
    this.controller.setSizeRange({
      min: min !== undefined ? Math.round(min * mult) : undefined,
      max: max !== undefined ? Math.round(max * mult) : undefined,
    });
  }

  toggleSizePreset(preset: SizePreset) {
    if (this.isSizePresetActive(preset)) {
      this.clearSizeRange();
      return;
    }
    this.controller.setSizeRange({ min: preset.min, max: preset.max });
  }

  isSizePresetActive(preset: SizePreset): boolean {
    return (
      this.controls.sizeRange?.min === preset.min &&
      this.controls.sizeRange?.max === preset.max
    );
  }

  clearSizeRange() {
    this.sizeMinControl.setValue("");
    this.sizeMaxControl.setValue("");
    this.controller.setSizeRange(undefined);
  }

  applySeedersRange() {
    const min = parseNonNegativeInt(this.seedersMinControl.value);
    const max = parseNonNegativeInt(this.seedersMaxControl.value);
    this.controller.setSeedersRange({ min, max });
  }

  toggleSeederPreset(minSeeders: number) {
    if (this.isSeederPresetActive(minSeeders)) {
      this.clearSeedersRange();
      return;
    }
    this.controller.setSeedersRange({ min: minSeeders });
  }

  isSeederPresetActive(minSeeders: number): boolean {
    return (
      this.controls.seedersRange?.min === minSeeders &&
      this.controls.seedersRange?.max === undefined
    );
  }

  clearSeedersRange() {
    this.seedersMinControl.setValue("");
    this.seedersMaxControl.setValue("");
    this.controller.setSeedersRange(undefined);
  }

  togglePublishedPreset(preset: PublishedPresetKey) {
    if (this.controls.publishedRange?.preset === preset) {
      this.clearPublishedRange();
      return;
    }
    this.publishedFromControl.setValue("");
    this.publishedToControl.setValue("");
    this.controller.setPublishedRange({ preset });
  }

  applyPublishedDates() {
    const from = this.publishedFromControl.value?.trim() || undefined;
    const to = this.publishedToControl.value?.trim() || undefined;
    this.controller.setPublishedRange(from || to ? { from, to } : undefined);
  }

  clearPublishedRange() {
    this.publishedFromControl.setValue("");
    this.publishedToControl.setValue("");
    this.controller.setPublishedRange(undefined);
  }

  loadSavedSearches() {
    this.subscriptions.push(
      this.graphql
        .savedSearchList()
        .pipe(catchError(() => EMPTY))
        .subscribe((items) => {
          this.savedSearches = items;
          this.cdr.markForCheck();
        }),
    );
  }

  openSaveSearchDialog() {
    const dialogRef = this.dialog.open<
      SavedSearchDialogComponent,
      SavedSearchDialogData,
      generated.SavedSearchFieldsFragment | undefined
    >(SavedSearchDialogComponent, {
      data: {
        mode: "create",
        currentControls: this.controls,
      },
    });
    this.subscriptions.push(
      dialogRef.afterClosed().subscribe((created) => {
        if (!created) {
          return;
        }
        this.savedSearches = [
          created,
          ...this.savedSearches.filter((s) => s.id !== created.id),
        ];
        this.activeSavedSearchId = created.id;
        this.cdr.markForCheck();
      }),
    );
  }

  openEditSavedSearchDialog(
    saved: generated.SavedSearchFieldsFragment,
    event: Event,
  ) {
    event.stopPropagation();
    const dialogRef = this.dialog.open<
      SavedSearchDialogComponent,
      SavedSearchDialogData,
      generated.SavedSearchFieldsFragment | undefined
    >(SavedSearchDialogComponent, {
      data: {
        mode: "edit",
        currentControls: this.controls,
        savedSearch: saved,
      },
    });
    this.subscriptions.push(
      dialogRef.afterClosed().subscribe((updated) => {
        if (!updated) {
          return;
        }
        this.savedSearches = this.savedSearches.map((s) =>
          s.id === updated.id ? updated : s,
        );
        this.cdr.markForCheck();
      }),
    );
  }

  applySavedSearch(saved: generated.SavedSearchFieldsFragment) {
    const nextControls = savedSearchToControls(saved, this.controls.limit);
    this.queryString.setValue(nextControls.queryString ?? null);
    this.syncRangeControls(nextControls);
    this.activeSavedSearchId = saved.id;
    this.controller.update(() => nextControls);
    this.cdr.markForCheck();
  }

  getSavedSearchFeedUrl(saved: generated.SavedSearchFieldsFragment): string {
    return buildFeedUrl(saved.slug);
  }

  copySavedSearchFeedUrl(
    saved: generated.SavedSearchFieldsFragment,
    event: Event,
  ) {
    event.stopPropagation();
    this.clipboard.copy(this.getSavedSearchFeedUrl(saved));
    this.copiedFeedId = saved.id;
    this.cdr.markForCheck();
    setTimeout(() => {
      if (this.copiedFeedId === saved.id) {
        this.copiedFeedId = undefined;
        this.cdr.markForCheck();
      }
    }, 2000);
  }

  deleteSavedSearch(saved: generated.SavedSearchFieldsFragment, event: Event) {
    event.stopPropagation();
    this.subscriptions.push(
      this.graphql
        .savedSearchDelete(saved.id)
        .pipe(
          catchError((err: Error) => {
            this.errorsService.addError(err.message);
            return EMPTY;
          }),
        )
        .subscribe(() => {
          this.savedSearches = this.savedSearches.filter(
            (s) => s.id !== saved.id,
          );
          if (this.activeSavedSearchId === saved.id) {
            this.activeSavedSearchId = undefined;
          }
          this.cdr.markForCheck();
        }),
    );
  }

  private syncRangeControls(ctrl: TorrentSearchControls) {
    const mult = sizeUnitMultiplier[this.sizeUnitControl.value];
    this.sizeMinControl.setValue(
      ctrl.sizeRange?.min !== undefined
        ? formatSizeForUnit(ctrl.sizeRange.min, mult)
        : "",
    );
    this.sizeMaxControl.setValue(
      ctrl.sizeRange?.max !== undefined
        ? formatSizeForUnit(ctrl.sizeRange.max, mult)
        : "",
    );
    this.seedersMinControl.setValue(
      ctrl.seedersRange?.min !== undefined ? String(ctrl.seedersRange.min) : "",
    );
    this.seedersMaxControl.setValue(
      ctrl.seedersRange?.max !== undefined ? String(ctrl.seedersRange.max) : "",
    );
    this.publishedFromControl.setValue(ctrl.publishedRange?.from ?? "");
    this.publishedToControl.setValue(ctrl.publishedRange?.to ?? "");
  }
}

const defaultLimit = 20;

const initControls: TorrentSearchControls = {
  page: 1,
  limit: defaultLimit,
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

const paramsToControls = (
  params: Params,
  orderPreference: TorrentsOrderPreferenceService,
): TorrentSearchControls => {
  const queryString = stringParam(params, "query");
  const activeFacets = stringListParam(params, "facets");
  let selectedTorrent: TorrentSelection | undefined;
  const selectedTorrentParam = stringParam(params, "torrent");
  if (selectedTorrentParam) {
    let torrentTabSelection: TorrentTabSelection;
    const strTab = stringParam(params, "tab");
    if (torrentTabNames.includes(strTab as TorrentTab)) {
      torrentTabSelection = strTab as TorrentTab;
    }
    selectedTorrent = {
      infoHash: selectedTorrentParam,
      tab: torrentTabSelection,
    };
  }
  return {
    queryString,
    searchScope: searchScopeParam(params),
    partialMatch: stringParam(params, "partial") === "1" ? true : undefined,
    orderBy: orderByParam(params, !!queryString, orderPreference),
    contentType: contentTypeParam(params),
    sizeRange: numericRangeParam(params, "size_min", "size_max"),
    seedersRange: numericRangeParam(params, "seeders_min", "seeders_max"),
    publishedRange: publishedRangeParam(params),
    limit: intParam(params, "limit") ?? defaultLimit,
    page: intParam(params, "page") ?? 1,
    selectedTorrent,
    facets: facets.reduce<TorrentSearchControls["facets"]>((acc, facet) => {
      const active = activeFacets?.includes(facet.key) ?? false;
      const filter = stringListParam(params, facet.key);
      return facet.patchInput(acc, {
        active,
        filter,
      });
    }, initControls.facets),
  };
};

const controlsToParams = (ctrl: TorrentSearchControls): Params => {
  let page: number | undefined = ctrl.page;
  let limit: number | undefined = ctrl.limit;
  if (page === 1) {
    page = undefined;
  }
  if (limit === defaultLimit) {
    limit = undefined;
  }
  const orderBy = isDefaultOrdering(ctrl) ? undefined : ctrl.orderBy;
  let desc: string | undefined;
  if (orderBy) {
    desc = orderBy.descending ? "1" : "0";
  }
  return {
    query: ctrl.queryString ? encodeURIComponent(ctrl.queryString) : undefined,
    scope:
      ctrl.searchScope && ctrl.searchScope !== "all"
        ? ctrl.searchScope
        : undefined,
    partial: ctrl.partialMatch ? "1" : undefined,
    page,
    limit,
    content_type: ctrl.contentType,
    order: orderBy?.field,
    desc,
    size_min: ctrl.sizeRange?.min,
    size_max: ctrl.sizeRange?.max,
    seeders_min: ctrl.seedersRange?.min,
    seeders_max: ctrl.seedersRange?.max,
    published: ctrl.publishedRange?.preset,
    published_from: ctrl.publishedRange?.preset
      ? undefined
      : ctrl.publishedRange?.from,
    published_to: ctrl.publishedRange?.preset
      ? undefined
      : ctrl.publishedRange?.to,
    ...(ctrl.selectedTorrent
      ? {
          torrent: ctrl.selectedTorrent.infoHash,
          tab: ctrl.selectedTorrent.tab ?? undefined,
        }
      : {}),
    ...flattenFacets(ctrl.facets),
  };
};

const toBulkSearchInput = (
  input: generated.TorrentContentSearchQueryInput,
): generated.TorrentContentSearchQueryInput => ({
  queryString: input.queryString,
  searchScope: input.searchScope,
  partialMatch: input.partialMatch,
  infoHashes: input.infoHashes,
  facets: input.facets,
  sizeRange: input.sizeRange,
  seedersRange: input.seedersRange,
  publishedAtRange: input.publishedAtRange,
});

const parseNonNegativeFloat = (raw: string | null): number | undefined => {
  if (raw === null || raw.trim() === "") {
    return undefined;
  }
  const n = Number(raw);
  return Number.isFinite(n) && n >= 0 ? n : undefined;
};

const parseNonNegativeInt = (raw: string | null): number | undefined => {
  const n = parseNonNegativeFloat(raw);
  return n !== undefined ? Math.floor(n) : undefined;
};

const formatSizeForUnit = (bytes: number, multiplier: number): string => {
  const value = bytes / multiplier;
  return Number.isInteger(value) ? String(value) : value.toFixed(2);
};

const numericRangeParam = (
  params: Params,
  minKey: string,
  maxKey: string,
): NumericRangeFilter | undefined => {
  const min = intParam(params, minKey);
  const max = intParam(params, maxKey);
  if (min === undefined && max === undefined) {
    return undefined;
  }
  return { min, max };
};

const isoDateRegex = /^\d{4}-\d{2}-\d{2}$/;

const publishedRangeParam = (
  params: Params,
): PublishedRangeFilter | undefined => {
  const preset = stringParam(params, "published");
  if (
    preset &&
    publishedPresetOptions.some((option) => option.key === preset)
  ) {
    return { preset: preset as PublishedPresetKey };
  }
  const rawFrom = stringParam(params, "published_from");
  const rawTo = stringParam(params, "published_to");
  const from = rawFrom && isoDateRegex.test(rawFrom) ? rawFrom : undefined;
  const to = rawTo && isoDateRegex.test(rawTo) ? rawTo : undefined;
  if (!from && !to) {
    return undefined;
  }
  return { from, to };
};

const searchScopeParam = (
  params: Params,
): generated.TorrentContentSearchScope | undefined => {
  const scope = stringParam(params, "scope");
  if (
    scope &&
    scope !== "all" &&
    searchScopeOptions.includes(scope as generated.TorrentContentSearchScope)
  ) {
    return scope as generated.TorrentContentSearchScope;
  }
  return undefined;
};

const contentTypeParam = (params: Params): ContentTypeSelection => {
  const str = stringParam(params, "content_type");
  return str && str in contentTypeMap ? (str as ContentTypeSelection) : null;
};

const orderByParam = (
  params: Params,
  hasQuery: boolean,
  orderPreference: TorrentsOrderPreferenceService,
): OrderBySelection => {
  let desc: boolean | null = null;
  const strDesc = stringParam(params, "desc");
  if (strDesc === "1") {
    desc = true;
  } else if (strDesc === "0") {
    desc = false;
  }
  const field = stringParam(params, "order");
  for (const opt of orderByOptions) {
    if (opt.field === field) {
      return {
        field,
        descending: desc ?? opt.descending,
      };
    }
  }
  return orderPreference.resolveOrderBy(hasQuery, desc);
};

const flattenFacets = (
  ctrl: TorrentSearchControls["facets"],
): Record<string, unknown> => {
  const [activeFacets, filters] = facets.reduce<
    [string[], Record<string, string[]>]
  >(
    (acc, f) => {
      const input = f.extractInput(ctrl);
      if (input.active) {
        return [
          [...acc[0], f.key],
          input.filter
            ? {
                ...acc[1],
                [f.key]: input.filter,
              }
            : acc[1],
        ];
      } else {
        return acc;
      }
    },
    [[], {}],
  );
  return {
    facets: activeFacets.length ? activeFacets.join(",") : undefined,
    ...Object.fromEntries(
      Object.entries(filters).map(([k, values]) => [
        k,
        encodeURIComponent(values.join(",")),
      ]),
    ),
  };
};
