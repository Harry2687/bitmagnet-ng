import {
  ChangeDetectorRef,
  Component,
  DestroyRef,
  EventEmitter,
  inject,
  Input,
  OnInit,
  Output,
} from "@angular/core";
import { takeUntilDestroyed } from "@angular/core/rxjs-interop";
import {
  animate,
  state,
  style,
  transition,
  trigger,
} from "@angular/animations";
import { SelectionModel } from "@angular/cdk/collections";
import { ActivatedRoute, Router } from "@angular/router";
import { catchError, EMPTY, finalize, tap } from "rxjs";
import { FilesizePipe } from "../pipes/filesize.pipe";
import { TimeAgoPipe } from "../pipes/time-ago.pipe";
import * as generated from "../graphql/generated";
import { GraphQLService } from "../graphql/graphql.service";
import { ErrorsService } from "../errors/errors.service";
import { BreakpointsService } from "../layout/breakpoints.service";
import { AppModule } from "../app.module";
import { TorrentsSearchDatasource } from "./torrents-search.datasource";
import { contentTypeInfo } from "./content-types";
import { TorrentChipsComponent } from "./torrent-chips.component";
import { TorrentContentComponent } from "./torrent-content.component";
import { TorrentsSearchController } from "./torrents-search.controller";
import { HighlightMatchPipe } from "./highlight-match.pipe";

@Component({
  selector: "app-torrents-table",
  standalone: true,
  imports: [
    AppModule,
    FilesizePipe,
    TimeAgoPipe,
    TorrentChipsComponent,
    TorrentContentComponent,
    HighlightMatchPipe,
  ],
  templateUrl: "./torrents-table.component.html",
  styleUrl: "./torrents-table.component.scss",
  animations: [
    trigger("detailExpand", [
      state("collapsed,void", style({ height: "0px", minHeight: "0" })),
      state("expanded", style({ height: "*" })),
      transition(
        "expanded <=> collapsed",
        animate("225ms cubic-bezier(0.4, 0.0, 0.2, 1)"),
      ),
    ]),
  ],
})
export class TorrentsTableComponent implements OnInit {
  private destroyRef = inject(DestroyRef);
  private route = inject(ActivatedRoute);
  private router = inject(Router);
  private graphQLService = inject(GraphQLService);
  private errorsService = inject(ErrorsService);
  private cdr = inject(ChangeDetectorRef);
  breakpoints = inject(BreakpointsService);

  contentTypeInfo = contentTypeInfo;

  @Input() dataSource: TorrentsSearchDatasource;
  @Input() controller: TorrentsSearchController;
  @Input() queryString?: string;
  @Input() multiSelection: SelectionModel<string>;
  @Input() displayedColumns: readonly Column[] = allColumns;

  @Output() updated = new EventEmitter<string>();

  items = Array<generated.TorrentContent>();
  refreshingPeers = new Set<string>();
  private peerOverrides = new Map<
    string,
    {
      seeders?: number | null;
      leechers?: number | null;
      peersUpdatedAt?: string | null;
    }
  >();

  ngOnInit() {
    this.dataSource.items$
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe((items) => {
        this.items = items;
        this.peerOverrides.clear();
      });
  }

  displaySeeders(tc: generated.TorrentContent): number | null | undefined {
    const override = this.peerOverrides.get(tc.infoHash);
    return override ? override.seeders : tc.seeders;
  }

  displayLeechers(tc: generated.TorrentContent): number | null | undefined {
    const override = this.peerOverrides.get(tc.infoHash);
    return override ? override.leechers : tc.leechers;
  }

  displayPeersUpdatedAt(
    tc: generated.TorrentContent,
  ): string | null | undefined {
    const override = this.peerOverrides.get(tc.infoHash);
    return override ? override.peersUpdatedAt : tc.peersUpdatedAt;
  }

  refreshPeers(infoHash: string, event: Event): void {
    event.stopPropagation();
    if (this.refreshingPeers.has(infoHash)) {
      return;
    }
    this.refreshingPeers.add(infoHash);
    this.graphQLService
      .torrentRefreshPeers({ infoHashes: [infoHash] })
      .pipe(
        catchError((err: Error) => {
          this.errorsService.addError(`Error refreshing peers: ${err.message}`);
          return EMPTY;
        }),
        finalize(() => {
          this.refreshingPeers.delete(infoHash);
          this.cdr.markForCheck();
        }),
        tap((result) => {
          const refreshed = result.items[0];
          if (!refreshed) {
            return;
          }
          if (refreshed.error) {
            this.errorsService.addError(
              `Error refreshing peers: ${refreshed.error}`,
            );
            return;
          }
          this.peerOverrides.set(infoHash, {
            seeders: refreshed.seeders,
            leechers: refreshed.leechers,
            peersUpdatedAt: refreshed.peersUpdatedAt,
          });
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe();
  }

  /** Whether the number of selected elements matches the total number of rows. */
  isAllSelected() {
    return this.items.every((i) => this.multiSelection.isSelected(i.infoHash));
  }

  /** Selects all rows if they are not all selected; otherwise clear selection. */
  toggleAllRows() {
    if (this.isAllSelected()) {
      this.multiSelection.clear();
      return;
    }
    this.multiSelection.select(...this.items.map((i) => i.infoHash));
  }

  toggleSelectedTorrent(infoHash: string) {
    this.controller.update((ctrl) => ({
      ...ctrl,
      selectedTorrent:
        ctrl.selectedTorrent?.infoHash === infoHash
          ? undefined
          : {
              infoHash,
              tab: ctrl.selectedTorrent?.tab,
            },
    }));
  }

  /**
   * Workaround for untyped table cell definitions
   */
  item(item: generated.TorrentContent): generated.TorrentContent {
    return item;
  }
}

export const allColumns = [
  "select",
  "summary",
  "size",
  "publishedAt",
  "peers",
  "magnet",
] as const;

export const compactColumns = ["select", "summary", "size", "magnet"] as const;

export type Column = (typeof allColumns)[number];
