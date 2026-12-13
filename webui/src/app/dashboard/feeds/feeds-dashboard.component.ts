import {
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  inject,
  OnDestroy,
  OnInit,
} from "@angular/core";
import { AbstractControl, FormControl, Validators } from "@angular/forms";
import { catchError, EMPTY, interval, Subscription } from "rxjs";
import { AppModule } from "../../app.module";
import { AuthService } from "../../auth/auth.service";
import * as generated from "../../graphql/generated";
import { GraphQLService } from "../../graphql/graphql.service";
import { DocumentTitleComponent } from "../../layout/document-title.component";
import { TimeAgoPipe } from "../../pipes/time-ago.pipe";

const requiredValidator = (control: AbstractControl) =>
  Validators.required(control);

const CONTENT_TYPES: string[] = [
  "",
  "movie",
  "tv_show",
  "music",
  "ebook",
  "comic",
  "audiobook",
  "game",
  "software",
  "xxx",
];

@Component({
  selector: "app-feeds-dashboard",
  standalone: true,
  imports: [AppModule, DocumentTitleComponent, TimeAgoPipe],
  templateUrl: "./feeds-dashboard.component.html",
  styleUrl: "./feeds-dashboard.component.scss",
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class FeedsDashboardComponent implements OnInit, OnDestroy {
  auth = inject(AuthService);
  private graphql = inject(GraphQLService);
  private cdr = inject(ChangeDetectorRef);
  private sub?: Subscription;
  private prowlarrPollSub?: Subscription;

  readonly contentTypes = CONTENT_TYPES;

  feeds: generated.RssFeedFieldsFragment[] = [];
  prowlarrStatus?: generated.ProwlarrStatusQuery["prowlarr"]["status"];
  prowlarrSyncing = false;
  prowlarrMessage?: string;
  prowlarrError?: string;
  bittorrentClients: generated.BittorrentClientInfo[] = [];
  testingClientId?: string;
  clientTestResults: Record<
    string,
    generated.BittorrentTestClientMutation["bittorrent"]["testClient"]
  > = {};
  loading = false;
  saving = false;
  testing = false;
  pollingFeedId?: string;
  editingFeedId?: string;
  errorMessage?: string;
  statusMessage?: string;
  testResult?: generated.RssFeedTestUrlMutation["rssFeed"]["testUrl"];

  nameControl = new FormControl("", {
    nonNullable: true,
    validators: [requiredValidator, Validators.maxLength(120)],
  });
  urlControl = new FormControl("", {
    nonNullable: true,
    validators: [requiredValidator],
  });
  sourceKeyControl = new FormControl("", { nonNullable: true });
  pollIntervalControl = new FormControl(900, {
    nonNullable: true,
    validators: [requiredValidator, Validators.min(60), Validators.max(604800)],
  });
  defaultContentTypeControl = new FormControl("", { nonNullable: true });
  defaultTagsControl = new FormControl("", { nonNullable: true });
  headersControl = new FormControl("", { nonNullable: true });
  enabledControl = new FormControl(true, { nonNullable: true });
  fetchMetadataControl = new FormControl(true, { nonNullable: true });
  clearHeadersControl = new FormControl(false, { nonNullable: true });

  ngOnInit(): void {
    this.auth.load();
    this.sub = this.auth.state$.subscribe((st) => {
      if (!st.enabled || st.role === "admin") {
        this.loadFeeds();
        this.loadProwlarrStatus();
        this.loadBittorrentClients();
      }
      this.cdr.markForCheck();
    });
  }

  ngOnDestroy(): void {
    this.sub?.unsubscribe();
    this.stopProwlarrPolling();
  }

  get canSubmit(): boolean {
    return (
      !this.saving &&
      this.nameControl.valid &&
      this.urlControl.valid &&
      this.pollIntervalControl.valid
    );
  }

  loadFeeds(): void {
    this.loading = true;
    this.errorMessage = undefined;
    this.graphql
      .rssFeedList()
      .pipe(
        catchError((err: Error) => {
          this.errorMessage = err.message;
          this.loading = false;
          this.cdr.markForCheck();
          return EMPTY;
        }),
      )
      .subscribe((feeds) => {
        this.feeds = feeds;
        this.loading = false;
        this.cdr.markForCheck();
      });
  }

  startEdit(feed: generated.RssFeedFieldsFragment): void {
    this.editingFeedId = feed.id;
    this.testResult = undefined;
    this.errorMessage = undefined;
    this.statusMessage = undefined;
    this.nameControl.setValue(feed.name);
    this.urlControl.setValue(feed.url);
    this.sourceKeyControl.setValue(feed.sourceKey);
    this.pollIntervalControl.setValue(feed.pollIntervalSeconds);
    this.defaultContentTypeControl.setValue(feed.defaultContentType ?? "");
    this.defaultTagsControl.setValue(feed.defaultTags.join(", "));
    this.headersControl.setValue("");
    this.enabledControl.setValue(feed.enabled);
    this.fetchMetadataControl.setValue(feed.fetchMetadata);
    this.clearHeadersControl.setValue(false);
    this.cdr.markForCheck();
  }

  resetForm(): void {
    this.editingFeedId = undefined;
    this.testResult = undefined;
    this.errorMessage = undefined;
    this.nameControl.setValue("");
    this.urlControl.setValue("");
    this.sourceKeyControl.setValue("");
    this.pollIntervalControl.setValue(900);
    this.defaultContentTypeControl.setValue("");
    this.defaultTagsControl.setValue("");
    this.headersControl.setValue("");
    this.enabledControl.setValue(true);
    this.fetchMetadataControl.setValue(true);
    this.clearHeadersControl.setValue(false);
    this.cdr.markForCheck();
  }

  testFeedUrl(): void {
    const rawUrl = this.urlControl.value.trim();
    if (!rawUrl) {
      return;
    }

    this.testing = true;
    this.testResult = undefined;
    this.errorMessage = undefined;

    const headers = this.parseHeadersInput(this.headersControl.value);

    this.graphql
      .rssFeedTestUrl({
        url: rawUrl,
        headers: headers.length > 0 ? headers : undefined,
      })
      .pipe(
        catchError((err: Error) => {
          this.errorMessage = err.message;
          this.testing = false;
          this.cdr.markForCheck();
          return EMPTY;
        }),
      )
      .subscribe((res) => {
        this.testResult = res;
        this.testing = false;
        this.cdr.markForCheck();
      });
  }

  saveFeed(): void {
    if (!this.canSubmit) {
      return;
    }

    this.saving = true;
    this.errorMessage = undefined;
    this.statusMessage = undefined;

    const tags = this.parseTagsInput(this.defaultTagsControl.value);
    const headers = this.parseHeadersInput(this.headersControl.value);
    const defaultContentType = this.defaultContentTypeControl.value.trim();
    const sourceKey = this.sourceKeyControl.value.trim();

    if (this.editingFeedId) {
      const updateInput: generated.RssFeedUpdateInput = {
        id: this.editingFeedId,
        name: this.nameControl.value.trim(),
        url: this.urlControl.value.trim(),
        sourceKey: sourceKey || undefined,
        enabled: this.enabledControl.value,
        pollIntervalSeconds: Number(this.pollIntervalControl.value),
        fetchMetadata: this.fetchMetadataControl.value,
        defaultContentType: defaultContentType || undefined,
        clearContentType: !defaultContentType,
        defaultTags: tags,
        clearHeaders: this.clearHeadersControl.value || undefined,
        headers:
          !this.clearHeadersControl.value && headers.length > 0
            ? headers
            : undefined,
      };

      this.graphql
        .rssFeedUpdate(updateInput)
        .pipe(
          catchError((err: Error) => {
            this.errorMessage = err.message;
            this.saving = false;
            this.cdr.markForCheck();
            return EMPTY;
          }),
        )
        .subscribe((updated) => {
          this.feeds = this.feeds.map((f) =>
            f.id === updated.id ? updated : f,
          );
          this.saving = false;
          this.resetForm();
          this.cdr.markForCheck();
        });
      return;
    }

    const createInput: generated.RssFeedCreateInput = {
      name: this.nameControl.value.trim(),
      url: this.urlControl.value.trim(),
      sourceKey: sourceKey || undefined,
      enabled: this.enabledControl.value,
      pollIntervalSeconds: Number(this.pollIntervalControl.value),
      fetchMetadata: this.fetchMetadataControl.value,
      defaultContentType: defaultContentType || undefined,
      defaultTags: tags,
      headers: headers.length > 0 ? headers : undefined,
    };

    this.graphql
      .rssFeedCreate(createInput)
      .pipe(
        catchError((err: Error) => {
          this.errorMessage = err.message;
          this.saving = false;
          this.cdr.markForCheck();
          return EMPTY;
        }),
      )
      .subscribe((created) => {
        this.feeds = [...this.feeds, created];
        this.saving = false;
        this.resetForm();
        this.cdr.markForCheck();
      });
  }

  toggleEnabled(feed: generated.RssFeedFieldsFragment): void {
    this.errorMessage = undefined;
    this.graphql
      .rssFeedUpdate({ id: feed.id, enabled: !feed.enabled })
      .pipe(
        catchError((err: Error) => {
          this.errorMessage = err.message;
          this.cdr.markForCheck();
          return EMPTY;
        }),
      )
      .subscribe((updated) => {
        this.feeds = this.feeds.map((f) => (f.id === updated.id ? updated : f));
        this.cdr.markForCheck();
      });
  }

  pollNow(feed: generated.RssFeedFieldsFragment): void {
    this.pollingFeedId = feed.id;
    this.errorMessage = undefined;
    this.statusMessage = undefined;
    this.graphql
      .rssFeedPollNow(feed.id)
      .pipe(
        catchError((err: Error) => {
          this.errorMessage = err.message;
          this.pollingFeedId = undefined;
          this.cdr.markForCheck();
          return EMPTY;
        }),
      )
      .subscribe((res) => {
        this.feeds = this.feeds.map((f) =>
          f.id === res.feed.id ? res.feed : f,
        );
        this.pollingFeedId = undefined;
        if (res.error) {
          this.errorMessage = res.error;
        } else {
          this.statusMessage = `${res.feed.name}: ${res.imported}/${res.itemsFound}`;
        }
        this.cdr.markForCheck();
      });
  }

  deleteFeed(feed: generated.RssFeedFieldsFragment): void {
    this.errorMessage = undefined;
    this.graphql
      .rssFeedDelete(feed.id)
      .pipe(
        catchError((err: Error) => {
          this.errorMessage = err.message;
          this.cdr.markForCheck();
          return EMPTY;
        }),
      )
      .subscribe(() => {
        this.feeds = this.feeds.filter((f) => f.id !== feed.id);
        if (this.editingFeedId === feed.id) {
          this.resetForm();
        }
        this.cdr.markForCheck();
      });
  }

  loadProwlarrStatus(): void {
    this.prowlarrError = undefined;
    this.graphql
      .prowlarrStatus()
      .pipe(
        catchError((err: Error) => {
          this.prowlarrError = err.message;
          this.stopProwlarrPolling();
          this.cdr.markForCheck();
          return EMPTY;
        }),
      )
      .subscribe((st) => {
        this.prowlarrStatus = st;
        this.prowlarrSyncing = st.syncing;
        if (st.syncing) {
          this.startProwlarrPolling();
        } else {
          this.stopProwlarrPolling();
        }
        this.cdr.markForCheck();
      });
  }

  syncProwlarr(indexerId?: number): void {
    this.prowlarrSyncing = true;
    this.prowlarrError = undefined;
    this.prowlarrMessage = undefined;
    this.graphql
      .prowlarrSyncNow(indexerId)
      .pipe(
        catchError((err: Error) => {
          this.prowlarrError = err.message;
          this.prowlarrSyncing = false;
          this.cdr.markForCheck();
          return EMPTY;
        }),
      )
      .subscribe((res) => {
        if (res.errors.length > 0) {
          this.prowlarrError = res.errors.join("; ");
          this.prowlarrSyncing = false;
        } else if (res.started || res.alreadyRunning) {
          this.prowlarrSyncing = true;
          this.prowlarrMessage = res.alreadyRunning
            ? "already_running"
            : "started";
          this.startProwlarrPolling();
        } else {
          this.prowlarrSyncing = false;
        }
        this.loadProwlarrStatus();
        this.cdr.markForCheck();
      });
  }

  private startProwlarrPolling(): void {
    if (this.prowlarrPollSub) {
      return;
    }
    this.prowlarrPollSub = interval(3000).subscribe(() => {
      this.loadProwlarrStatus();
    });
  }

  private stopProwlarrPolling(): void {
    this.prowlarrPollSub?.unsubscribe();
    this.prowlarrPollSub = undefined;
  }

  loadBittorrentClients(): void {
    this.graphql
      .bittorrentClients()
      .pipe(catchError(() => EMPTY))
      .subscribe((clients) => {
        this.bittorrentClients = clients;
        this.cdr.markForCheck();
      });
  }

  testBittorrentClient(clientId: string): void {
    this.testingClientId = clientId;
    this.graphql
      .bittorrentTestClient(clientId)
      .pipe(
        catchError((err: Error) => {
          this.clientTestResults = {
            ...this.clientTestResults,
            [clientId]: { ok: false, version: "", error: err.message },
          };
          this.testingClientId = undefined;
          this.cdr.markForCheck();
          return EMPTY;
        }),
      )
      .subscribe((res) => {
        this.clientTestResults = { ...this.clientTestResults, [clientId]: res };
        this.testingClientId = undefined;
        this.cdr.markForCheck();
      });
  }

  private parseTagsInput(raw: string): string[] {
    return raw
      .split(",")
      .map((s) => s.trim())
      .filter((s) => s.length > 0);
  }

  private parseHeadersInput(raw: string): generated.RssFeedHeaderInput[] {
    const out: generated.RssFeedHeaderInput[] = [];
    for (const line of raw.split("\n")) {
      const idx = line.indexOf(":");
      if (idx <= 0) {
        continue;
      }
      const key = line.slice(0, idx).trim();
      const value = line.slice(idx + 1).trim();
      if (key) {
        out.push({ key, value });
      }
    }
    return out;
  }
}
