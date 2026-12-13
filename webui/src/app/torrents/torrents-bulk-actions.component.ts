import {
  Component,
  EventEmitter,
  inject,
  Input,
  OnDestroy,
  OnInit,
  Output,
} from "@angular/core";
import { FormControl } from "@angular/forms";
import {
  catchError,
  EMPTY,
  finalize,
  Observable,
  Subscription,
  tap,
} from "rxjs";
import { COMMA, ENTER } from "@angular/cdk/keycodes";
import * as generated from "../graphql/generated";
import { BreakpointsService } from "../layout/breakpoints.service";
import { ErrorsService } from "../errors/errors.service";
import { GraphQLService } from "../graphql/graphql.service";
import { AppModule } from "../app.module";
import { IntEstimatePipe } from "../pipes/int-estimate.pipe";
import { TorrentReprocessComponent } from "./torrent-reprocess.component";

@Component({
  selector: "app-torrents-bulk-actions",
  standalone: true,
  imports: [AppModule, IntEstimatePipe, TorrentReprocessComponent],
  templateUrl: "./torrents-bulk-actions.component.html",
  styleUrl: "./torrents-bulk-actions.component.scss",
})
export class TorrentsBulkActionsComponent implements OnInit, OnDestroy {
  private graphQLService = inject(GraphQLService);
  private errorsService = inject(ErrorsService);
  breakpoints = inject(BreakpointsService);

  @Input() selectedItems$: Observable<generated.TorrentContent[]> =
    new Observable();
  @Input() searchInput$: Observable<generated.TorrentContentSearchQueryInput> =
    EMPTY;
  @Input() totalCount = 0;
  @Input() totalCountIsEstimate = false;
  @Input() hasNextPage = false;
  @Input() pageItemCount = 0;

  @Output() updated = new EventEmitter<null>();
  @Output() clearSelection = new EventEmitter<void>();

  readonly separatorKeysCodes = [ENTER, COMMA] as const;
  readonly maxBulkPeerRefreshCount = 25;
  selectedTabIndex = 0;
  newTagCtrl = new FormControl<string>("");
  editedTags = Array<string>();
  suggestedTags = Array<string>();
  selectedItems = new Array<generated.TorrentContent>();
  selectedInfoHashes = new Array<string>();
  currentSearchInput?: generated.TorrentContentSearchQueryInput;
  selectAllMatching = false;
  busy = false;
  enabledClients: generated.BittorrentClientInfo[] = [];
  selectedClientId = "";
  sendCategoryCtrl = new FormControl<string>("", { nonNullable: true });
  sendSavePathCtrl = new FormControl<string>("", { nonNullable: true });
  sendStatusMessage?: string;

  private subscriptions: Subscription[] = [];
  private suggestSub?: Subscription;

  ngOnInit() {
    this.subscriptions.push(
      this.selectedItems$.subscribe((items) => {
        this.selectedItems = items;
        this.selectedInfoHashes = items.map((i) => i.infoHash);
        if (
          this.selectAllMatching &&
          (items.length === 0 ||
            (this.pageItemCount > 0 && items.length < this.pageItemCount))
        ) {
          this.selectAllMatching = false;
        }
      }),
      this.searchInput$.subscribe((input) => {
        this.currentSearchInput = input;
        this.selectAllMatching = false;
      }),
    );
    this.newTagCtrl.reset();
    this.subscriptions.push(
      this.graphQLService
        .bittorrentClients()
        .pipe(catchError(() => EMPTY))
        .subscribe((clients) => {
          this.enabledClients = clients.filter(
            (c) => c.enabled && c.configured,
          );
          if (this.enabledClients.length > 0 && !this.selectedClientId) {
            this.selectedClientId = this.enabledClients[0].id;
          }
        }),
    );
  }

  ngOnDestroy() {
    this.subscriptions.forEach((sub) => sub.unsubscribe());
    this.subscriptions = [];
    this.suggestSub?.unsubscribe();
    this.suggestSub = undefined;
  }

  get canSelectAllMatching(): boolean {
    return (
      !!this.currentSearchInput &&
      this.pageItemCount > 0 &&
      this.selectedItems.length === this.pageItemCount &&
      (this.totalCount > this.pageItemCount || this.hasNextPage)
    );
  }

  get hasSelection(): boolean {
    return this.selectAllMatching || this.selectedItems.length > 0;
  }

  get activeBulkSearchInput():
    | generated.TorrentContentSearchQueryInput
    | undefined {
    return this.selectAllMatching ? this.currentSearchInput : undefined;
  }

  enableSelectAllMatching(): void {
    if (this.canSelectAllMatching) {
      this.selectAllMatching = true;
    }
  }

  clearAllSelection(): void {
    this.selectAllMatching = false;
    this.clearSelection.emit();
  }

  selectTab(index: number): void {
    this.selectedTabIndex = index;
  }

  getSelectedMagnetLinks(): string {
    return this.selectedItems.map((i) => i.torrent.magnetUri).join("\n");
  }

  getSelectedInfoHashesLines(): string {
    return this.selectedInfoHashes.join("\n");
  }

  addTag(tagName: string) {
    if (!this.editedTags.includes(tagName)) {
      this.editedTags.push(tagName);
    }
    this.newTagCtrl.reset();
    this.updateSuggestedTags();
  }

  deleteTag(tagName: string) {
    this.editedTags = this.editedTags.filter((t) => t !== tagName);
    this.updateSuggestedTags();
  }

  renameTag(fromTagName: string, toTagName: string) {
    this.editedTags = this.editedTags.map((t) =>
      t === fromTagName ? toTagName : t,
    );
    this.updateSuggestedTags();
  }

  putTags() {
    if (this.busy || !this.hasSelection) {
      return;
    }
    if (this.newTagCtrl.value) {
      this.addTag(this.newTagCtrl.value);
    }
    this.busy = true;
    const bulkSearch = this.activeBulkSearchInput;
    const obs$: Observable<unknown> = bulkSearch
      ? this.graphQLService.torrentPutTagsBySearch({
          search: bulkSearch,
          tagNames: this.editedTags,
        })
      : this.graphQLService.torrentPutTags({
          infoHashes: this.selectedInfoHashes,
          tagNames: this.editedTags,
        });
    return obs$
      .pipe(
        catchError((err: Error) => {
          this.errorsService.addError(`Error putting tags: ${err.message}`);
          return EMPTY;
        }),
        finalize(() => {
          this.busy = false;
        }),
        tap(() => {
          this.updated.emit();
        }),
      )
      .subscribe();
  }

  setTags() {
    if (this.busy || !this.hasSelection) {
      return;
    }
    if (this.newTagCtrl.value) {
      this.addTag(this.newTagCtrl.value);
    }
    this.busy = true;
    const bulkSearch = this.activeBulkSearchInput;
    const obs$: Observable<unknown> = bulkSearch
      ? this.graphQLService.torrentSetTagsBySearch({
          search: bulkSearch,
          tagNames: this.editedTags,
        })
      : this.graphQLService.torrentSetTags({
          infoHashes: this.selectedInfoHashes,
          tagNames: this.editedTags,
        });
    return obs$
      .pipe(
        catchError((err: Error) => {
          this.errorsService.addError(`Error setting tags: ${err.message}`);
          return EMPTY;
        }),
        finalize(() => {
          this.busy = false;
        }),
        tap(() => {
          this.updated.emit();
        }),
      )
      .subscribe();
  }

  deleteTags() {
    if (this.busy || !this.hasSelection) {
      return;
    }
    if (this.newTagCtrl.value) {
      this.addTag(this.newTagCtrl.value);
    }
    this.busy = true;
    const bulkSearch = this.activeBulkSearchInput;
    const obs$: Observable<unknown> = bulkSearch
      ? this.graphQLService.torrentDeleteTagsBySearch({
          search: bulkSearch,
          tagNames: this.editedTags,
        })
      : this.graphQLService.torrentDeleteTags({
          infoHashes: this.selectedInfoHashes,
          tagNames: this.editedTags,
        });
    return obs$
      .pipe(
        catchError((err: Error) => {
          this.errorsService.addError(`Error deleting tags: ${err.message}`);
          return EMPTY;
        }),
        finalize(() => {
          this.busy = false;
        }),
        tap(() => {
          this.updated.emit();
        }),
      )
      .subscribe();
  }

  private updateSuggestedTags() {
    this.suggestSub?.unsubscribe();
    this.suggestSub = this.graphQLService
      .torrentSuggestTags({
        input: {
          prefix: this.newTagCtrl.value,
          exclusions: this.editedTags,
        },
      })
      .pipe(
        catchError(() => EMPTY),
        tap((result) => {
          this.suggestedTags.splice(
            0,
            this.suggestedTags.length,
            ...result.suggestions.map((t) => t.name),
          );
        }),
      )
      .subscribe();
    return this.suggestSub;
  }

  deleteTorrents() {
    if (this.busy || !this.hasSelection) {
      return;
    }
    this.busy = true;
    const bulkSearch = this.activeBulkSearchInput;
    const obs$: Observable<unknown> = bulkSearch
      ? this.graphQLService.torrentDeleteBySearch({ search: bulkSearch })
      : this.graphQLService.torrentDelete({
          infoHashes: this.selectedInfoHashes,
        });
    obs$
      .pipe(
        catchError((err: Error) => {
          this.errorsService.addError(
            `Error deleting torrents: ${err.message}`,
          );
          return EMPTY;
        }),
        finalize(() => {
          this.busy = false;
        }),
        tap(() => {
          if (bulkSearch) {
            this.clearAllSelection();
          }
          this.updated.emit();
        }),
      )
      .subscribe();
  }

  refreshSelectedPeers() {
    if (this.busy || !this.selectedInfoHashes.length) {
      return;
    }
    const batch = this.selectedInfoHashes.slice(
      0,
      this.maxBulkPeerRefreshCount,
    );
    this.busy = true;
    this.graphQLService
      .torrentRefreshPeers({ infoHashes: batch })
      .pipe(
        catchError((err: Error) => {
          this.errorsService.addError(`Error refreshing peers: ${err.message}`);
          return EMPTY;
        }),
        finalize(() => {
          this.busy = false;
        }),
        tap((result) => {
          const failed = result.items.filter((i) => i.error);
          if (failed.length) {
            this.errorsService.addError(
              `Failed to refresh peers for ${failed.length} of ${result.items.length} torrents: ${failed[0].error}`,
            );
          }
          this.updated.emit();
        }),
      )
      .subscribe();
  }

  sendSelectedToClient() {
    if (
      this.busy ||
      !this.selectedInfoHashes.length ||
      !this.selectedClientId
    ) {
      return;
    }

    this.busy = true;
    this.sendStatusMessage = undefined;
    const category = this.sendCategoryCtrl.value.trim();
    const savePath = this.sendSavePathCtrl.value.trim();

    this.graphQLService
      .bittorrentSendTorrents({
        clientId: this.selectedClientId,
        infoHashes: this.selectedInfoHashes.slice(0, 50),
        category: category || undefined,
        savePath: savePath || undefined,
      })
      .pipe(
        catchError((err: Error) => {
          this.errorsService.addError(
            `Error sending torrents to client: ${err.message}`,
          );
          return EMPTY;
        }),
        finalize(() => {
          this.busy = false;
        }),
        tap((res) => {
          if (res.failed > 0) {
            const firstErr = res.items.find((i) => i.error)?.error ?? "";
            this.errorsService.addError(
              `Sent ${res.sent}, failed ${res.failed}: ${firstErr}`,
            );
          } else {
            this.sendStatusMessage = `${res.client}: ${res.sent}`;
          }
        }),
      )
      .subscribe();
  }
}
